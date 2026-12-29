package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
)

func git(ctx context.Context, dir, index string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = agent.ChildEnv()
	if args[0] == "clone" {
		cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=http:https:ssh:file")
	}
	if index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := runProjectCommand(ctx, cmd)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("Git %s 失败（%w）%s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out.Bytes(), nil
}

type Artifacts struct {
	Files []string `json:"files"`
	Diff  string   `json:"diff,omitempty"`
}

// 用临时索引生成包含新增文件的补丁，保留执行代理自己的暂存区。
func (b *Board) Artifacts(ctx context.Context, t LegacyTask, binary bool) (Artifacts, error) {
	var result Artifacts
	if t.Workspace == "" {
		return result, errors.New("此任务尚未创建工作区")
	}
	if t.BaseCommit == "" {
		err := fs.WalkDir(os.DirFS(t.Workspace), ".", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && entry.Name() == ".git" {
				return fs.SkipDir
			}
			if entry.Type().IsRegular() {
				result.Files = append(result.Files, path)
			}
			return nil
		})
		return result, err
	}
	dir, err := os.MkdirTemp(filepath.Join(b.dataDir, ".tmp"), "diff-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(dir)
	index := filepath.Join(dir, "index")
	run := func(args ...string) ([]byte, error) { return git(ctx, t.Workspace, index, args...) }
	if _, err = run("read-tree", "HEAD"); err != nil {
		return result, err
	}
	if _, err = run("add", "-A"); err != nil {
		return result, err
	}
	if !binary {
		names, err := run("diff", "--cached", "--name-only", "--diff-filter=d", "-z", t.BaseCommit)
		if err != nil {
			return result, err
		}
		if len(names) > 0 {
			result.Files = strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00")
		}
	}
	args := []string{"diff", "--cached", "--no-color", "--no-ext-diff"}
	if binary {
		args = append(args, "--binary")
	}
	data, err := run(append(args, t.BaseCommit)...)
	result.Diff = string(data)
	return result, err
}
