package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/board"
)

func TestLocalAndRemoteAccess(t *testing.T) {
	cfg := config{User: "用户", Password: "测试:密码"}
	for _, tc := range []struct {
		name, peer, host, forwarded string
		unset                       bool
		want                        int
	}{
		{"本机", "127.0.0.1:8000", "localhost:8080", "", false, 200},
		{"IPv6 回环", "[::1]:8000", "[::1]:8080", "", true, 200},
		{"远程拒绝旧认证", "192.0.2.1:80", "kanban.example", "", false, 401},
		{"伪造本机请求头", "192.0.2.1:80", "127.0.0.1:8080", "127.0.0.1", false, 401},
		{"回环代理转发", "127.0.0.1:8000", "localhost:8080", "192.0.2.9", false, 401},
		{"本机通过域名访问", "127.0.0.1:8000", "kanban.example", "", false, 401},
		{"未开启远程", "192.0.2.1:80", "kanban.example", "", true, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := cfg
			if tc.unset {
				current.Password = ""
			}
			req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/api/v1/auth/session", nil)
			req.RemoteAddr = tc.peer
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-For", tc.forwarded)
			}
			req.SetBasicAuth(cfg.User, cfg.Password)
			w := httptest.NewRecorder()
			authenticate(current, http.NewServeMux()).ServeHTTP(w, req)
			if w.Code != tc.want || w.Header().Get("WWW-Authenticate") != "" || w.Header().Get("Set-Cookie") != "" {
				t.Fatalf("响应 %d，希望 %d，无浏览器认证提示或新会话", w.Code, tc.want)
			}
			if tc.want == 200 && (!strings.Contains(w.Body.String(), `"local":true`) || strings.Contains(w.Body.String(), cfg.User)) {
				t.Fatal("本机直连应该免登录且不返回远程账号")
			}
		})
	}
}

func TestRemoteLogin(t *testing.T) {
	cfg := config{User: "用户", Password: "测试:密码"}
	b := newAPIClient(t).board
	handler := newHandler(cfg, b)
	const credentials = `{"username":"用户","password":"测试:密码"}`
	send := func(method, path, body string, cookie *http.Cookie, crossSite bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://kanban.example"+path, strings.NewReader(body))
		r.Header.Set("X-Forwarded-Proto", "https")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if crossSite {
			r.Header.Set("Origin", "https://other.example")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("WWW-Authenticate") != "" || strings.Contains(w.Body.String(), cfg.Password) {
			t.Fatalf("%s %s 返回 %d，希望 %d 且不回显密码或触发原生登录框", method, path, w.Code, want)
		}
		return w
	}
	page := send("GET", "/", "", nil, false, 200)
	if !strings.Contains(page.Body.String(), `autocomplete="current-password"`) || strings.Contains(page.Body.String(), "/app.js") {
		t.Fatal("访客应直接看到登录页")
	}
	for _, path := range []string{"/api/board", "/api/v1/projects", "/api/stream", "/api/tasks/1/file", "/api/tasks/1/patch", "/app.js"} {
		send("GET", path, "", nil, false, 401)
	}
	const login = "/api/v1/auth/login"
	send("POST", login, credentials, nil, true, 403)
	wrong := send("POST", login, `{"username":"用户","password":"错误"}`, nil, false, 401)
	if wrong.Header().Get("Set-Cookie") != "" || !strings.Contains(wrong.Body.String(), "invalid_credentials") {
		t.Fatal("密码错误时应该提示用户且不建立会话")
	}
	signIn := func() *http.Cookie {
		t.Helper()
		w := send("POST", login, credentials, nil, false, 204)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatal("登录成功后应只设置一个会话 Cookie")
		}
		c := cookies[0]
		if c.Name != "vk_session" || c.Value == "" || !c.HttpOnly || !c.Secure || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 0 || !c.Expires.IsZero() {
			t.Fatal("HTTPS 反代登录应签发仅浏览器会话有效的 Cookie")
		}
		return c
	}
	first, second := signIn(), signIn()
	const logout = "/api/v1/auth/logout"
	const session = "/api/v1/auth/session"
	send("POST", logout, "", first, true, 403)
	status := send("GET", session, "", first, false, 200)
	if !strings.Contains(status.Body.String(), `"username":"用户"`) || strings.Contains(status.Body.String(), first.Value) {
		t.Fatal("登录状态应返回当前账号，不返回会话凭据")
	}
	if root := send("GET", "/", "", first, false, 200); !strings.Contains(root.Body.String(), "/app.js") {
		t.Fatal("登录后应打开看板")
	}
	cleared := send("POST", logout, "", first, false, 204).Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge >= 0 || cleared[0].Name != first.Name {
		t.Fatal("退出应清除浏览器 Cookie")
	}
	send("GET", "/api/board", "", first, false, 401)
	send("GET", "/api/board", "", second, false, 200)
	handler = newHandler(cfg, b)
	send("GET", session, "", second, false, 401)
}

