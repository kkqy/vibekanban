package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
	docs "github.com/kkqy/vibekanban/internal/modules/document/service"
)

func resolveDefault(q queryer, p Project, typ string, v any) (any, error) {
	value, ok := v.(object)
	if !ok {
		return v, nil
	}
	if typ == "agent" && (value["resolve"] == "projectAgent" || value["resolve"] == "profile") {
		id := p.DefaultProfileID
		if value["resolve"] == "profile" {
			id = bp.Text(value["profileId"])
		}
		record, err := service.LoadProfile(q, id)
		return record.Value, err
	}
	if typ == "task" && value["resolve"] == "task" {
		t, err := task(q, numberID(value["taskId"]))
		if err != nil || t.ProjectID != p.ID {
			return nil, errors.New("所选任务不在当前项目中")
		}
		return bp.Decode[object](t), nil
	}
	return v, nil
}

func formValues(q queryer, p Project, c bp.Catalog, fields []bp.Field, args object) (object, error) {
	out := object{}
	for _, f := range fields {
		val, provided := args[f.ID]
		if !provided {
			val, provided = f.Rule["default"]
		}
		if !provided {
			if f.Required {
				return nil, fmt.Errorf("请提供参数「%s」", f.Name)
			}
			continue
		}
		val, err := resolveDefault(q, p, f.Type, val)
		if err != nil {
			return nil, err
		}
		if d := c.Check(f.Type, val, f.ID); d != nil {
			return nil, d
		}
		out[f.ID] = val
	}
	return out, nil
}

type TriggerInput struct {
	TaskID     int64  `json:"taskId,omitzero"`
	DocumentID string `json:"documentId,omitempty"`
	Args       object `json:"args"`
}

func (b *Board) Trigger(opID string, input TriggerInput) (Dispatch, error) {
	var out Dispatch
	var pid string
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT project_id FROM operations WHERE id=?", opID).Scan(&pid); err != nil {
			return err
		}
		c, err := catalog(tx, pid)
		if err != nil {
			return err
		}
		op, _ := c.Operation(opID)
		out, err = b.emit(tx, pid, c, op, input, Origin{}, callOrigin{source: "user"})
		return err
	})
	return out, err
}

func (b *Board) emit(tx *sql.Tx, pid string, c bp.Catalog, op bp.Operation, input TriggerInput, origin Origin, caller callOrigin) (Dispatch, error) {
	if input.TaskID != 0 && op.Target != "task" || input.DocumentID != "" && op.Target != "document" {
		return Dispatch{}, errors.New("请检查操作的目标对象")
	}
	payload := object{"operationName": op.Name}
	if caller.source == "external" || caller.source == "test" {
		payload["callSource"], payload["appName"] = caller.source, caller.appName
	}
	if len(op.Params) > 0 {
		p, err := project(tx, pid)
		if err != nil {
			return Dispatch{}, err
		}
		input.Args, err = formValues(tx, p, c, op.Params, input.Args)
		if err != nil {
			return Dispatch{}, err
		}
	} else {
		input.Args = object{}
	}
	if op.Target == "task" {
		t, err := task(tx, input.TaskID)
		if err != nil || t.ProjectID != pid {
			return Dispatch{}, errors.New("请选择当前项目的一张任务")
		}
		payload["task"] = t
	} else if op.Target == "document" {
		doc, err := docs.ActiveDocumentMeta(tx, pid, input.DocumentID)
		if err != nil {
			return Dispatch{}, err
		}
		payload["document"] = doc
	}
	// 在触发时固定文档参数，入口延后执行时仍沿用当时的快照。
	if err := docs.BindDocumentParams(tx, pid, c, op.Params, input.Args); err != nil {
		return Dispatch{}, err
	}
	payload["args"] = input.Args
	d, err := b.dispatchEvent(tx, pid, "operation", op.ID, input.TaskID, payload, origin)
	if err != nil {
		return d, err
	}
	d.CallID, err = b.trackCall(tx, pid, op, d, caller)
	return d, err
}

