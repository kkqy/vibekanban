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
	"strconv"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
)

func (b *Board) projects() []string {
	root := b.config.ProjectsDir
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		return []string{filepath.Base(root)}
	}
	entries, _ := os.ReadDir(root)
	names := []string{}
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(root, e.Name(), ".git")); err == nil {
			names = append(names, e.Name())
		}
	}
	return names
}

func git(ctx context.Context, dir, index string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = agent.ChildEnv()
	if index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Git %s 失败（%w）%s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// 同一任务再次执行会沿用原目录和未提交变更。新任务只从项目已提交的 HEAD 创建工作树。
func (b *Board) prepare(ctx context.Context, t *Task) error {
	if t.Workspace != "" {
		_, err := os.Stat(t.Workspace)
		return err
	}
	dir := filepath.Join(b.config.DataDir, "workspaces", strconv.FormatInt(t.ID, 10))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if t.Project != "" {
		project := b.config.ProjectsDir
		if _, err := os.Stat(filepath.Join(project, ".git")); err != nil {
			project = filepath.Join(project, t.Project)
		}
		head, err := git(ctx, project, "", "rev-parse", "--verify", "HEAD")
		if err != nil {
			return fmt.Errorf("项目需要至少一次提交：%w", err)
		}
		base := strings.TrimSpace(string(head))
		if _, err := git(ctx, project, "", "worktree", "add", "--detach", dir, base); err != nil {
			return err
		}
		t.BaseCommit = base
	}
	t.Workspace = dir
	return nil
}

type Artifacts struct {
	Files []string `json:"files"`
	Diff  string   `json:"diff,omitempty"`
}

// 用临时索引生成包含新增文件的补丁，保留执行代理自己的暂存区。
func (b *Board) Artifacts(ctx context.Context, t Task, binary bool) (Artifacts, error) {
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
	dir, err := os.MkdirTemp(filepath.Join(b.config.DataDir, ".tmp"), "diff-")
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
