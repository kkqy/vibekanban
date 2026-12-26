//go:build !unix

package agent

import "os/exec"

func handleCancel(cmd *exec.Cmd) {
	// 使用 CommandContext 的默认取消行为。
}
