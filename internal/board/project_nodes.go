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
	"strconv"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func readFiles(ctx context.Context, base string, n bp.Node, in object) (any, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if n.Kind == "file.read" || n.Kind == "file.exists" {
		name := bp.Text(in["path"])
		if name == "" {
			return nil, errors.New("未提供文件路径")
		}
		if n.Kind == "file.exists" {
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
	if n.Kind == "file.search" && query == "" {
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
		if n.Kind == "file.search" {
			if n.Str("by") == "content" {
				data, err := fs.ReadFile(tree, name)
				if err != nil {
					return err
				}
				if !contains(string(data)) {
					return nil
				}
			} else if !contains(entry.Name()) {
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

// 脚本可以先退出，后台子进程仍占用输出管道。取消要持续到 Wait 读完输出，
// CommandContext 自带的监听在主进程退出时就会结束。
func runProjectCommand(ctx context.Context, cmd *exec.Cmd) error {
	agent.CancelWithChildren(cmd)
	cancel := cmd.Cancel
	cmd.Cancel = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = cancel() })
	defer stop()
	return cmd.Wait()
}

func executeCommand(ctx context.Context, dir string, c ProjectCommand) (object, error) {
	cmd := exec.CommandContext(ctx, c.Program, c.Args...)
	cmd.Dir = dir
	cmd.Env = agent.ChildEnv()
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := runProjectCommand(ctx, cmd)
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

func queryGit(ctx context.Context, dir, kind string, in object) (object, error) {
	query := func(args ...string) (string, error) {
		data, err := git(ctx, dir, "", args...)
		return string(data), err
	}
	if kind == "git.status" {
		branch, err := query("branch", "--show-current")
		if err != nil {
			return nil, err
		}
		// NUL 分隔可保留带空格、换行的文件名。重命名的第二条记录是旧路径。
		data, err := query("--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all")
		if err != nil {
			return nil, err
		}
		files, staged, unstaged, untracked := []string{}, []string{}, []string{}, []string{}
		rows := strings.Split(data, "\x00")
		for i := 0; i < len(rows); i++ {
			row := rows[i]
			if len(row) < 4 {
				continue
			}
			file := row[3:]
			files = append(files, file)
			if row[:2] == "??" {
				untracked = append(untracked, file)
				continue
			}
			if row[0] != ' ' {
				staged = append(staged, file)
			}
			if row[1] != ' ' {
				unstaged = append(unstaged, file)
			}
			if strings.ContainsAny(row[:2], "RC") {
				i++
			}
		}
		return object{"branch": strings.TrimSpace(branch), "clean": len(files) == 0, "files": files, "staged": staged, "unstaged": unstaged, "untracked": untracked}, nil
	}
	args := []string{}
	if kind == "git.log" {
		n := numberID(in["count"])
		if n <= 0 {
			return nil, errors.New("提交数量应大于零")
		}
		args = []string{"log", "--format=%h %as %an %s", "-n", strconv.FormatInt(n, 10)}
	} else {
		args = []string{"diff", "--no-color", "--no-ext-diff"}
		from, to := bp.Text(in["from"]), bp.Text(in["to"])
		if to != "" && (from == "" || in["staged"] == true) {
			return nil, errors.New("比较两个版本需要指定起始和结束版本，并关闭仅暂存区")
		}
		if in["staged"] == true {
			args = append(args, "--cached")
		}
		for _, rev := range []string{from, to} {
			if rev == "" {
				continue
			}
			hash, err := query("rev-parse", "--verify", "--end-of-options", rev+"^{tree}")
			if err != nil {
				return nil, err
			}
			args = append(args, strings.TrimSpace(hash))
		}
	}
	args = append(args, "--")
	if file := bp.Text(in["path"]); file != "" {
		args = append(args, file)
	}
	text, err := query(args...)
	if err != nil {
		return nil, err
	}
	if kind == "git.diff" {
		return object{"diff": text}, nil
	}
	text = strings.TrimSuffix(text, "\n")
	entries := []string{}
	if text != "" {
		entries = strings.Split(text, "\n")
	}
	return object{"entries": entries, "text": text}, nil
}
