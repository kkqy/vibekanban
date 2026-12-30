package board

import (
	"database/sql"
	"errors"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

func (b *Board) invokeModule(w *work, id string, def *nm.Node) (object, object, string, *bp.Diagnostic) {
	action := modhost.Action{
		Project: w.project, Timeout: b.settings.Load().limit, Exit: "next",
		Plan: w.plan, Node: w.node, Definition: def, Inputs: w.inputs,
		Begin: func(record object) error { return b.beginCall(w, record) },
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
