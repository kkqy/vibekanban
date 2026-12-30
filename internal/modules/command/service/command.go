package service

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules/command"
	"github.com/kkqy/vibekanban/internal/projectcmd"
)

func Bindings() modhost.Service {
	return modhost.Service{Invoke: invoke}
}

func invoke(ctx context.Context, w *modhost.Action) (bp.Values, bp.Values, *bp.Diagnostic) {
	var record bp.Values
	fail := func(err error) (bp.Values, bp.Values, *bp.Diagnostic) {
		return bp.Values{}, record, &bp.Diagnostic{Code: "call_failed", NodeID: w.Node.ID, Message: err.Error()}
	}
	id := w.Node.Str("commandId")
	idx := slices.IndexFunc(w.Project.Commands, func(c command.Spec) bool { return c.ID == id })
	if idx < 0 {
		return fail(errors.New("未找到命令，请检查项目设置"))
	}
	spec := w.Project.Commands[idx]
	dir, err := projectcmd.WorkingDir(w.Project.Path, spec.Directory)
	if err != nil {
		return fail(err)
	}
	timeout := w.Timeout
	if spec.Timeout > 0 {
		timeout = time.Duration(spec.Timeout) * time.Second
	}
	record = bp.Values{"requested": bp.Values{"command": spec, "directory": dir, "timeout": timeout.Seconds()}}
	if err := w.Begin(record); err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := executeCommand(ctx, dir, spec)
	if err != nil {
		reason := err.Error()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = "执行超过时限 " + timeout.String()
		}
		return out, record, &bp.Diagnostic{Code: "command_failed", NodeID: w.Node.ID, Message: reason}
	}
	if out["code"] != 0 {
		w.Exit = "notPassed"
	}
	return out, record, nil
}

func executeCommand(ctx context.Context, dir string, c command.Spec) (bp.Values, error) {
	cmd := exec.CommandContext(ctx, c.Program, c.Args...)
	cmd.Dir = dir
	cmd.Env = projectcmd.ChildEnv()
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := projectcmd.Run(ctx, cmd)
	result := bp.Values{"stdout": out.String(), "stderr": stderr.String(), "code": cmd.ProcessState.ExitCode()}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	// 有正常退出码的非零结果交给「未通过」，启动错误和被信号终止才走「执行失败」。
	if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
		return result, nil
	}
	return result, err
}
