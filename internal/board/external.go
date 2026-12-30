package board

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
	"github.com/kkqy/vibekanban/internal/projectcmd"
)

func (b *Board) invokeModule(w *work, id string, def *nm.Node) (object, object, *bp.Diagnostic) {
	action := modhost.Action{
		ProjectID: w.project.ID, ProjectDir: w.project.Path, DefaultProfileID: w.project.DefaultProfileID,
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
	return out, record, d
}

func (b *Board) projectAction(w *work) (object, object, *bp.Diagnostic) {
	n := w.node
	requested := object{}
	record := object{"requested": requested}
	fail := func(err error) (object, object, *bp.Diagnostic) {
		if len(requested) == 0 {
			record = nil
		}
		return object{}, record, &bp.Diagnostic{Code: "call_failed", NodeID: n.ID, Message: err.Error()}
	}
	if n.Kind == "file.write" || n.Kind == "file.append" {
		requested["path"] = w.inputs.Values["path"]
		if err := b.beginCall(w, record); err != nil {
			return fail(err)
		}
		out, err := writeFile(w.project.Path, n.Kind == "file.append", w.inputs.Values)
		if err != nil {
			return fail(err)
		}
		return out, record, nil
	}
	idx := slices.IndexFunc(w.project.Commands, func(c ProjectCommand) bool { return c.ID == n.Str("commandId") })
	if idx < 0 {
		return fail(errors.New("未找到命令，请检查项目设置"))
	}
	command := w.project.Commands[idx]
	dir, err := projectcmd.WorkingDir(w.project.Path, command.Directory)
	if err != nil {
		return fail(err)
	}
	timeout := b.settings.Load().limit
	if command.Timeout > 0 {
		timeout = time.Duration(command.Timeout) * time.Second
	}
	requested["command"] = command
	requested["directory"] = dir
	requested["timeout"] = timeout.Seconds()
	if err := b.beginCall(w, record); err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(w.ctx, timeout)
	defer cancel()
	out, err := executeCommand(ctx, dir, command)
	if err != nil {
		reason := err.Error()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = "执行超过时限 " + timeout.String()
		}
		return out, record, &bp.Diagnostic{Code: "command_failed", NodeID: n.ID, Message: reason}
	}
	return out, record, nil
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