// 只创建入口步骤。新的执行不会阻塞发起操作的步骤。
func (b *Board) dispatchEvent(tx *sql.Tx, pid, kind, opID string, tid int64, payload object, origin Origin) (Dispatch, error) {
	d := Dispatch{EventID: uid(), RunIDs: []string{}}
	source, key := "user", kind
	if origin.RunID != "" {
		source = "blueprint"
	}
	if opID != "" {
		key = "operation:" + opID
	}
	root, depth := d.EventID, 0
	if origin.RunID != "" {
		if err := tx.QueryRow(`SELECT e.root_id,e.depth+1 FROM runs r JOIN trigger_events e ON e.id=r.event_id WHERE r.id=?`, origin.RunID).Scan(&root, &depth); err != nil {
			return d, err
		}
	}
	_, err := tx.Exec(`INSERT INTO trigger_events(id,project_id,kind,source,operation_id,task_id,parent_run_id,parent_step_id,payload_json,created_at,root_id,depth)
 VALUES(?,?,?,?,?,nullif(?,0),?,nullif(?,0),?,?,?,?)`, d.EventID, pid, kind, source, optional(opID), tid, optional(origin.RunID), origin.StepID, encode(payload), now(), root, depth)
	if err != nil {
		return d, err
	}
	plans, err := b.listeners(tx, pid)
	if err != nil {
		return d, err
	}
	// 只在事件实际命中入口时计数。每次触发的所有分支共用一个额度。
	limit := b.settings.Load().chainLimit()
	count := -1
	for _, l := range plans {
		for _, entry := range l.plan.Entries[key] {
			n := l.plan.Nodes[entry]
			if src := n.Str("source"); opID == "" && src != "" && src != source {
				continue
			}
			if strings.HasPrefix(kind, "task.") {
				before, _ := payload["before"].(Task)
				after, _ := payload["after"].(Task)
				prev, next := n.Str("beforeStatus"), n.Str("status")
				if (prev != "" && prev != before.Status) || (next != "" && next != after.Status) {
					continue
				}
			}
			if count < 0 {
				if err := tx.QueryRow(`SELECT count(*) FROM trigger_events e JOIN runs r ON r.event_id=e.id
				  WHERE e.root_id=? AND r.retry_of IS NULL`, root).Scan(&count); err != nil {
					return d, err
				}
			}
			if count >= limit {
				return d, fmt.Errorf("同一事件链已达到 %d 次执行上限，请检查蓝图是否反复触发相同操作", limit)
			}
			count++
			r := Run{ID: uid(), EventID: d.EventID, BlueprintID: l.id, Version: l.version, EntryID: entry}
			if tid != 0 {
				r.TaskIDs = []int64{tid}
			}
			if err := insertRun(tx, r); err != nil {
				return d, err
			}
			if err := enqueue(tx, r.ID, uid(), bp.Endpoint{entry, "event"}, arrival{Refs: map[string]int64{}}); err != nil {
				return d, err
			}
			d.RunIDs = append(d.RunIDs, r.ID)
		}
	}
	return d, nil
}

func insertRun(tx *sql.Tx, r Run) error {
	_, err := tx.Exec(`INSERT INTO runs(id,event_id,blueprint_id,version,entry_id,status,checkpoint_json,retry_of,retry_mode,created_at)
 VALUES(?,?,?,?,?,'queued',?,?,?,?)`, r.ID, r.EventID, r.BlueprintID, r.Version, r.EntryID, encode(r.State), optional(r.RetryOf), optional(r.RetryMode), now())
	if err != nil {
		return err
	}
	for _, id := range r.TaskIDs {
		if _, err := tx.Exec("INSERT INTO run_tasks VALUES(?,?)", r.ID, id); err != nil {
			return err
		}
	}
	return nil
}

func enqueue(tx *sql.Tx, run, branch string, target bp.Endpoint, a arrival) error {
	_, err := tx.Exec(`INSERT INTO steps(run_id,branch_id,node_id,input_port,phase,context_json,created_at) VALUES(?,?,?,?,'ready',?,?)`, run, branch, target[0], target[1], encode(a), now())
	return err
}

const eventSQL = `SELECT id,project_id,kind,source,coalesce(operation_id,''),coalesce(task_id,0),coalesce(parent_run_id,''),coalesce(parent_step_id,0),payload_json,created_at,root_id,depth FROM trigger_events`

func scanEvent(s scanner) (object, error) {
	var id, pid, kind, src, op, parent, root string
	var depth int
	var tid, step, ts int64
	var raw []byte
	if err := s.Scan(&id, &pid, &kind, &src, &op, &tid, &parent, &step, &raw, &ts, &root, &depth); err != nil {
		return nil, err
	}
	e := object{}
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	e["rootId"], e["depth"] = root, depth
	e["id"], e["projectId"], e["kind"], e["source"], e["createdAt"] = id, pid, kind, src, stamp(ts)
	if op != "" {
		e["operationId"] = op
	}
	if tid != 0 {
		e["taskId"] = tid
	}
	if parent != "" {
		e["parentRunId"], e["parentStepId"] = parent, step
	}
	return e, nil
}

func eventOutputs(tx *sql.Tx, r Run, plan *bp.Plan) (object, error) {
	e, err := scanEvent(tx.QueryRow(eventSQL+" WHERE id=?", r.EventID))
	if err != nil {
		return nil, err
	}
	if e["kind"] != "operation" {
		out := object{"source": e["source"]}
		for _, key := range []string{"before", "after"} {
			if e[key] != nil {
				out[key] = e[key]
			}
		}
		return out, nil
	}
	op, ok := plan.Catalog.Operation(bp.Text(e["operationId"]))
	if !ok {
		return nil, fmt.Errorf("未找到操作 %s", e["operationName"])
	}
	p, err := project(tx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	args, _ := e["args"].(object)
	out, err := formValues(tx, p, plan.Catalog, op.Params, args)
	if err != nil {
		return nil, err
	}
	if op.Target == "task" || op.Target == "document" {
		out[op.Target] = e[op.Target]
	}
	return out, nil
}
