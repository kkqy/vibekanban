package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type work struct {
	run     Run
	step    Step
	plan    *bp.Plan
	node    bp.Node
	project Project
	inputs  bp.Evaluation
	session *session
	ctx     context.Context
	cancel  context.CancelFunc
}

// 断点挂起本次执行的后续步骤，已开始的外部调用仍可记录结果。
const runnable = ` NOT EXISTS(SELECT 1 FROM interactions question JOIN steps paused ON paused.id=question.step_id
 WHERE question.state='pending' AND paused.run_id=s.run_id AND json_extract(question.prompt_json,'$.kind')='breakpoint')`

func (b *Board) schedule() {
	for b.ctx.Err() == nil {
		var timer <-chan time.Time
		var due sql.NullInt64
		err := b.db.QueryRow("SELECT min(s.wake_at) FROM steps s WHERE s.phase='waiting' AND s.wake_at IS NOT NULL AND " + runnable).Scan(&due)
		if err != nil {
			log.Printf("查询等待时间失败 %v", err)
		}
		if due.Valid {
			timer = time.After(time.Until(time.UnixMilli(due.Int64)))
		}
		select {
		case <-b.ctx.Done():
			return
		case <-b.wake:
		case <-timer:
		}
		for b.ctx.Err() == nil {
			w, err := b.claim()
			if err != nil {
				log.Printf("认领蓝图步骤失败 %v", err)
				break
			}
			if w == nil {
				break
			}
			b.wg.Go(func() {
				defer w.cancel()
				defer b.release(w.step.ID)
				b.perform(w)
			})
		}
	}
}

// 同一会话只允许一轮对话在执行。等待时让出全局名额，由调度器重新分配。
func (b *Board) waitForSession(w *work, id string) {
	b.mu.Lock()
	call := b.active[w.step.ID]
	call.session = id
	for _, other := range b.active {
		if other.session == id && other.wait == nil {
			call.wait = make(chan struct{})
			b.notify()
			break
		}
	}
	b.active[w.step.ID] = call
	b.mu.Unlock()
	if call.wait != nil {
		select {
		case <-call.wait:
		case <-w.ctx.Done():
		}
	}
}

func (b *Board) release(id int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.active, id)
	b.notify()
}

// 单个调度循环认领步骤。名额已满时仍可越过排队中的代理推进普通动作。
func (b *Board) claim() (*work, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx, err := b.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	remaining := b.Concurrency()
	busySessions := map[string]bool{}
	var waiting []int64
	for id, call := range b.active {
		if call.wait != nil {
			waiting = append(waiting, id)
		} else if call.agent {
			remaining--
			busySessions[call.session] = true
		}
	}
	// 续接在取参后才知道要等哪个会话。按步骤顺序恢复，同时遵守当前并发上限。
	slices.Sort(waiting)
	for _, id := range waiting {
		if remaining <= 0 {
			break
		}
		call := b.active[id]
		if busySessions[call.session] {
			continue
		}
		busySessions[call.session] = true
		remaining--
		close(call.wait)
		call.wait = nil
		b.active[id] = call
	}
	var after int64
	for {
		s, err := scanStep(tx.QueryRow(stepSQL+" WHERE (s.phase='ready' OR (s.phase='waiting' AND s.wake_at<=?)) AND s.id>? AND "+runnable+" ORDER BY s.id LIMIT 1", now(), after))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		r, err := runByID(tx, s.RunID)
		if err != nil {
			return nil, err
		}
		p, err := b.plan(tx, r.BlueprintID, r.Version)
		if err != nil {
			return nil, err
		}
		n := p.Nodes[s.NodeID]
		agent := n.IsAgentCall()
		if agent && remaining <= 0 {
			after = s.ID
			continue
		}
		pr, err := project(tx, r.ProjectID)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec("UPDATE steps SET phase='evaluating',started_at=coalesce(started_at,?) WHERE id=?", now(), s.ID); err != nil {
			return nil, err
		}
		if _, err = tx.Exec("UPDATE runs SET status='running' WHERE id=?", r.ID); err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithCancel(b.ctx)
		b.active[s.ID] = runningCall{runID: r.ID, agent: agent, cancel: cancel}
		return &work{run: r, step: s, plan: p, node: n, project: pr, ctx: ctx, cancel: cancel}, nil
	}
}

