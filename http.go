package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
		tick := time.Tick(20 * time.Second)
		controller := http.NewResponseController(w)
		message := "data: update\n\n"
		for {
			changed := b.Changed()
			if _, err := fmt.Fprint(w, message); err != nil || controller.Flush() != nil {
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-tick:
				message = ": keepalive\n\n"
			case <-changed:
				message = "data: update\n\n"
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
	api("GET /api/board", func(r *http.Request) (any, error) {
		return struct {
			board.View
			Version     string `json:"version"`
			ProjectsDir string `json:"projectsDir"`
			ImportDir   string `json:"importDir"`
		}{b.View(), version, cfg.ProjectsDir, cfg.ImportDir}, nil
	})
	api("GET /api/history", func(r *http.Request) (any, error) {
		return b.Events(0)
	})
	api("POST /api/tasks", func(r *http.Request) (any, error) {
		var in struct {
			board.Input
			Draft bool `json:"draft"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		return b.Create(in.Input, in.Draft)
	})
	api("GET /api/tasks/{id}", func(r *http.Request) (any, error) {
		t, err := b.Task(taskID(r))
		if err != nil {
			return nil, err
		}
		events, err := b.Events(t.ID)
		return map[string]any{"task": t, "events": events}, err
	})
	api("PUT /api/tasks/{id}", func(r *http.Request) (any, error) {
		var in board.Input
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		return b.Update(taskID(r), in)
	})
	api("POST /api/tasks/{id}/{action}", func(r *http.Request) (any, error) {
		var in struct{ Feedback string }
		if r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				return nil, err
			}
		}
		return b.Action(taskID(r), r.PathValue("action"), in.Feedback)
	})
	api("DELETE /api/tasks/{id}", func(r *http.Request) (any, error) {
		return nil, b.Delete(taskID(r))
	})
	api("GET /api/tasks/{id}/files", func(r *http.Request) (any, error) {
		t, err := b.Task(taskID(r))
		if err != nil {
			return nil, err
		}
		return b.Artifacts(r.Context(), t, false)
	})
	mux.HandleFunc("GET /api/tasks/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		t, err := b.Task(taskID(r))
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
		t, err := b.Task(taskID(r))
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
			items, problems = agent.Discover(cfg.ImportDir)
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
	return authenticate(cfg, origin.Handler(mux))
}

func taskID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// 只有直接访问本机回环地址才能免登录。代理转发的请求走远程鉴权，不信任客户端声明的地址。
func isLocal(r *http.Request) bool {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !peer.Addr().IsLoopback() {
		return false
	}
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-IP", "X-Forwarded-Proto"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = strings.Trim(r.Host, "[]")
	}
	ip, _ := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || ip.IsLoopback()
}

func authenticate(cfg config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			if cfg.User == "" || cfg.Password == "" {
				http.Error(w, "未开放远程访问，请在服务器上配置 VK_USERNAME 和 VK_PASSWORD。", http.StatusForbidden)
				return
			}
			user, pass, ok := r.BasicAuth()
			if !ok || user != cfg.User || pass != cfg.Password {
				w.Header().Set("WWW-Authenticate", `Basic realm="VibeKanban", charset="UTF-8"`)
				http.Error(w, "请输入正确的用户名和密码。", http.StatusUnauthorized)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
