package board

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type Run struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"projectId"`
	EventID     string     `json:"eventId"`
	BlueprintID string     `json:"blueprintId"`
	Version     int        `json:"version"`
	EntryID     string     `json:"entryId"`
	TaskIDs     []int64    `json:"taskIds"`
	Status      string     `json:"status"`
	RetryOf     string     `json:"retryOf,omitempty"`
	RetryMode   string     `json:"retryMode,omitempty"`
	CreatedAt   string     `json:"createdAt"`
	FinishedAt  string     `json:"finishedAt,omitempty"`
	State       checkpoint `json:"-"`
}

type checkpoint struct {
	TaskVersions map[int64]int64               `json:"taskVersions,omitempty"`
	Locals       object                        `json:"locals,omitempty"`
	Branches     map[string]object             `json:"branches,omitempty"`
	Flags        map[string]bool               `json:"flags,omitempty"`
	Joins        map[string]map[string][]int64 `json:"joins,omitempty"`
	Loops        map[string]*iteration         `json:"loops,omitempty"`
	Unhandled    []int64                       `json:"unhandled,omitempty"`
	Variables    object                        `json:"variables,omitempty"`
}

type iteration struct {
	StepID           int64
	NodeID, BranchID string
	Index, Pending   int
	Base             arrival
	Failed           bool
	Break            bool
	Start, End, Step int64
}

type arrival struct {
	Workspace int64            `json:"workspace,omitempty"`
	Refs      map[string]int64 `json:"refs"`
	Frames    []string         `json:"frames,omitempty"`
}

type Step struct {
	WakeAt     int64          `json:"wakeAt,omitzero"`
	ID         int64          `json:"id"`
	RunID      string         `json:"-"`
	BranchID   string         `json:"branchId"`
	NodeID     string         `json:"nodeId"`
	InputPort  string         `json:"inputPort"`
	Phase      string         `json:"phase"`
	ExitPort   string         `json:"exitPort,omitempty"`
	CreatedAt  string         `json:"createdAt"`
	StartedAt  string         `json:"startedAt,omitempty"`
	FinishedAt string         `json:"finishedAt,omitempty"`
	RequestID  string         `json:"requestId,omitempty"`
	Error      *bp.Diagnostic `json:"error,omitempty"`
	Context    arrival        `json:"-"`
}

const liveRuns = "r.status IN ('queued','running','waiting')"

// 列表不展示检查点和上游引用。用 NULL 保留列顺序，避免读取和解码整份运行状态。
const runColumns = `SELECT r.id,b.project_id,r.event_id,r.blueprint_id,r.version,r.entry_id,r.status,coalesce(r.retry_of,''),coalesce(r.retry_mode,''),r.created_at,r.finished_at,`
const runFrom = `,(SELECT json_group_array(task_id) FROM run_tasks WHERE run_id=r.id)
 FROM runs r JOIN blueprints b ON b.id=r.blueprint_id`
const runSQL = runColumns + "r.checkpoint_json" + runFrom
const runListSQL = runColumns + "NULL" + runFrom

func scanRun(s scanner) (Run, error) {
	var r Run
	var ts int64
	var end sql.NullInt64
	var state, ids []byte
	if err := s.Scan(&r.ID, &r.ProjectID, &r.EventID, &r.BlueprintID, &r.Version, &r.EntryID, &r.Status, &r.RetryOf, &r.RetryMode, &ts, &end, &state, &ids); err != nil {
		return r, err
	}
	r.CreatedAt = stamp(ts)
	if end.Valid {
		r.FinishedAt = stamp(end.Int64)
	}
	if err := json.Unmarshal(ids, &r.TaskIDs); err != nil {
		return r, err
	}
	var err error
	if state != nil {
		err = json.Unmarshal(state, &r.State)
	}
	return r, err
}

func runByID(q queryer, id string) (Run, error) {
	return scanRun(q.QueryRow(runSQL+" WHERE r.id=?", id))
}

const stepColumns = `SELECT s.id,s.run_id,s.branch_id,s.node_id,s.input_port,s.phase,coalesce(s.exit_port,''),s.created_at,s.started_at,s.finished_at,s.error_json,`
const stepFrom = `,coalesce(i.id,''),CASE WHEN s.phase IN ('waiting','ready') THEN coalesce(s.wake_at,0) ELSE 0 END
 FROM steps s LEFT JOIN interactions i ON i.step_id=s.id AND (i.state='pending' OR s.finished_at IS NOT NULL OR s.phase='ready')`
const stepSQL = stepColumns + "s.context_json" + stepFrom
const stepListSQL = stepColumns + "NULL" + stepFrom

func scanStep(s scanner) (Step, error) {
	var st Step
	var ts int64
	var start, end sql.NullInt64
	var raw, ctx []byte
	if err := s.Scan(&st.ID, &st.RunID, &st.BranchID, &st.NodeID, &st.InputPort, &st.Phase, &st.ExitPort, &ts, &start, &end, &raw, &ctx, &st.RequestID, &st.WakeAt); err != nil {
		return st, err
	}
	st.CreatedAt = stamp(ts)
	if start.Valid {
		st.StartedAt = stamp(start.Int64)
	}
	if end.Valid {
		st.FinishedAt = stamp(end.Int64)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &st.Error); err != nil {
			return st, err
		}
	}
	var err error
	if ctx != nil {
		err = json.Unmarshal(ctx, &st.Context)
	}
	return st, err
}

func step(q queryer, id int64) (Step, error) {
	return scanStep(q.QueryRow(stepSQL+" WHERE s.id=?", id))
}

func (r *Run) refresh(tx *sql.Tx) error {
	var working, ready, questions, waiting, paused int
	err := tx.QueryRow(`SELECT count(*) FILTER (WHERE phase IN ('evaluating','calling')),
  count(*) FILTER (WHERE phase='ready'),count(*) FILTER (WHERE i.state='pending'),
  count(*) FILTER (WHERE phase='waiting'),count(*) FILTER(WHERE i.state='pending' AND json_extract(i.prompt_json,'$.kind')='breakpoint')
  FROM steps s LEFT JOIN interactions i ON i.step_id=s.id
  WHERE s.run_id=? AND s.finished_at IS NULL`, r.ID).Scan(&working, &ready, &questions, &waiting, &paused)
	if err != nil {
		return err
	}
	var end any
	switch {
	case paused > 0:
		r.Status = "waiting"
	case working > 0:
		r.Status = "running"
	case ready > 0:
		r.Status = "queued"
	case questions > 0:
		r.Status = "waiting"
	case waiting > 0:
		r.Status = "running"
	default:
		end = now()
		r.Status = "completed"
		if len(r.State.Unhandled) > 0 {
			r.Status = "failed"
			r.State.Variables = object{}
			rows, err := tx.Query("SELECT variable_id,value_json FROM variable_values WHERE blueprint_id=?", r.BlueprintID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id string
				var val []byte
				if err = rows.Scan(&id, &val); err != nil {
					rows.Close()
					return err
				}
				r.State.Variables[id] = json.RawMessage(val)
			}
			rows.Close()
			if err = rows.Err(); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec("UPDATE runs SET status=?,checkpoint_json=?,finished_at=? WHERE id=?", r.Status, encode(r.State), end, r.ID); err != nil {
		return err
	}
	if end != nil {
		if err := finishCall(tx, r); err != nil {
			return err
		}
		return activateIfIdle(tx, r.BlueprintID)
	}
	return nil
}

func finishRecord(tx *sql.Tx, id int64, phase, exit string, out object, d *bp.Diagnostic) error {
	var raw any
	if d != nil {
		raw = encode(d)
	}
	_, err := tx.Exec("UPDATE steps SET phase=?,exit_port=?,outputs_json=?,error_json=?,finished_at=? WHERE id=?", phase, optional(exit), encode(out), raw, now(), id)
	return err
}

// 一个入口执行内的结果引用只沿实际经过的执行线传递。
func (r *Run) advance(tx *sql.Tx, p *bp.Plan, s Step, out object, exit string, d *bp.Diagnostic) error {
	a := s.Context
	if out == nil {
		out = object{}
	}
	phase := "succeeded"
	if d != nil {
		phase = "failed"
		if exit != "conflict" {
			exit = "fail"
		}
		out["error"] = d.Message
		if d.NodeID == "" {
			d.NodeID = s.NodeID
		}
	}
	if err := finishRecord(tx, s.ID, phase, exit, out, d); err != nil {
		return err
	}
	a.Refs[s.NodeID] = s.ID
	target, ok := p.Next[bp.Endpoint{s.NodeID, exit}]
	if ok {
		return enqueue(tx, r.ID, s.BranchID, target, a)
	}
	if d != nil {
		r.State.Unhandled = append(r.State.Unhandled, s.ID)
	}
	return r.endPath(tx, a, d != nil)
}

// 一条汇合后的路径可以同时属于不同遍历。帧只记录直接等待该路径的遍历，
// 更外层的归属由各自 Base 保留，等内层走完才恢复。
func (r *Run) endPath(tx *sql.Tx, a arrival, failed bool) error {
	for _, key := range a.Frames {
		loop := r.State.Loops[key]
		loop.Pending--
		loop.Failed = loop.Failed || failed
		if loop.Pending != 0 {
			continue
		}
		if loop.Failed {
			if err := r.endPath(tx, loop.Base, true); err != nil {
				return err
			}
			continue
		}
		loop.Index++
		next := arrival{Workspace: loop.Base.Workspace, Refs: loop.Base.Refs, Frames: []string{key}}
		if err := enqueue(tx, r.ID, loop.BranchID, bp.Endpoint{loop.NodeID, "item"}, next); err != nil {
			return err
		}
	}
	return nil
}

// 遍历固定首次取到的数组和范围。条件循环在每一轮开始时重新取值。
func (r *Run) iterate(tx *sql.Tx, p *bp.Plan, s Step, in object) error {
	kind := p.Nodes[s.NodeID].Kind
	var key string
	items, _ := in["items"].([]any)
	if s.InputPort == "item" {
		key = s.Context.Frames[0]
		loop := r.State.Loops[key]
		s.Context = loop.Base
		if kind == "foreach" && !loop.Break {
			var raw []byte
			if err := tx.QueryRow("SELECT inputs_json FROM steps WHERE id=?", loop.StepID).Scan(&raw); err != nil {
				return err
			}
			var first bp.Evaluation
			if err := json.Unmarshal(raw, &first); err != nil {
				return err
			}
			items, _ = first.Values["items"].([]any)
		}
	} else {
		key = strconv.FormatInt(s.ID, 10)
		if r.State.Loops == nil {
			r.State.Loops = map[string]*iteration{}
		}
		loop := &iteration{StepID: s.ID, NodeID: s.NodeID, BranchID: s.BranchID, Base: s.Context}
		if kind == "for" {
			loop.Start, loop.End, loop.Step = numberID(in["start"]), numberID(in["end"]), numberID(in["step"])
			if in["start"] == nil || in["end"] == nil || loop.Step == 0 {
				return fmt.Errorf("请指定起始值、结束值和非零步长")
			}
		}
		r.State.Loops[key] = loop
	}
	loop := r.State.Loops[key]
	out := object{"index": loop.Index}
	more := !loop.Break
	if more {
		switch kind {
		case "foreach":
			if items == nil {
				return fmt.Errorf("未提供遍历数组")
			}
			more = loop.Index < len(items)
			if more {
				out["item"] = items[loop.Index]
			}
		case "for":
			index := loop.Start + int64(loop.Index)*loop.Step
			more = loop.Step > 0 && index <= loop.End || loop.Step < 0 && index >= loop.End
			out["index"] = index
		case "while":
			var ok bool
			more, ok = in["condition"].(bool)
			if !ok {
				return fmt.Errorf("未提供循环条件")
			}
		}
	}
	if !more {
		delete(r.State.Loops, key)
		return r.advance(tx, p, s, object{}, "done", nil)
	}
	loop.Pending = 1
	s.Context = arrival{Workspace: loop.Base.Workspace, Refs: maps.Clone(loop.Base.Refs), Frames: []string{key}}
	return r.advance(tx, p, s, out, "body", nil)
}

func (r *Run) fork(tx *sql.Tx, p *bp.Plan, s Step) error {
	var targets []bp.Endpoint
	for pin := range p.Layout[s.NodeID].ExecPorts("out") {
		if to, ok := p.Next[bp.Endpoint{s.NodeID, pin.ID}]; ok {
			targets = append(targets, to)
		}
	}
	if err := finishRecord(tx, s.ID, "succeeded", "", object{}, nil); err != nil {
		return err
	}
	a := s.Context
	if len(targets) == 0 {
		return r.endPath(tx, a, false)
	}
	for _, key := range a.Frames {
		r.State.Loops[key].Pending += len(targets) - 1
	}
	for _, target := range targets {
		branch := uid()
		if values := r.State.Branches[s.BranchID]; len(values) > 0 {
			r.State.Branches[branch] = maps.Clone(values)
		}
		if err := enqueue(tx, r.ID, branch, target, a); err != nil {
			return err
		}
	}
	return nil
}

// 每路按到达顺序排队，取齐一组后才将各自上游的结果引用交给后继。
func (r *Run) join(tx *sql.Tx, p *bp.Plan, s Step) error {
	if r.State.Joins == nil {
		r.State.Joins = map[string]map[string][]int64{}
	}
	q := r.State.Joins[s.NodeID]
	if q == nil {
		q = map[string][]int64{}
		r.State.Joins[s.NodeID] = q
	}
	q[s.InputPort] = append(q[s.InputPort], s.ID)
	inputs := p.Layout[s.NodeID].ExecPorts("in")
	for pin := range inputs {
		if len(q[pin.ID]) == 0 {
			_, err := tx.Exec("UPDATE steps SET phase='waiting' WHERE id=?", s.ID)
			return err
		}
	}
	merged := arrival{Workspace: s.Context.Workspace, Refs: map[string]int64{}}
	for pin := range inputs {
		key := pin.ID
		st, err := step(tx, q[key][0])
		if err != nil {
			return err
		}
		q[key] = q[key][1:]
		if merged.Workspace != st.Context.Workspace {
			merged.Workspace = 0
		}
		if err = finishRecord(tx, st.ID, "succeeded", "next", object{}, nil); err != nil {
			return err
		}
		for node, id := range st.Context.Refs {
			prev, exists := merged.Refs[node]
			if !exists || prev == id {
				merged.Refs[node] = id
				continue
			}
			ref, err := mergeRef(tx, node, prev, id)
			if err != nil {
				return err
			}
			merged.Refs[node] = ref
		}
		for _, frame := range st.Context.Frames {
			if slices.Contains(merged.Frames, frame) {
				r.State.Loops[frame].Pending--
			} else {
				merged.Frames = append(merged.Frames, frame)
			}
		}
	}
	if target, ok := p.Next[bp.Endpoint{s.NodeID, "next"}]; ok {
		return enqueue(tx, r.ID, uid(), target, merged)
	}
	return r.endPath(tx, merged, false)
}

// 到达时的上下文保存了同一节点的前一次结果。沿引用链判断是一路更新了
// 共同祖先，还是两路各自产生了新结果。后者在真正取值时报告来源冲突。
func mergeRef(tx *sql.Tx, node string, a, b int64) (int64, error) {
	if a < 0 || b < 0 {
		return -1, nil
	}
	latest, earlier := max(a, b), min(a, b)
	for id := latest; id > earlier; {
		prev, err := step(tx, id)
		if err != nil {
			return 0, err
		}
		id = prev.Context.Refs[node]
		if id == earlier {
			return latest, nil
		}
	}
	return -1, nil
}

// 连接断开和重启时都不能确认在途操作的结果，不自动走失败出口。
func (r *Run) interrupted(tx *sql.Tx, st Step, d *bp.Diagnostic) error {
	if err := finishRecord(tx, st.ID, "interrupted", "", object{}, d); err != nil {
		return err
	}
	r.State.Unhandled = append(r.State.Unhandled, st.ID)
	return r.endPath(tx, st.Context, true)
}

func (b *Board) recoverRuns(tx *sql.Tx) error {
	if _, err := tx.Exec("UPDATE steps SET phase='ready',started_at=CASE WHEN id IN (SELECT step_id FROM agent_call_state WHERE continuation_json IS NOT NULL) THEN started_at END WHERE phase='evaluating'"); err != nil {
		return err
	}
	list, err := collect(tx, runSQL+" WHERE "+liveRuns, scanRun)
	if err != nil {
		return err
	}
	for _, r := range list {
		pending, err := collect(tx, stepSQL+" WHERE s.run_id=? AND s.phase='calling'", scanStep, r.ID)
		if err != nil {
			return err
		}
		for _, st := range pending {
			if _, err = tx.Exec("UPDATE interactions SET state='stopped',answered_at=? WHERE step_id=? AND state='pending'", now(), st.ID); err != nil {
				return err
			}
			if _, err = tx.Exec("UPDATE agent_call_state SET continuation_json=NULL WHERE step_id=?", st.ID); err != nil {
				return err
			}
			d := bp.Diagnostic{Code: "interrupted", NodeID: st.NodeID, Message: "调用已中断，请核对外部结果后决定是否重试"}
			if err = r.interrupted(tx, st, &d); err != nil {
				return err
			}
		}
		if err = r.refresh(tx); err != nil {
			return err
		}
	}
	return nil
}

func stopRun(tx *sql.Tx, r *Run) error {
	if r.FinishedAt != "" {
		return ErrConflict
	}
	ts := now()
	if _, err := tx.Exec("UPDATE interactions SET state='stopped',answered_at=? WHERE state='pending' AND step_id IN (SELECT id FROM steps WHERE run_id=?)", ts, r.ID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE agent_call_state SET continuation_json=NULL WHERE continuation_json IS NOT NULL AND step_id IN (SELECT id FROM steps WHERE run_id=?)", r.ID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE steps SET phase='stopped',finished_at=? WHERE run_id=? AND phase IN ('ready','waiting','calling','evaluating')", ts, r.ID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE runs SET status='stopped',finished_at=? WHERE id=?", ts, r.ID); err != nil {
		return err
	}
	r.Status, r.FinishedAt = "stopped", stamp(ts)
	if err := finishCall(tx, r); err != nil {
		return err
	}
	return activateIfIdle(tx, r.BlueprintID)
}

func (b *Board) cancelCalls(ids map[string]bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, a := range b.active {
		if ids[a.runID] {
			a.cancel()
		}
	}
}

func (b *Board) Stop(id string) (Run, error) {
	var r Run
	err := b.updateProject(&r.ProjectID, func(tx *sql.Tx) error {
		var err error
		r, err = runByID(tx, id)
		if err != nil {
			return err
		}
		return stopRun(tx, &r)
	})
	if err == nil {
		b.cancelCalls(map[string]bool{id: true})
	}
	return r, err
}

// StopChain 在同一写事务中确定范围并停止，已完成的上游和其他根事件保持原样。
func (b *Board) StopChain(eventID string) (object, error) {
	var root, pid string
	ids := map[string]bool{}
	err := b.updateProject(&pid, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT root_id,project_id FROM trigger_events WHERE id=?", eventID).Scan(&root, &pid); err != nil {
			return err
		}
		runs, err := collect(tx, runListSQL+" JOIN trigger_events e ON e.id=r.event_id WHERE e.root_id=? AND "+liveRuns, scanRun, root)
		if err != nil {
			return err
		}
		for _, r := range runs {
			if err := stopRun(tx, &r); err != nil {
				return err
			}
			ids[r.ID] = true
		}
		return nil
	})
	if err == nil {
		b.cancelCalls(ids)
	}
	return object{"rootId": root, "stopped": len(ids)}, err
}
