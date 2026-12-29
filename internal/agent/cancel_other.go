//go:build !unix && !windows

package agent

import "os/exec"

// CancelWithChildren 在其他系统上使用 CommandContext 的默认取消行为。
func CancelWithChildren(cmd *exec.Cmd) {
}