func (b *Board) resolve(w *work) (bp.Evaluation, *bp.Diagnostic) {
	p := w.project
	outputs := map[int64]object{}
	return w.plan.ResolveInputs(w.node.ID, bp.Reads{
		Output: func(node, pin string) (any, error) {
			ref := w.step.Context.Refs[node]
			if ref == 0 {
				return nil, nil
			}
			if ref < 0 {
				return nil, fmt.Errorf("节点 %s 在汇合后有多个输出来源", w.plan.Label(node))
			}
			if outputs[ref] == nil {
				var raw []byte
				if err := b.db.QueryRow("SELECT outputs_json FROM steps WHERE id=?", ref).Scan(&raw); err != nil {
					return nil, err
				}
				var out object
				if err := json.Unmarshal(raw, &out); err != nil {
					return nil, err
				}
				outputs[ref] = out
			}
			return outputs[ref][pin], nil
		},
		Default: func(t string, v any) (any, error) { return resolveDefault(b.db, p, t, v) },
		Read: func(n bp.Node, in object) (any, error) {
			switch n.Kind {
			case "project.name":
				return p.Name, nil
			case "project.path":
				return p.Path, nil
			case "project.description":
				return p.Description, nil
			case "variable.get":
				if v, ok := w.plan.Graph.Variable(n.Str("variableId")); ok && v.Local() {
					return w.run.localValue(v, w.step.BranchID), nil
				}
				v, err := variable(b.db, w.run.BlueprintID, n.Str("variableId"))
				return v.Value, err
			case "agent.default", "agent.profile":
				id := p.DefaultProfileID
				if n.Kind == "agent.profile" {
					id = n.Str("profileId")
				}
				v, err := profile(b.db, id)
				return v.Value, err
			case "session.agent":
				s, err := readSession(b.db, p.ID, in)
				return s.Value, err
			case "task.session.get":
				return taskSession(b.db, p.ID, in)
			case "task.get":
				t, err := task(b.db, numberID(in["id"]))
				if err != nil || t.ProjectID != p.ID {
					return nil, errors.New("未找到项目任务")
				}
				return bp.Decode[object](t), nil
			case "task.history", "task.results":
				t, _ := in["task"].(object)
				id := numberID(t["id"])
				current, err := task(b.db, id)
				if err != nil || current.ProjectID != p.ID {
					return nil, errors.New("请选择当前项目的任务")
				}
				values := []any{}
				if n.Kind == "task.history" {
					runs, err := b.taskRuns(id)
					if err != nil {
						return nil, err
					}
					for _, r := range runs {
						values = append(values, object{"id": r.ID, "blueprintId": r.BlueprintID, "version": float64(r.Version), "status": r.Status, "eventId": r.EventID, "createdAt": r.CreatedAt, "finishedAt": r.FinishedAt})
					}
				} else {
					list, err := b.taskResults(id)
					if err != nil {
						return nil, err
					}
					for _, result := range list {
						record := bp.Decode[object](result)
						out := record["outputs"].(object)
						record["text"] = resultText(out)
						files, _ := out["files"].([]any)
						paths := []any{}
						for _, file := range files {
							if path, ok := file.(string); ok {
								paths = append(paths, path)
							}
						}
						record["files"] = paths
						record["outputs"] = bp.Render(out)
						values = append(values, record)
					}
				}
				return values, nil
			case "run.info":
				r := w.run
				e, err := scanEvent(b.db.QueryRow(eventSQL+" WHERE id=?", r.EventID))
				if err != nil {
					return nil, err
				}
				return object{"id": r.ID, "branchId": w.step.BranchID, "projectId": p.ID, "blueprintId": r.BlueprintID, "version": float64(r.Version), "createdAt": r.CreatedAt, "eventId": r.EventID, "event": e["kind"], "source": e["source"], "triggeredAt": e["createdAt"]}, nil
			case "board.stats":
				var todo, doing, done int
				err := b.db.QueryRow(`SELECT count(*) FILTER(WHERE status='todo'),count(*) FILTER(WHERE status='doing'),count(*) FILTER(WHERE status='done')
				 FROM cards WHERE project_id=? AND (archived_at IS NULL OR ?)`, p.ID, in["includeArchived"] == true).Scan(&todo, &doing, &done)
				return object{"todo": float64(todo), "doing": float64(doing), "done": float64(done), "total": float64(todo + doing + done)}, err
			case "board.list":
				list, err := cards(b.db, p.ID, in["includeArchived"] == true)
				return bp.Decode[[]any](list), err
			case "file.read", "file.exists", "file.list", "file.search":
				return readFiles(w.ctx, p.Path, n, in)
			}
			return nil, fmt.Errorf("不支持的读取节点 %s", n.Kind)
		},
	})
}

