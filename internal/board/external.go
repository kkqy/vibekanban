package board

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

// 这些节点要读取当前执行路径的工作区或步骤引用，并能发起人工确认。
var hostActions = map[string]func(*Board, *work) (object, object, *bp.Diagnostic){
	"workspace": (*Board).workspaceAction,
	"handoff": func(b *Board, w *work) (object, object, *bp.Diagnostic) {
		if err := b.handoff(w); err != nil {
			return nil, nil, &bp.Diagnostic{Code: "handoff_failed", NodeID: w.node.ID, Message: err.Error()}
		}
		return nil, nil, nil
	},
}

func (b *Board) invokeModule(w *work, id string, def *nm.Node) (object, object, string, *bp.Diagnostic) {
	action := modhost.Action{
		StepID: w.step.ID, Resume: w.resume,
		Round: func(ctx context.Context, cancel context.CancelCauseFunc, control chan agent.Input, report object) error {
			b.mu.Lock()
			defer b.mu.Unlock()
			if report["calls"] != 1 {
				if _, err := b.writer.Exec("UPDATE steps SET call_json=json_set(call_json,'$.reported',json(?)) WHERE id=?", encode(report), w.step.ID); err != nil {
					return err
				}
			}
			call := b.active[w.step.ID]
			call.round, call.interrupt, call.control = ctx, cancel, control
			call.live, call.resumable = false, false
			b.active[w.step.ID] = call
			return nil
		},
		Event:   func(round int, session, kind string, data object) { b.agentEvent(w, round, session, kind, data) },
		Project: w.project, Timeout: b.settings.Load().limit, Exit: "next",
		Plan: w.plan, Node: w.node, Definition: def, Inputs: w.inputs,
		Begin: func(record object) error {
			if w.previousCall != nil {
				// 原步骤保留首次调用的来源和配置，各次续接的消息分别记在时间线中。
				record["requested"], record["reported"] = w.previousCall["requested"], w.previousCall["reported"]
				if report, ok := record["reported"].(object); ok {
					delete(report, "status")
				}
			}
			if src, ok := w.plan.Sources[bp.Endpoint{w.node.ID, "prompt"}]; ok && w.plan.Nodes[src[0]].Kind == "agent.handoff" {
				record["handoffStep"] = w.step.Context.Refs[src[0]]
			}
			return b.beginCall(w, record)
		},
		Log: func(msg string) {
			if w.ctx.Err() != nil {
				return
			}
			b.mu.Lock()
			defer b.mu.Unlock()
			if _, err := b.writer.Exec("INSERT INTO run_logs(step_id,kind,message,created_at) VALUES(?,'progress',?,?)", w.step.ID, msg, now()); err == nil {
				b.notifyViews(viewChange{step: w.step.ID})
			}
		},
	}
	out, record, d := b.services[id].Invoke(w.ctx, &action)
	w.commit = action.Commit
	w.waitFor = action.WaitFor
	return out, record, action.Exit, d
}

// 外部效果开始前先提交调用记录，重启时才能区别未开始与已中断的调用。
func (b *Board) beginCall(w *work, record object) error {
	inputs, details := encode(w.inputs), encode(record)
	b.mu.Lock()
	defer b.mu.Unlock()
	var id int64
	// 取参或准备调用期间也可能到达断点，开始前在同一次写入中检查。
	for {
		err := b.writer.QueryRow(`UPDATE steps AS s SET phase='calling',inputs_json=?,call_json=?
			WHERE id=? AND phase='evaluating' AND `+runnable+" RETURNING id", inputs, details, w.step.ID).Scan(&id)
		if !errors.Is(err, sql.ErrNoRows) {
			if err != nil {
				return err
			}
			break
		}
		b.mu.Unlock()
		b.waitForTurn(w)
		b.mu.Lock()
		if w.ctx.Err() != nil {
			return w.ctx.Err()
		}
	}
	if w.node.IsAgentCall() {
		call := b.active[id]
		call.calling = true
		b.active[id] = call
	}
	b.notifyViews(viewChange{project: w.run.ProjectID})
	return nil
}
