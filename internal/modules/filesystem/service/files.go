package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
)

func Bindings() modhost.Service {
	return modhost.Service{Read: readFiles, Invoke: invoke}
}

func readFiles(ctx context.Context, p modhost.Project, n bp.Node, in bp.Values) (any, error) {
	kind := n.Kind
	root, err := os.OpenRoot(p.Path)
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

func invoke(_ context.Context, w *modhost.Action) (bp.Values, bp.Values, *bp.Diagnostic) {
	in := w.Inputs.Values
	record := bp.Values{"requested": bp.Values{"path": in["path"]}}
	fail := func(err error) (bp.Values, bp.Values, *bp.Diagnostic) {
		return bp.Values{}, record, &bp.Diagnostic{Code: "call_failed", NodeID: w.Node.ID, Message: err.Error()}
	}
	if err := w.Begin(record); err != nil {
		return fail(err)
	}
	out, err := writeFile(w.Project.Path, w.Node.Kind == "file.append", in)
	if err != nil {
		return fail(err)
	}
	return out, record, nil
}

func writeFile(base string, appendMode bool, in bp.Values) (bp.Values, error) {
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
	return bp.Values{"path": name, "files": []string{name}, "bytes": count}, nil
}