func (b *Board) perform(w *work) {
	var d *bp.Diagnostic
	var out, call object
	delayDone := w.node.Kind == "delay" && w.step.WakeAt > 0
	evaluate := w.step.InputPort != "item"
	if !evaluate && w.node.Kind == "while" {
		evaluate = !w.run.State.Loops[w.step.Context.Frames[0]].Break
	}
	if !delayDone && evaluate {
		w.inputs, d = b.resolve(w)
	}
	if d == nil && w.node.Kind == "session.continue" {
		if id := sessionID(w.inputs.Values); id != "" {
			b.waitForSession(w, id)
		}
	}
	external := false
	exit := "next"
	if d == nil && w.ctx.Err() == nil {
		switch w.node.Kind {
		case "agent.call", "session.continue", "mcp.call", "file.write", "file.append", "project.command":
			external = true
			out, call, d = b.external(w)
			if w.node.Kind == "project.command" && d == nil && out["code"] != 0 {
				exit = "notPassed"
			}
		case "git.status", "git.diff", "git.log":
			external = true
			ctx, cancel := context.WithTimeout(w.ctx, b.settings.Load().limit)
			var err error
			out, err = queryGit(ctx, w.project.Path, w.node.Kind, w.inputs.Values)
			cancel()
			if err != nil {
				d = &bp.Diagnostic{Code: "git_failed", NodeID: w.node.ID, Message: err.Error()}
			}
		}
	}
	if w.ctx.Err() != nil {
		return
	}
	finish := func(tx *sql.Tx) error {
		s, err := step(tx, w.step.ID)
		if err != nil {
			return err
		}
		if s.Phase == "stopped" {
			return nil
		}
		r, err := runByID(tx, w.run.ID)
		if err != nil {
			return err
		}
		var details any
		if call != nil {
			details = encode(call)
		}
		if !delayDone {
			if _, err = tx.Exec("UPDATE steps SET inputs_json=?,call_json=? WHERE id=?", encode(w.inputs), details, s.ID); err != nil {
				return err
			}
		}
		if d != nil || external {
			if w.session != nil && out["session"] != nil {
				ts := now()
				_, err = tx.Exec(`INSERT INTO sessions(id,project_id,binding_json,created_at,updated_at) VALUES(?,?,?,?,?)
					ON CONFLICT(id) DO UPDATE SET updated_at=excluded.updated_at`, w.session.ID, w.project.ID, encode(w.session), ts, ts)
				if err != nil {
					return err
				}
			}
			if s.InputPort == "item" {
				key := s.Context.Frames[0]
				// 条件失败时从循环外走失败出口，无后继时保留帧供原位置重试。
				s.Context = r.State.Loops[key].Base
				if _, handled := w.plan.Next[bp.Endpoint{s.NodeID, "fail"}]; handled {
					delete(r.State.Loops, key)
				}
			}
			err = r.advance(tx, w.plan, s, out, exit, d)
		} else {
			err = b.local(tx, &r, w)
		}
		if err != nil {
			return err
		}
		return r.refresh(tx)
	}
	if err := b.update(finish); err != nil {
		// 本地动作未提交时，其副作用与后继一并回滚，再记录该步骤的失败出口。
		d = &bp.Diagnostic{Code: "action_failed", NodeID: w.node.ID, Message: err.Error()}
		if nextErr := b.update(finish); nextErr != nil {
			log.Printf("记录步骤 %d 失败 %v", w.step.ID, nextErr)
		}
	}
}

