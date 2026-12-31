package board

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kkqy/vibekanban/internal/projectcmd"
)

func git(ctx context.Context, dir, index string, args ...string) ([]byte, error) {
	return projectcmd.Git(ctx, "git", dir, index, args...)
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
	return b.workspaceDiff(ctx, t.Workspace, t.BaseCommit, "", binary, true)
}

// 待验收时只比较已经提交的版本，不把用户查看期间产生的新修改混进验收内容。
func (b *Board) workspaceDiff(ctx context.Context, path, base, commit string, binary, legacy bool) (Artifacts, error) {
	var result Artifacts
	program := "git"
	if !legacy {
		program = cmp.Or((*b.modules.Load())["git"].Settings["program"], program)
	}
	index := ""
	run := func(args ...string) ([]byte, error) {
		return projectcmd.Git(ctx, program, path, index, append([]string{"-c", "core.quotePath=false"}, args...)...)
	}
	revisions := []string{base, commit}
	if commit == "" {
		dir, err := os.MkdirTemp(filepath.Join(b.dataDir, ".tmp"), "diff-")
		if err != nil {
			return result, err
		}
		defer os.RemoveAll(dir)
		// Git 在工作树中启动，索引路径不能相对于看板的启动目录。
		index, err = filepath.Abs(filepath.Join(dir, "index"))
		if err != nil {
			return result, err
		}
		if _, err = run("read-tree", "HEAD"); err != nil {
			return result, err
		}
		if _, err = run("add", "-A"); err != nil {
			return result, err
		}
		revisions = []string{"--cached", base}
	}
	if !binary {
		args := []string{"diff", "--name-only", "-z"}
		if legacy {
			args = append(args, "--diff-filter=d")
		}
		names, err := run(append(args, revisions...)...)
		if err != nil {
			return result, err
		}
		if len(names) > 0 {
			result.Files = strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00")
		}
	}
	args := []string{"diff", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/"}
	if binary {
		args = append(args, "--binary")
	}
	data, err := run(append(args, revisions...)...)
	result.Diff = string(data)
	return result, err
}
