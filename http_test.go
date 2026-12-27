package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/board"
)

func TestLocalAndRemoteAccess(t *testing.T) {
	cfg := config{User: "用户", Password: "测试:密码"}
	allowed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for _, tc := range []struct {
		name, peer, host, forwarded, password string
		unset                                 bool
		want                                  int
	}{
		{"本机", "127.0.0.1:8000", "localhost:8080", "", "", false, 204},
		{"IPv6 回环", "[::1]:8000", "[::1]:8080", "", "", true, 204},
		{"远程访问无凭据", "192.0.2.1:80", "kanban.example", "", "", false, 401},
		{"远程密码错误", "192.0.2.1:80", "kanban.example", "", "错误", false, 401},
		{"正确密码", "192.0.2.1:80", "kanban.example", "", "测试:密码", false, 204},
		{"伪造本机请求头", "192.0.2.1:80", "127.0.0.1:8080", "127.0.0.1", "", false, 401},
		{"回环代理转发", "127.0.0.1:8000", "localhost:8080", "192.0.2.9", "", false, 401},
		{"未开启远程", "192.0.2.1:80", "kanban.example", "", "", true, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := cfg
			if tc.unset {
				current.Password = ""
			}
			req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/api/stream", nil)
			req.RemoteAddr = tc.peer
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-For", tc.forwarded)
			}
			if tc.password != "" {
				req.SetBasicAuth(cfg.User, tc.password)
			}
			w := httptest.NewRecorder()
			authenticate(current, allowed).ServeHTTP(w, req)
			if w.Code != tc.want || (tc.want == 401 && w.Header().Get("WWW-Authenticate") == "") {
				t.Fatalf("响应 %d，希望 %d", w.Code, tc.want)
			}
		})
	}
}

func TestCrossSiteWrites(t *testing.T) {
	cfg := config{Config: board.Config{DataDir: t.TempDir(), ProjectsDir: t.TempDir(), Concurrency: 1, Timeout: time.Minute}}
	b, err := board.Open(t.Context(), cfg.Config, agent.Runner{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	handler := newHandler(cfg, b)
	p, err := b.SaveProject("", map[string]any{"name": "测试", "path": t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []struct {
		site, origin string
		want         int
	}{
		{"cross-site", "https://other.example", 403},
		{"", "https://other.example", 403},
		{"same-origin", "http://localhost", 201},
	} {
		req := httptest.NewRequest("POST", "http://localhost/api/v1/projects/"+p.ID+"/tasks", strings.NewReader(`{"title":"已完成的任务","status":"done"}`))
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Sec-Fetch-Site", source.site)
		req.Header.Set("Origin", source.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != source.want {
			t.Fatalf("来源 %s 返回 %d，希望 %d", source.origin, w.Code, source.want)
		}
	}
	view, err := b.Board(p.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(view["cards"].([]board.Card)) != 1 {
		t.Fatal("只有同源请求可以创建任务")
	}
}

func TestImportedCredentialsStayOnServer(t *testing.T) {
	cfg := config{Config: board.Config{DataDir: t.TempDir(), ProjectsDir: t.TempDir(), Concurrency: 1, Timeout: time.Minute}}
	b, err := board.Open(t.Context(), cfg.Config, agent.Runner{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	handler := newHandler(cfg, b)
	data := `{"files":[{"name":"config.toml","content":"[mcp_servers.docs]\nurl = 'https://example.invalid/mcp'\nhttp_headers = { Authorization = 'secret-test-key' }"}],"selected":["config.toml\nmcp:docs"]}`
	for _, path := range []string{"/api/import", "/api/board"} {
		method := http.MethodGet
		if path == "/api/import" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(data))
		r.RemoteAddr = "127.0.0.1:1090"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, "mcp:docs") || strings.Contains(body, "secret-test-key") {
			t.Fatalf("扩展摘要不正确：%d %s", w.Code, body)
		}
	}
}
