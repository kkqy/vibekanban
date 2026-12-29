package main

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kkqy/vibekanban/internal/board"
)

func TestWebsitePreviewRootsAndDrafts(t *testing.T) {
	c := newAPIClient(t)
	project := request[board.Project](c, "POST", "projects", map[string]any{"managed": true, "name": "网上商店"}, 201)
	api := "projects/" + project.ID + "/web-preview"
	for file, value := range map[string]string{
		"docs/demo/index.htm":        "<link href=\"css/颜色%20%23.css\">",
		"docs/demo/css/颜色 #.css":     "body{color:red}",
		"docs/demo/js/shop.mjs":      "export const active = true",
		"docs/demo/images/logo.svg":  "<svg/>",
		"docs/demo/audio.wav":        "123456",
		"docs/demo/orders.json":      "[]",
		"docs/demo/.git/config.json": "{}",
		"docs/demo/private.go":       "package main",
		"docs/orders.json":           "[1]",
	} {
		name := filepath.Join(project.Path, file)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	publish := func(input webPreviewInput) string {
		t.Helper()
		return request[map[string]string](c, "POST", api, input, 200)["host"]
	}
	get := func(host, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "http://"+host+path, nil)
		r.RemoteAddr = "127.0.0.1:12345"
		if path == "/audio.wav" {
			r.Header.Set("Range", "bytes=1-3")
		}
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s 返回 %d，希望 %d，内容为 %s", path, w.Code, want, w.Body.String())
		}
		return w
	}
	const root = "docs/demo"
	host := publish(webPreviewInput{Root: root, Drafts: map[string]string{
		"css/颜色 #.css": "body{color:blue}",
		"orders.json":  "",
		"index.htm":    "<h1>未保存的商品页</h1>",
	}})
	if !strings.HasSuffix(host, ".localhost") {
		t.Fatalf("本机预览没有使用独立地址 %s", host)
	}
	proxied := httptest.NewRequest("GET", "http://"+host+"/", nil)
	proxied.RemoteAddr = "127.0.0.1:12345"
	proxied.Header.Set("X-Forwarded-For", "192.0.2.1")
	reply := httptest.NewRecorder()
	c.ServeHTTP(reply, proxied)
	if reply.Code != http.StatusNotFound {
		t.Fatalf("代理转发的请求访问了本机预览，响应为 %d", reply.Code)
	}
	css := "/css/" + url.PathEscape("颜色 #.css") + "?v=2"
	for _, tc := range []struct{ path, mime, content string }{
		{"/", "text/html", "<h1>未保存的商品页</h1>"},
		{css, "text/css", "body{color:blue}"},
		{"/js/shop.mjs", "text/javascript", "export const active = true"},
		{"/images/logo.svg", "image/svg+xml", "<svg/>"},
		{"/orders.json", "application/json", ""},
	} {
		w := get(host, tc.path, 200)
		if !strings.HasPrefix(w.Header().Get("Content-Type"), tc.mime) || w.Body.String() != tc.content {
			t.Fatalf("资源 %s 返回 %s %q", tc.path, w.Header().Get("Content-Type"), w.Body.String())
		}
	}
	if w := get(host, "/audio.wav", 206); w.Body.String() != "234" {
		t.Fatal("音频分段读取失败")
	}
	otherTab := publish(webPreviewInput{Root: root})
	if otherTab == host || get(otherTab, css, 200).Body.String() != "body{color:red}" {
		t.Fatal("跨标签页读取了草稿或草稿写回了文件")
	}
	parent := publish(webPreviewInput{Host: host, Root: "docs"})
	if parent == host || get(parent, "/orders.json", 200).Body.String() != "[1]" {
		t.Fatal("切换根目录没有分开预览地址")
	}
	if redirect := get(parent, "/demo?v=1", 301).Header().Get("Location"); redirect != "/demo/?v=1" {
		t.Fatalf("目录跳转路径有误 %s", redirect)
	}
	if publish(webPreviewInput{Host: host, Root: root}) != host || get(host, css, 200).Body.String() != "body{color:red}" {
		t.Fatal("清空草稿后没有重新读取磁盘")
	}
	for _, path := range []string{"/css/", "/.git/config.json", "/private.go", "/%2e%2e/orders.json", "/api/board", "/api/v1/auth/session"} {
		get(host, path, 404)
	}
	request[any](c, "POST", api, webPreviewInput{Root: "../"}, 422)
	if err := os.Symlink(filepath.Join(project.Path, "docs/orders.json"), filepath.Join(project.Path, root, "outside.json")); err == nil {
		get(host, "/outside.json", 404)
	}
}

func TestWebsitePreviewSession(t *testing.T) {
	c := newAPIClient(t)
	api := "/api/v1/" + c.project("远程预览") + "web-preview"
	handler := newHandler(config{User: "测试", Password: "示例", PreviewDomain: "preview.example"}, c.board)
	var cookie *http.Cookie
	send := func(method, host, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "https://"+host+path, strings.NewReader(body))
		if host == "kanban.example" && cookie != nil {
			r.AddCookie(cookie)
		}
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s 返回 %d，希望 %d，内容为 %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	send("POST", "kanban.example", api, "{}", 401)
	login := send("POST", "kanban.example", "/api/v1/auth/login", `{"username":"测试","password":"示例"}`, 204)
	cookie = login.Result().Cookies()[0]
	b := send("POST", "kanban.example", api, "{}", 200)
	var result map[string]string
	if err := json.Unmarshal(b.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	host := result["host"]
	if !strings.HasSuffix(host, ".preview.example") {
		t.Fatalf("错误的预览地址 %s", host)
	}
	send("GET", host, "/.vk-frame", "", 200)
	send("POST", host, api, "{}", 405)
	send("GET", host, "/api/board", "", 404)
	send("POST", "kanban.example", "/api/v1/auth/logout", "", 204)
	send("GET", host, "/.vk-frame", "", 404)

	handler = newHandler(config{User: "测试", Password: "示例"}, c.board)
	login = send("POST", "kanban.example", "/api/v1/auth/login", `{"username":"测试","password":"示例"}`, 204)
	cookie = login.Result().Cookies()[0]
	if w := send("POST", "kanban.example", api, "{}", 422); !strings.Contains(w.Body.String(), "VK_PREVIEW_DOMAIN") {
		t.Fatal("远程未设置预览域名时应说明所需的配置")
	}
}
