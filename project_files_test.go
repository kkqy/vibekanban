package main

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/kkqy/vibekanban/internal/board"
)

func TestProjectFiles(t *testing.T) {
	c := newAPIClient(t)
	p := request[board.Project](c, "POST", "projects", map[string]any{"managed": true, "name": "文件测试"}, 201)
	base := "projects/" + p.ID + "/"
	if err := os.Mkdir(filepath.Join(p.Path, "文档"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"文档/a #.ts": "旧的文本内容\r\n", "a.bin": "a\x00b", "sample.mp4": "0123456789"} {
		if err := os.WriteFile(filepath.Join(p.Path, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	list := request[[]projectEntry](c, "GET", base+"files?path="+url.QueryEscape("文档"), nil, 200)
	if len(list) != 1 || list[0].Name != "a #.ts" || list[0].Directory {
		t.Fatal(list)
	}
	path := base + "file?path=" + url.QueryEscape("文档/a #.ts")
	request[any](c, "PUT", path, map[string]string{"text": "新"}, 200)
	if got := request[projectContent](c, "GET", path, nil, 200); got.Kind != "text" || got.Text != "新" {
		t.Fatal(got)
	}
	for _, name := range []string{"a.bin", "sample.mp4", "../outside"} {
		request[any](c, "PUT", base+"file?path="+name, map[string]string{"text": "新"}, 422)
	}
	r := httptest.NewRequest("GET", "http://localhost/api/v1/"+base+"media?path=sample.mp4", nil)
	r.RemoteAddr = "127.0.0.1:10001"
	r.Header.Set("Range", "bytes=2-4")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "234" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatal(w.Code, w.Body.String(), w.Header())
	}
}

func TestFormatGoSource(t *testing.T) {
	c := newAPIClient(t)
	for _, test := range []struct{ input, want string }{
		{"package demo\nfunc sum(a,b int)int{return a+b}", "package demo\n\nfunc sum(a, b int) int { return a + b }\n"},
		{"value:=a+b", "value := a + b"},
	} {
		got := request[map[string]string](c, "POST", "format/go", map[string]string{"text": test.input}, 200)
		if got["text"] != test.want {
			t.Errorf("格式化 %q 得到 %q，期望 %q", test.input, got["text"], test.want)
		}
	}
	request[any](c, "POST", "format/go", map[string]string{"text": "value :="}, 422)
}
