package main

import (
	"crypto/sha256"
	"fmt"
	"mime"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
)

func TestArtifactDownloadKeepsPublishedSnapshot(t *testing.T) {
	c := newAPIClient(t)
	p := request[board.Project](c, "POST", "projects", bp.Values{"managed": true, "name": "打包"}, 201)
	base := "projects/" + p.ID + "/"
	task := request[board.Mutation](c, "POST", base+"tasks", bp.Values{"title": "交付", "status": "done"}, 201).Task
	op := request[bp.Operation](c, "POST", base+"operations", bp.Operation{Name: "发布", Target: "task"}, 201)
	c.addGraph(base, "生成产物", true, []bp.Node{
		entry("start", op),
		{ID: "publish", Kind: "artifact.publish", Inputs: map[string]bp.Values{
			"path": {"default": "output.bin"}, "name": {"default": "交付文件.bin"},
		}},
	}, link("start", "publish"))

	const content = "文件\x00\xff"
	file := filepath.Join(p.Path, "output.bin")
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	event := request[board.Dispatch](c, "POST", "operations/"+op.ID+"/trigger", bp.Values{"taskId": task.ID}, 202)
	view := c.wait(event.RunIDs[0], "completed")
	if err := os.WriteFile(file, []byte("修改后"), 0600); err != nil {
		t.Fatal(err)
	}
	items := request[[]board.Artifact](c, "GET", base+"artifacts", nil, 200)
	if len(items) != 1 || len(request[[]board.Artifact](c, "GET", c.project("其他项目")+"artifacts", nil, 200)) != 0 {
		t.Fatal("产物应只出现在来源项目", items)
	}
	a := items[0]
	if a.ID == "" || a.ProjectID != p.ID || a.RunID != view.Run.ID || !slices.Equal(a.TaskIDs, []int64{task.ID}) ||
		a.Name != "交付文件.bin" || a.Size != int64(len(content)) || a.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(content))) {
		t.Fatal("文件摘要或来源错误", a)
	}
	step := fmt.Sprintf("runs/%s/steps/%d", a.RunID, view.Steps[1].ID)
	ref := request[struct{ Outputs map[string]board.Artifact }](c, "GET", step, nil, 200).Outputs["artifact"]
	if !reflect.DeepEqual(a, ref) || !reflect.DeepEqual(a, request[board.Artifact](c, "GET", "artifacts/"+a.ID, nil, 200)) {
		t.Fatal("步骤引用与产物记录不一致", ref, a)
	}
	r := httptest.NewRequest("GET", "http://localhost/api/v1/artifacts/"+a.ID+"/download?path=output.bin", nil)
	r.RemoteAddr = "127.0.0.1:10001"
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	kind, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	if err != nil || w.Code != 200 || kind != "attachment" || params["filename"] != a.Name || w.Body.String() != content {
		t.Fatalf("下载的文件不是发布时的副本 %d %v %q", w.Code, w.Header(), w.Body.String())
	}
}
