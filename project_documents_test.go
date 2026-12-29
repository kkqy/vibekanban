package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"mime"
	"net/http/httptest"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
)

func TestDocumentsDownloadUsesLatestActiveVersions(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("试用")
	base := path + "documents"
	folder := request[board.DocumentFolder](c, "POST", path+"document-folders", bp.Values{"name": "迭代/二"}, 201)
	child := request[board.DocumentFolder](c, "POST", path+"document-folders", bp.Values{"parentId": folder.ID, "name": "需求"}, 201)
	create := func(content string) string {
		return base + "/" + request[board.DocumentDetail](c, "POST", base, bp.Values{"title": "分享规范", "folderId": child.ID, "content": content}, 201).ID
	}
	doc := create("初稿")
	request[any](c, "POST", base, bp.Values{"title": "分享规范.MD", "folderId": child.ID, "content": "第二份"}, 201)
	request[any](c, "PATCH", create("旧文件"), bp.Values{"action": "delete"}, 200)
	request[any](c, "PATCH", doc, bp.Values{"action": "edit", "baseVersion": 1, "content": "# 正文\n"}, 200)
	request[any](c, "PATCH", doc, bp.Values{"action": "edit", "baseVersion": 1, "content": "旧草稿"}, 409)
	get := func(url, filename string) []byte {
		r := httptest.NewRequest("GET", "http://localhost/api/v1/"+url, nil)
		r.RemoteAddr = "127.0.0.1:10001"
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		kind, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
		if err != nil || w.Code != 200 || kind != "attachment" || params["filename"] != filename {
			t.Fatalf("下载 %s 返回 %d %v %v", url, w.Code, w.Header(), err)
		}
		return w.Body.Bytes()
	}
	if content := string(get(doc+"/download", "分享规范.md")); content != "# 正文\n" {
		t.Fatal(content)
	}
	data := get(base+"/export", "项目文档.zip")
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 4 {
		t.Fatal("只应包含两层目录和两份未删除的文档", len(z.File))
	}
	for name, want := range map[string]string{"迭代_二/需求/分享规范.md": "# 正文\n", "迭代_二/需求/分享规范 (2).md": "第二份"} {
		if data, err := fs.ReadFile(z, name); err != nil || string(data) != want {
			t.Fatal(name, string(data), err)
		}
	}
}

func TestDocumentPatchDistinguishesOmittedAndEmptyValues(t *testing.T) {
	c := newAPIClient(t)
	base := c.project("文档修改") + "documents"
	d := request[board.DocumentDetail](c, "POST", base, bp.Values{"title": "说明", "content": "原文", "favorite": true}, 201)
	path := base + "/" + d.ID
	for _, patch := range []bp.Values{
		{"action": "favorite"},
		{"action": "append"},
		{"action": "edit", "baseVersion": 1},
		{"action": "edit", "content": "缺少原版本"},
	} {
		request[any](c, "PATCH", path, patch, 422)
	}
	if got := request[board.DocumentDetail](c, "GET", path, nil, 200); !got.Favorite || got.Content != "原文" || got.Version != 1 {
		t.Fatal("缺少必要字段时应保留原文档", got)
	}
	request[any](c, "PATCH", path, bp.Values{"action": "favorite", "favorite": false}, 200)
	cleared := request[board.DocumentDetail](c, "PATCH", path, bp.Values{"action": "edit", "baseVersion": 1, "content": ""}, 200)
	if cleared.Favorite || cleared.Content != "" || cleared.Version != 2 {
		t.Fatal("应允许显式取消收藏和清空正文", cleared)
	}
}

func TestDocumentOperationAndTaskLinkAPI(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("文档操作")
	card := request[board.Mutation](c, "POST", path+"tasks", bp.Values{"title": "整理", "status": "done"}, 201).Task
	doc := request[board.DocumentDetail](c, "POST", path+"documents", bp.Values{"title": "摘要", "taskIds": []int64{card.ID}}, 201)
	op := request[bp.Operation](c, "POST", path+"operations", bp.Operation{Name: "写入摘要", Target: "document"}, 201)
	c.addGraph(path, "汇总", true, []bp.Node{entry("start", op.ID), {ID: "append", Kind: "document.append", Inputs: map[string]bp.Values{"content": {"default": "蓝图的执行结果"}}}},
		link("start", "append"), bp.Edge{Kind: "data", From: bp.Endpoint{"start", "document"}, To: bp.Endpoint{"append", "document"}})
	event := request[board.Dispatch](c, "POST", "operations/"+op.ID+"/trigger", bp.Values{"documentId": doc.ID}, 202)
	c.wait(event.RunIDs[0], "completed")
	version := request[board.DocumentVersionDetail](c, "GET", path+"documents/"+doc.ID+"/versions/2", nil, 200)
	if version.Content != "蓝图的执行结果" || version.Source != "blueprint" || version.RunID != event.RunIDs[0] {
		t.Fatal("文档版本没有保留执行来源", version)
	}
	detail := request[struct{ Documents []bp.Values }](c, "GET", fmt.Sprintf("tasks/%d", card.ID), nil, 200)
	if len(detail.Documents) != 1 || detail.Documents[0]["id"] != doc.ID || detail.Documents[0]["content"] != nil || detail.Documents[0]["version"] != float64(2) {
		t.Fatal("任务应反查到最新文档引用，不应携带正文", detail)
	}
}