func (b *Board) local(tx *sql.Tx, r *Run, w *work) error {
	n, s, p, in := w.node, w.step, w.plan, w.inputs.Values
	origin := Origin{r.ID, s.ID}
	out, exit := object{}, "next"
	switch n.Kind {
	case "task.session.set", "task.session.remove":
		if err := changeTaskSession(tx, r, n.Kind, in, out); err != nil {
			return err
		}
	case "event.task", "event.operation":
		result, err := eventOutputs(tx, *r, p)
		if err != nil {
			return err
		}
		out = result
	case "task.note":
		t, _ := in["task"].(object)
		id := numberID(t["id"])
		v, err := task(tx, id)
		if err != nil || v.ProjectID != r.ProjectID {
			return errors.New("请选择当前项目的任务")
		}
		if strings.TrimSpace(bp.Text(in["text"])) == "" && len(bp.Decode[[]string](in["files"])) == 0 {
			return errors.New("请填写记录或关联文件")
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO run_tasks VALUES(?,?)", r.ID, id); err != nil {
			return err
		}
		out["noteTaskId"], out["text"] = id, bp.Text(in["text"])
		out["files"] = []string{}
		if in["files"] != nil {
			out["files"] = in["files"]
		}
	case "task.create", "task.edit", "task.delete", "task.archive", "task.restore":
		var id int64
		if n.Kind != "task.create" {
			obj, _ := in["task"].(object)
			id = numberID(obj["id"])
			if id <= 0 {
				return errors.New("未提供目标任务")
			}
		}
		patch := object{}
		for _, k := range []string{"title", "content", "status"} {
			if v, ok := in[k]; ok {
				patch[k] = v
			}
		}
		if n.Kind == "task.archive" || n.Kind == "task.restore" {
			patch["archived"] = n.Kind == "task.archive"
		}
		m, err := b.changeTask(tx, r.ProjectID, id, patch, n.Kind == "task.delete", origin)
		if err != nil {
			return err
		}
		if m.Task != nil {
			out["task"] = m.Task
		} else {
			e, err := scanEvent(tx.QueryRow(eventSQL+" WHERE id=?", m.Events[0].EventID))
			if err != nil {
				return err
			}
			out["task"] = e["before"]
		}
	case "variable.set":
		v, _ := p.Graph.Variable(n.Str("variableId"))
		if v.Local() {
			value, err := r.assignLocal(p, v, s.BranchID, n.Path(), in["value"])
			if err != nil {
				return err
			}
			out["value"] = value
		} else {
			value, err := writeVariable(tx, p, r.BlueprintID, v.ID, n.Path(), in["value"])
			if err != nil {
				return err
			}
			out["value"] = value.Value
		}
	case "operation.emit":
		op, ok := p.Catalog.Operation(n.Str("operationId"))
		if !ok {
			return errors.New("没有可触发的操作")
		}
		var tid int64
		if op.Target == "task" {
			t, _ := in["task"].(object)
			tid = numberID(t["id"])
			in = maps.Clone(in)
			delete(in, "task")
		}
		d, err := b.emit(tx, r.ProjectID, op, tid, in, origin)
		if err != nil {
			return err
		}
		out["eventId"] = d.EventID
	case "switch":
		exit = n.Choice(p.Catalog, in["key"])
	case "branch":
		flag, err := n.Decide(in)
		if err != nil {
			return err
		}
		exit = "no"
		if flag {
			exit = "yes"
		}
	case "fork":
		return r.fork(tx, p, s)
	case "join":
		return r.join(tx, p, s)
	case "foreach", "for", "while":
		return r.iterate(tx, p, s, in)
	case "break", "continue":
		if len(s.Context.Frames) == 0 {
			return errors.New("当前步骤不在循环内")
		}
		if n.Kind == "break" {
			for _, key := range s.Context.Frames {
				r.State.Loops[key].Break = true
			}
		}
		exit = ""
	case "delay", "wait":
		if n.Kind == "delay" && s.WakeAt > 0 {
			break
		}
		seconds, has := in["seconds"].(float64)
		if n.Kind == "wait" {
			ready, ok := in["condition"].(bool)
			if !ok {
				return errors.New("未提供等待条件")
			}
			if ready {
				break
			}
			seconds, has = in["interval"].(float64)
			if !has || seconds <= 0 {
				return errors.New("检查间隔需要大于零")
			}
		}
		if !has || seconds < 0 {
			return errors.New("请指定非负的延时秒数")
		}
		if seconds > 0 {
			due := now() + int64(math.Ceil(seconds*1000))
			_, err := tx.Exec("UPDATE steps SET phase='waiting',wake_at=? WHERE id=?", due, s.ID)
			return err
		}
	case "gate", "once":
		if r.State.Flags == nil {
			r.State.Flags = map[string]bool{}
		}
		flag, set := r.State.Flags[n.ID]
		if !set && n.Kind == "gate" {
			flag = n.Config["open"] == true
		}
		switch s.InputPort {
		case "reset":
			flag, exit = false, "reset"
		case "open":
			flag, exit = true, "changed"
		case "close":
			flag, exit = false, "changed"
		case "toggle":
			flag, exit = !flag, "changed"
		case "in":
			if n.Kind == "once" {
				if flag {
					exit = "skipped"
				}
				flag = true
			} else if !flag {
				exit = "closed"
			}
		}
		r.State.Flags[n.ID] = flag
		if n.Kind == "gate" {
			out["open"] = flag
		}
	case "end":
		exit = ""
		out["reason"] = in["reason"]
		if n.Config["failed"] == true {
			reason := bp.Text(in["reason"])
			if reason == "" {
				reason = "分支以失败结束"
			}
			return r.advance(tx, p, s, out, "", &bp.Diagnostic{Code: "end_failed", Message: reason})
		}
	case "debug.error":
		return r.advance(tx, p, s, out, "", &bp.Diagnostic{Code: "explicit_error", Message: bp.Text(in["message"])})
	case "debug.log":
		value, ok := in["value"]
		text := "未提供"
		if ok {
			text = bp.Render(value)
			out["value"] = value
		}
		if label := bp.Text(in["label"]); label != "" {
			text = label + " · " + text
		}
		if _, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'debug',?,?)", s.ID, text, now()); err != nil {
			return err
		}
	case "ui.diff":
		out["comparison"] = in
		if _, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'display',?,?)", s.ID, bp.Text(in["title"]), now()); err != nil {
			return err
		}
	case "ui.show":
		out["text"] = bp.Text(in["text"])
		if n.Str("format") == "plain" {
			out["format"] = "plain"
		}
		if _, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'display',?,?)", s.ID, out["text"], now()); err != nil {
			return err
		}
	case "ui.input", "ui.choose", "ui.confirm", "ui.buttons", "debug.break":
		return createRequest(tx, w)
	default:
		return fmt.Errorf("无法执行 %s", n.Kind)
	}
	return r.advance(tx, p, s, out, exit, nil)
}
