package projectcmd

import (
	"os/exec"
	"strconv"
)

// CancelWithChildren 使用系统命令结束整个进程树。
func CancelWithChildren(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
