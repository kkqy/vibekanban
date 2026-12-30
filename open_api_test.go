package main

import (
	"encoding/json/v2"
	"net/http/httptest"
	"strings"
	"testing"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
)

func TestOpenOperationCallAndFileAccess(t *testing.T) {
	c := newAPIClient(t)
	project := c.project("报告")
	op := request[bp.Operation](c, "POST", project+"operations", bp.Operation{
		Name: "导出报告", Target: "project",
		Params:  []bp.Field{{ID: "content", Key: "body", Name: "内容", Type: "text", Required: true, Rule: bp.Values{"optional": true}}},
		Outputs: []bp.Field{{ID: "report", Key: "file", Name: "报告", Type: "artifact"}},
	}, 201)
	// 同一次执行发布两份文件，只有接入返回节点的那份可以对外下载。
	publish := func(id, name string) bp.Node {
		return bp.Node{ID: id, Kind: "artifact.publish", Inputs: map[string]bp.Values{
			"path": {"default": "report.txt"}, "name": {"default": name},
		}}
	}
	h := c.addGraph(project, "生成报告", true, []bp.Node{
		entry("observer", op),
		{ID: "other", Kind: "call.error", Inputs: map[string]bp.Values{
			"code": {"default": "OTHER"}, "message": {"default": "未选中此入口"},
		}},
		entry("start", op),
		{ID: "write", Kind: "file.write", Inputs: map[string]bp.Values{"path": {"default": "report.txt"}}},
		publish("private", "内部.txt"), publish("public", "报告.txt"),
		{ID: "done", Kind: "call.return", Config: bp.Values{"operationId": op.ID}},
	}, link("observer", "other"), link("start", "write"), link("write", "private"), link("private", "public"), link("public", "done"),
		bp.Edge{Kind: "data", From: bp.Endpoint{"start", "content"}, To: bp.Endpoint{"write", "text"}},
		bp.Edge{Kind: "data", From: bp.Endpoint{"public", "artifact"}, To: bp.Endpoint{"done", "report"}})

	a := request[board.ExternalApp](c, "POST", "apps", bp.Values{"name": "甲"}, 201)
	b := request[board.ExternalApp](c, "POST", "apps", bp.Values{"name": "乙"}, 201)
	if a.Token == "" || b.Token == "" || a.Token == b.Token {
		t.Fatal("创建应用时应分别签发密钥")
	}
	access := "operations/" + op.ID + "/access"
	settings := bp.Values{"key": "export", "enabled": true, "blueprintId": h.ID, "entryId": "start", "appIds": []string{a.ID}}
	request[any](c, "PUT", access, settings, 200)

	const root = "/api/open/v1/"
	const operation = root + "operations/export"
	open := func(token, path, body, key string, want int) []byte {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequestWithContext(t.Context(), method, "https://kanban.example"+path, strings.NewReader(body))
		if token == "" {
			// 看板本机免登录，开放接口仍要验证应用密钥。
			r.Host, r.RemoteAddr = "localhost", "127.0.0.1:10001"
		} else {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s 返回 %d，期望 %d，内容为 %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	get := func(token, path string, want int) []byte {
		t.Helper()
		return open(token, path, "", "", want)
	}
	get("", operation, 401)
	get(b.Token, operation, 404)
	open(a.Token, operation+"/calls", `{"args":{},"blueprintId":"other"}`, "", 400)
	for _, args := range []string{`{}`, `{"content":"内部字段"}`, `{"body":true}`} {
		open(a.Token, operation+"/calls", `{"args":`+args+`}`, "", 422)
	}
	if calls := request[[]board.OperationCall](c, "GET", project+"calls", nil, 200); len(calls) != 0 {
		t.Fatal("输入校验失败不能创建调用", calls)
	}
	settings["appIds"] = []string{a.ID, b.ID}
	request[any](c, "PUT", access, settings, 200)
	var schema board.OperationSchema
	if err := json.Unmarshal(get(b.Token, operation, 200), &schema); err != nil ||
		len(schema.Params) != 1 || schema.Params[0].Key != "body" || len(schema.Outputs) != 1 || schema.Outputs[0].Key != "file" {
		t.Fatal("授权应用应看到接口字段名", schema, err)
	}

	const body = `{"externalId":"order-1","args":{"body":"周报内容"}}`
	submit := func(key string) string {
		t.Helper()
		var accepted struct {
			ID string `json:"callId"`
		}
		if err := json.Unmarshal(open(a.Token, operation+"/calls", body, key, 202), &accepted); err != nil || accepted.ID == "" {
			t.Fatal("异步调用应返回调用标识", err)
		}
		return root + "calls/" + accepted.ID
	}
	first := submit("first")
	if submit("first") != first {
		t.Fatal("同一幂等键和参数应复用原调用")
	}
	open(a.Token, operation+"/calls", `{"externalId":"order-1","args":{"body":"新内容"}}`, "first", 409)
	wait := func(path string) {
		t.Helper()
		run := request[struct{ RunID string }](c, "GET", strings.TrimPrefix(path, root), nil, 200)
		c.wait(run.RunID, "completed")
	}
	wait(first)
	// 同一操作的两个监听入口都执行，但只有指定的 start 能决定调用结果。
	record := request[board.OperationCall](c, "GET", strings.TrimPrefix(first, root), nil, 200)
	event := request[struct{ Runs []board.Run }](c, "GET", "events/"+record.EventID, nil, 200)
	if len(event.Runs) != 2 || record.Source != "external" || record.AppID != a.ID {
		t.Fatal("调用应关联发起应用和一次事件", record, event)
	}
	for _, run := range event.Runs {
		if run.ID != record.RunID {
			c.wait(run.ID, "failed")
			if view := request[bp.Values](c, "GET", "runs/"+run.ID+"?summary=true", nil, 200); view["callId"] != nil {
				t.Fatal("其他监听入口不能提交答复或绑定调用")
			}
		}
	}
	var result struct {
		Status     string            `json:"status"`
		ExternalID string            `json:"externalId"`
		Result     map[string]string `json:"result"`
		Files      []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DownloadURL string `json:"downloadUrl"`
		} `json:"files"`
	}
	if err := json.Unmarshal(get(a.Token, first, 200), &result); err != nil ||
		result.Status != "succeeded" || result.ExternalID != "order-1" || len(result.Files) != 1 {
		t.Fatal("调用应只返回选中的产物", result, err)
	}
	file := result.Files[0]
	if file.ID == "" || file.Name != "报告.txt" || result.Result["file"] != file.ID || file.DownloadURL != first+"/files/"+file.ID {
		t.Fatal("结果中的文件标识应与下载地址一致", result)
	}
	if string(get(a.Token, file.DownloadURL, 200)) != "周报内容" {
		t.Fatal("下载内容与本次调用的输入不符")
	}
	get("", file.DownloadURL, 401)
	items := request[[]board.Artifact](c, "GET", project+"artifacts", nil, 200)
	if len(items) != 2 {
		t.Fatal("幂等重试只能生成一次报告", items)
	}
	for _, item := range items {
		if item.ID != file.ID {
			get(a.Token, first+"/files/"+item.ID, 404)
		}
	}
	get(b.Token, first, 404)
	get(b.Token, file.DownloadURL, 404)
	second := submit("second")
	wait(second)
	get(a.Token, second+"/files/"+file.ID, 404)

	rotated := request[board.ExternalApp](c, "POST", "apps/"+a.ID+"/rotate", bp.Values{}, 200)
	if rotated.Token == "" || rotated.Token == a.Token {
		t.Fatal("重置应签发新密钥")
	}
	get(a.Token, first, 401)
	get(rotated.Token, first, 200)
	settings["appIds"] = []string{b.ID}
	request[any](c, "PUT", access, settings, 200)
	get(rotated.Token, first, 404)
	get(rotated.Token, file.DownloadURL, 404)
	apps := request[[]bp.Values](c, "GET", "apps", nil, 200)
	if len(apps) != 2 {
		t.Fatal("应用列表应保留两个应用")
	}
	for _, item := range apps {
		if _, exposed := item["token"]; exposed {
			t.Fatal("应用列表不应再次返回密钥")
		}
	}
}
