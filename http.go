package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/board"
)

//go:embed web
var webFiles embed.FS

func newHandler(cfg config, b *board.Board) http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFiles, "web")
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		loggedOut, _ := r.Context().Value(logoutKey{}).(chan struct{})
		tick := time.Tick(20 * time.Second)
		controller := http.NewResponseController(w)
		scoped := r.URL.Query().Get("scoped") == "true"
		read, unsubscribe := b.Subscribe()
		defer unsubscribe()
		var changed <-chan struct{}
		var message string
		for {
			if message == "" {
				changes, next := read()
				changed = next
				message = "data: update\n\n"
				if scoped && !changes.Global {
					data, _ := json.Marshal(changes)
					message = "data: " + string(data) + "\n\n"
				}
			}
			if _, err := fmt.Fprint(w, message); err != nil || controller.Flush() != nil {
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-loggedOut:
				fmt.Fprint(w, "event: logout\ndata: logout\n\n")
				return
			case <-tick:
				message = ": keepalive\n\n"
			case <-changed:
				message = ""
			}
		}
	})
	api := func(pattern string, fn func(*http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			value, err := fn(r)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if err != nil {
				code := http.StatusBadRequest
				if errors.Is(err, board.ErrMissing) {
					code = http.StatusNotFound
				}
				w.WriteHeader(code)
				value = map[string]string{"error": err.Error()}
			}
			json.NewEncoder(w).Encode(value)
		})
	}

	previews := newWebPreviews(cfg.PreviewDomain)
	registerAPI(mux, b, previews)
	api("GET /api/board", func(r *http.Request) (any, error) {
		extensions, err := b.Extensions()
		if err != nil {
			return nil, err
		}
		providers, err := providerViews(b)
		if err != nil {
			return nil, err
		}
		settings := b.Settings()
		return map[string]any{"version": version, "projectsDir": settings.ProjectsDir, "importDir": settings.ImportDir,
			"extensions": extensions, "agents": providers, "concurrency": settings.Concurrency, "activeAgents": b.ActiveAgents(), "timeout": settings.Timeout}, nil
	})
	api("GET /api/tasks/{id}/files", func(r *http.Request) (any, error) {
		t, err := b.Legacy(taskID(r))
		if err != nil {
			return nil, err
		}
		return b.Artifacts(r.Context(), t, false)
	})
	mux.HandleFunc("GET /api/tasks/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		t, err := b.Legacy(taskID(r))
		if err != nil || t.Workspace == "" {
			http.NotFound(w, r)
			return
		}
		name := r.URL.Query().Get("path")
		file, err := os.OpenInRoot(t.Workspace, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(name)}))
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, name, info.ModTime(), file)
	})
	mux.HandleFunc("GET /api/tasks/{id}/patch", func(w http.ResponseWriter, r *http.Request) {
		t, err := b.Legacy(taskID(r))
		if err != nil || t.BaseCommit == "" {
			http.NotFound(w, r)
			return
		}
		files, err := b.Artifacts(r.Context(), t, true)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=VK-%d.patch", t.ID))
		fmt.Fprint(w, files.Diff)
	})
	api("POST /api/import", func(r *http.Request) (any, error) {
		var in struct {
			Scan     bool
			Files    []agent.ImportFile
			Selected []string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		var items []agent.Extension
		var problems []string
		if in.Scan {
			items, problems = agent.Discover(b.Settings().ImportDir)
		}
		for _, f := range in.Files {
			parsed, err := agent.ParseFile(f)
			if err != nil {
				problems = append(problems, f.Name+"："+err.Error())
				continue
			}
			items = append(items, parsed...)
		}
		var summaries []agent.Summary
		var selected []agent.Extension
		for _, item := range items {
			summaries = append(summaries, item.Summary)
			if slices.Contains(in.Selected, item.Source+"\n"+item.ID) {
				selected = append(selected, item)
			}
		}
		if len(in.Selected) > 0 {
			if len(selected) == 0 {
				return nil, errors.New("未找到选中的配置，请重新预览")
			}
			if err := b.Import(selected); err != nil {
				return nil, err
			}
		}
		return map[string]any{"items": summaries, "problems": problems, "imported": len(selected)}, nil
	})
	api("POST /api/mcp/test", func(r *http.Request) (any, error) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		return b.TestMCP(ctx, r.URL.Query().Get("id"))
	})
	api("DELETE /api/extensions", func(r *http.Request) (any, error) {
		return nil, b.RemoveExtension(r.URL.Query().Get("id"))
	})
	origin := http.NewCrossOriginProtection()
	origin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "请在看板页面内提交操作，不允许跨站写入。", http.StatusForbidden)
	}))
	return previews.handler(origin.Handler(authenticate(cfg, mux)))
}

func taskID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}
