//go:build !unix

package agent

import "os/exec"

// CancelWithChildren 在非 Unix 系统上使用 CommandContext 的默认取消行为。
func CancelWithChildren(cmd *exec.Cmd) {
}
