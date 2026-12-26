//go:build unix

package agent

import (
	"os/exec"
	"syscall"
)

// 取消时一并终止 CLI 启动的命令，避免任务停止后仍有进程在写工作目录。
func handleCancel(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
