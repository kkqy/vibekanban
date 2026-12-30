package board

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/projectcmd"
)

func readFiles(ctx context.Context, base, kind string, in object) (any, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if kind == "file.read" || kind == "file.exists" {
		name := bp.Text(in["path"])
		if name == "" {
			return nil, errors.New("未提供文件路径")
		}
		if kind == "file.exists" {
			info, err := root.Stat(name)
			if errors.Is(err, fs.ErrNotExist) {
				return false, nil
			}
			return err == nil && info.Mode().IsRegular(), err
		}
		data, err := root.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败 %w", name, err)
		}
		return string(data), nil
	}
	dir := path.Clean(cmp.Or(filepath.ToSlash(bp.Text(in["directory"])), "."))
	pattern := cmp.Or(bp.Text(in["pattern"]), "*")
	if _, err = path.Match(pattern, ""); err != nil {
		return nil, fmt.Errorf("请检查文件名模式 %s", pattern)
	}
	query := bp.Text(in["query"])
	if kind != "file.list" && query == "" {
		return nil, errors.New("请提供搜索文本")
	}
	contains := func(s string) bool { return strings.Contains(s, query) }
	if in["caseSensitive"] == false {
		lower := strings.ToLower(query)
		contains = func(s string) bool { return strings.Contains(strings.ToLower(s), lower) }
	}
	files := []any{}
	tree := root.FS()
	err = fs.WalkDir(tree, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() {
			if name != dir && (in["recursive"] != true || entry.Name() == ".git") {
				return fs.SkipDir
			}
			return nil
		}
		matched, _ := path.Match(pattern, entry.Name())
		if !entry.Type().IsRegular() || !matched {
			return nil
		}
		switch kind {
		case "file.search.name":
			if !contains(entry.Name()) {
				return nil
			}
		case "file.search.content":
			data, err := fs.ReadFile(tree, name)
			if err != nil {
				return err
			}
			if !contains(string(data)) {
				return nil
			}
		}
		files = append(files, name)
		return nil
	})
	return files, err
}

func writeFile(base string, appendMode bool, in object) (object, error) {
	name := bp.Text(in["path"])
	content, ok := in["text"].(string)
	if !ok || name == "" {
		return nil, errors.New("请指定文件路径和内容")
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return nil, err
	}
	flags := os.O_WRONLY | os.O_CREATE
	if appendMode {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := root.OpenFile(name, flags, 0644)
	if err != nil {
		return nil, err
	}
	count, err := f.WriteString(content)
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return object{"path": name, "files": []string{name}, "bytes": count}, nil
}

func workingDir(base, dir string) (string, error) {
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

func executeCommand(ctx context.Context, dir string, c ProjectCommand) (object, error) {
	cmd := exec.CommandContext(ctx, c.Program, c.Args...)
	cmd.Dir = dir
	cmd.Env = agent.ChildEnv()
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := projectcmd.Run(ctx, cmd)
	result := object{"stdout": out.String(), "stderr": stderr.String(), "code": cmd.ProcessState.ExitCode()}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	// 有正常退出码的非零结果交给「未通过」，启动错误和被信号终止才走「执行失败」。
	if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
		return result, nil
	}
	return result, err
}
