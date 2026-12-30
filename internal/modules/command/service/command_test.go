package service

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/modules/command"
)

func TestProjectCommandTimeoutClosesChildOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("此用例依赖 Unix shell")
	}
	for _, script := range []string{"sleep 5 & echo started; wait", "sleep 5 & echo started"} {
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		start := time.Now()
		out, err := executeCommand(ctx, t.TempDir(), command.Spec{Program: "sh", Args: []string{"-c", script}})
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || out["stdout"] != "started\n" || time.Since(start) > 3*time.Second {
			t.Fatal("命令超时后子进程仍占用输出管道", script, out, err)
		}
	}
}
