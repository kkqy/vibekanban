// Package projectcmd 负责项目命令、Git 和外部客户端共用的子进程环境与取消。
package projectcmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// 脚本可以先退出，后台子进程仍占用输出管道。取消要持续到 Wait 读完输出，
// CommandContext 自带的监听在主进程退出时就会结束。
func Run(ctx context.Context, cmd *exec.Cmd) error {
	CancelWithChildren(cmd)
	cancel := cmd.Cancel
	cmd.Cancel = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = cancel() })
	defer stop()
	return cmd.Wait()
}

func Git(ctx context.Context, program, dir, index string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	cmd.Env = ChildEnv()
	if args[0] == "clone" {
		cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=http:https:ssh:file")
	}
	if index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := Run(ctx, cmd)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("Git %s 失败（%w）%s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out.Bytes(), nil
}

// WorkingDir 将项目命令和代理的相对工作目录解析到项目内。
func WorkingDir(base, dir string) (string, error) {
	if dir == "" || dir == "." {
		return base, nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("工作目录不可用，请选择项目内的目录 %s", dir)
	}
	return filepath.Join(base, dir), nil
}

// 看板的访问凭据及旧版内置代理密钥不参与客户端配置。
func ClientVariable(name string) bool {
	return name != "VK_PASSWORD" && name != "VK_USERNAME" && name != "VK_API_KEY"
}

func ChildEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if ClientVariable(name) {
			env = append(env, entry)
		}
	}
	return env
}
