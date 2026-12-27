package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type work struct {
	run     Run
	step    Step
	plan    *bp.Plan
	node    bp.Node
	project Project
	inputs  bp.Evaluation
	turn    agent.Turn
	ctx     context.Context
	cancel  context.CancelFunc
}

func (b *Board) schedule() {
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-b.wake:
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
				defer func() {
					w.cancel()
					b.mu.Lock()
					delete(b.active, w.step.ID)
					b.notify()
					b.mu.Unlock()
				}()
				b.perform(w)
			})
		}
	}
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
	remaining := b.config.Concurrency
	for _, call := range b.active {
		if call.agent {
			remaining--
		}
	}
	var after int64
	for {
		s, err := scanStep(tx.QueryRow(stepSQL+" WHERE s.phase='ready' AND s.id>? ORDER BY s.id LIMIT 1", after))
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
		agent := n.Kind == "agent.call"
		if agent && remaining <= 0 {
			after = s.ID
			continue
		}
		pr, err := project(tx, r.ProjectID)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec("UPDATE steps SET phase='evaluating',started_at=? WHERE id=?", now(), s.ID); err != nil {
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
				v, err := variable(b.db, w.run.BlueprintID, n.Str("variableId"))
				return v.Value, err
			case "agent.default", "agent.profile":
				id := p.DefaultProfileID
				if n.Kind == "agent.profile" {
					id = n.Str("profileId")
				}
				v, err := profile(b.db, id)
				return v.Value, err
			case "task.get":
				t, err := task(b.db, numberID(in["id"]))
				if err != nil || t.ProjectID != p.ID {
					return nil, errors.New("未找到项目任务")
				}
				return bp.Decode[object](t), nil
			case "board.list":
				list, err := cards(b.db, p.ID, in["includeArchived"] == true)
				return bp.Decode[[]any](list), err
			case "file.read":
				path := bp.Text(in["path"])
				if path == "" {
					return nil, errors.New("未提供文件路径")
				}
				root, err := os.OpenRoot(p.Path)
				if err != nil {
					return nil, err
				}
				defer root.Close()
				data, err := root.ReadFile(path)
				if err != nil {
					return nil, fmt.Errorf("读取 %s 失败 %w", path, err)
				}
				return string(data), nil
			}
			return nil, fmt.Errorf("不支持的读取节点 %s", n.Kind)
		},
	})
}

func (b *Board) perform(w *work) {
	var d *bp.Diagnostic
	var out, call object
	if w.step.InputPort != "item" {
		w.inputs, d = b.resolve(w)
	}
	external := w.node.Kind == "agent.call" || w.node.Kind == "mcp.call"
	if d == nil && external && w.ctx.Err() == nil {
		out, call, d = b.external(w)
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
		if _, err = tx.Exec("UPDATE steps SET inputs_json=?,call_json=? WHERE id=?", encode(w.inputs), details, s.ID); err != nil {
			return err
		}
		if external && w.turn.Reply != "" && out["sessionId"] != nil {
			_, err = tx.Exec("INSERT INTO agent_sessions(id,project_id,provider,parent_id,step_id,context_json,created_at) VALUES(?,?,'api',?,?,?,?)", out["sessionId"], w.project.ID, optional(bp.Text(w.inputs.Values["sessionId"])), s.ID, encode(w.turn), now())
			if err != nil {
				return err
			}
		}
		if d != nil || external {
			err = r.advance(tx, w.plan, s, out, "next", d)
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
	case "event.task", "event.operation":
		result, err := eventOutputs(tx, *r, p)
		if err != nil {
			return err
		}
		out = result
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
		v, err := writeVariable(tx, p, r.BlueprintID, n.Str("variableId"), n.Path(), in["value"])
		if err != nil {
			return err
		}
		out["value"] = v.Value
	case "operation.emit":
		op, ok := p.Catalog.Operation(n.Str("operationId"))
		if !ok || op.Target != "project" {
			return errors.New("没有可触发的项目操作")
		}
		d, err := b.emit(tx, r.ProjectID, op, 0, in, origin)
		if err != nil {
			return err
		}
		out["eventId"] = d.EventID
	case "branch":
		flag, ok := in["condition"].(bool)
		if !ok {
			return errors.New("未提供判断条件")
		}
		exit = "no"
		if flag {
			exit = "yes"
		}
	case "fork":
		return r.fork(tx, p, s)
	case "join":
		return r.join(tx, p, s)
	case "foreach":
		items, ok := in["items"].([]any)
		if !ok && s.InputPort != "item" {
			return errors.New("未提供遍历数组")
		}
		return r.iterate(tx, p, s, items)
	case "ui.show":
		out["text"] = in["text"]
		if _, err := tx.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'display',?,?)", s.ID, in["text"], now()); err != nil {
			return err
		}
	case "ui.input", "ui.choose":
		return createRequest(tx, w)
	default:
		return fmt.Errorf("无法执行 %s", n.Kind)
	}
	return r.advance(tx, p, s, out, exit, nil)
}