func TestLogoutClosesStream(t *testing.T) {
	c := newAPIClient(t)
	project := c.project("实时更新")
	handler := newHandler(config{User: "admin", Password: "test"}, c.board)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := &http.Client{Timeout: 5 * time.Second}
	var cookie *http.Cookie
	do := func(method, path, body string, want int) *http.Response {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Forwarded-For", "192.0.2.9")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			res.Body.Close()
			t.Fatalf("%s 返回 %d，希望 %d", path, res.StatusCode, want)
		}
		return res
	}
	login := do("POST", "/api/v1/auth/login", `{"username":"admin","password":"test"}`, 204)
	login.Body.Close()
	cookie = login.Cookies()[0]
	next := func(stream *bufio.Reader) string {
		t.Helper()
		line, err := stream.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "data: ") {
			t.Fatal(line, err)
		}
		if sep, _ := stream.ReadString('\n'); sep != "\n" {
			t.Fatal("事件缺少结束空行", sep)
		}
		return strings.TrimSpace(strings.TrimPrefix(line, "data: "))
	}
	open := func(path string) *bufio.Reader {
		res := do("GET", path, "", 200)
		t.Cleanup(func() { res.Body.Close() })
		reader := bufio.NewReader(res.Body)
		if line := next(reader); line != "update" {
			t.Fatal("建连时应完整同步", line)
		}
		return reader
	}
	legacy := open("/api/stream")
	scoped := open("/api/stream?scoped=true")
	request[any](c, "POST", project+"operations", map[string]string{"name": "扫描", "target": "project"}, 201)
	if line := next(legacy); line != "update" {
		t.Fatal("旧客户端仍应收到通用通知", line)
	}
	var event board.ViewChanges
	if err := json.Unmarshal([]byte(next(scoped)), &event); err != nil || len(event.Projects) != 1 || "projects/"+event.Projects[0]+"/" != project {
		t.Fatal("项目变更范围有误", event, err)
	}
	do("POST", "/api/v1/auth/logout", "", 204).Body.Close()
	for _, stream := range []*bufio.Reader{legacy, scoped} {
		data, err := io.ReadAll(stream)
		if err != nil || !strings.Contains(string(data), "event: logout\n") {
			t.Fatalf("退出后应通知同一会话中的其他页面并关闭实时流：%q %v", data, err)
		}
	}
}

func TestCrossSiteWrites(t *testing.T) {
	c := newAPIClient(t)
	p, err := c.board.SaveProject("", map[string]any{"name": "测试", "path": t.TempDir()})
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
		c.ServeHTTP(w, req)
		if w.Code != source.want {
			t.Fatalf("来源 %s 返回 %d，希望 %d", source.origin, w.Code, source.want)
		}
	}
	view, err := c.board.Board(p.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(view["cards"].([]board.Card)) != 1 {
		t.Fatal("只有同源请求可以创建任务")
	}
}

func TestImportedCredentialsStayOnServer(t *testing.T) {
	c := newAPIClient(t)
	data := `{"files":[{"name":"config.toml","content":"[mcp_servers.docs]\nurl = 'https://example.invalid/mcp'\nhttp_headers = { Authorization = 'secret-test-key' }"}],"selected":["config.toml\nmcp:docs"]}`
	for _, path := range []string{"/api/import", "/api/board"} {
		method := http.MethodGet
		if path == "/api/import" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(data))
		r.RemoteAddr = "127.0.0.1:1090"
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, "mcp:docs") || strings.Contains(body, "secret-test-key") {
			t.Fatalf("扩展摘要不正确：%d %s", w.Code, body)
		}
	}
}
