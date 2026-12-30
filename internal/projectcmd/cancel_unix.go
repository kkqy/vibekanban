//go:build unix

package projectcmd

import (
	"os/exec"
	"syscall"
)

// CancelWithChildren 让命令在取消时一并终止其启动的子进程。
func CancelWithChildren(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
