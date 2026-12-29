package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/kkqy/vibekanban/internal/board"
)

func registerFiles(mux *http.ServeMux, b *board.Board, route routeFunc, previews *webPreviews) {
	route("GET /projects/{projectId}/files", 200, func(r *http.Request) (any, error) { return projectDirectory(b, r) })
	route("GET /projects/{projectId}/file", 200, func(r *http.Request) (any, error) {
		f, err := openProjectFile(b, r, os.O_RDONLY)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readProjectContent(f)
	})
	route("PUT /projects/{projectId}/file", 200, body(func(r *http.Request, input struct{ Text *string }) (any, error) { return saveProjectText(b, r, input) }))
	// 只整理传入的 Go 源码或选中的语句，写回文件仍由用户的保存操作完成。
	route("POST /format/go", 200, body(func(_ *http.Request, input struct{ Text *string }) (any, error) {
		if input.Text == nil {
			return nil, errors.New("请提供 Go 源码")
		}
		source, err := format.Source([]byte(*input.Text))
		if err != nil {
			return nil, fmt.Errorf("请检查 Go 语法，%w", err)
		}
		return map[string]string{"text": string(source)}, nil
	}))
	mux.HandleFunc("GET /api/v1/projects/{projectId}/media", func(w http.ResponseWriter, r *http.Request) { serveProjectMedia(b, w, r) })
	route("POST /projects/{projectId}/web-preview", 200, body(func(r *http.Request, input webPreviewInput) (any, error) {
		return previews.publish(b, r, input)
	}))
}

type projectEntry struct {
	Name      string `json:"name"`
	Directory bool   `json:"directory"`
}

func projectRoot(b *board.Board, r *http.Request) (*os.Root, error) {
	p, err := b.Project(r.PathValue("projectId"))
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(p.Path)
}

func projectDirectory(b *board.Board, r *http.Request) (any, error) {
	root, err := projectRoot(b, r)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := r.URL.Query().Get("path")
	if name == "" {
		name = "."
	}
	dir, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	items := make([]projectEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Type().IsRegular() {
			items = append(items, projectEntry{entry.Name(), entry.IsDir()})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Directory != items[j].Directory {
			return items[i].Directory
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

func openProjectFile(b *board.Board, r *http.Request, flag int) (*os.File, error) {
	root, err := projectRoot(b, r)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := r.URL.Query().Get("path")
	info, err := root.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通文件")
	}
	return root.OpenFile(name, flag, 0)
}

type projectContent struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
}

func mediaType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	// TypeScript 源文件与 MPEG 传输流共用扩展名。
	if ext == ".ts" {
		return ""
	}
	typ, _, _ := mime.ParseMediaType(mime.TypeByExtension(ext))
	switch strings.SplitN(typ, "/", 2)[0] {
	case "image", "audio", "video":
		return typ
	}
	return ""
}

func readProjectContent(f *os.File) (projectContent, error) {
	if typ := mediaType(f.Name()); typ != "" {
		return projectContent{Kind: strings.SplitN(typ, "/", 2)[0]}, nil
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return projectContent{}, err
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return projectContent{Kind: "binary"}, nil
	}
	return projectContent{Kind: "text", Text: string(data)}, nil
}

func saveProjectText(b *board.Board, r *http.Request, input struct{ Text *string }) (any, error) {
	if input.Text == nil || strings.ContainsRune(*input.Text, 0) {
		return nil, errors.New("请提供有效的文本内容")
	}
	f, err := openProjectFile(b, r, os.O_RDWR)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	current, err := readProjectContent(f)
	if err != nil {
		return nil, err
	}
	if current.Kind != "text" {
		return nil, errors.New("只能编辑文本文件")
	}
	n, err := f.WriteAt([]byte(*input.Text), 0)
	if err != nil {
		return nil, err
	}
	return struct{}{}, f.Truncate(int64(n))
}

func serveProjectMedia(b *board.Board, w http.ResponseWriter, r *http.Request) {
	f, err := openProjectFile(b, r, os.O_RDONLY)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	typ := mediaType(f.Name())
	if typ == "" || r.URL.Query().Has("download") {
		typ = "application/octet-stream"
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}
