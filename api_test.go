package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

type apiClient struct {
	t *testing.T
	http.Handler
	board *board.Board
}

func newAPIClient(t *testing.T) apiClient {
	t.Helper()
	t.Setenv("VK_PROJECTS_DIR", t.TempDir())
	t.Setenv("VK_IMPORT_DIR", t.TempDir())
	t.Setenv("VK_DEFAULT_AGENT", "")
	t.Setenv("VK_CONCURRENCY", "1")
	t.Setenv("VK_TIMEOUT", "1m")
	c := openAPIClient(t, t.TempDir())
	t.Cleanup(func() { c.board.Close() })
	return c
}

func openAPIClient(t *testing.T, dataDir string) apiClient {
	t.Helper()
	b, err := board.Open(t.Context(), dataDir, agent.Runner{TempDir: filepath.Join(dataDir, ".tmp")})
	if err != nil {
		t.Fatal(err)
	}
	return apiClient{t, newHandler(config{DataDir: dataDir}, b), b}
}

func request[T any](c apiClient, method, path string, data any, status int) T {
	c.t.Helper()
	body, err := json.Marshal(data)
	if err != nil {
		c.t.Fatal(err)
	}
	r := httptest.NewRequest(method, "http://localhost/api/v1/"+path, bytes.NewReader(body))
	r.RemoteAddr = "127.0.0.1:10001"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != status {
		c.t.Fatalf("%s %s 返回 %d，希望 %d，内容为 %s", method, path, w.Code, status, w.Body.String())
	}
	var result T
	if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		c.t.Fatalf("%s 的响应无效 %s", path, err)
	}
	return result
}

type runView struct {
	Run           board.Run
	Event         bp.Values
	Steps         []board.Step
	ChildEventIDs []string
}

func (c apiClient) wait(id, status string) runView {
	c.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		ch := c.board.Changed()
		view := request[runView](c, "GET", "runs/"+id, nil, 200)
		if view.Run.Status == status {
			return view
		}
		if view.Run.FinishedAt != "" {
			c.t.Fatalf("执行 %s 意外结束于 %s，步骤 %+v", id, view.Run.Status, view.Steps)
		}
		select {
		case <-ch:
		case <-timeout:
			c.t.Fatalf("等待 %s 超时，当前 %s", status, view.Run.Status)
		}
	}
}

func (c apiClient) project(name string) string {
	p := request[board.Project](c, "POST", "projects", bp.Values{"managed": true, "name": name}, 201)
	return "projects/" + p.ID + "/"
}

func TestProjectDirectoryPreviewAndConflicts(t *testing.T) {
	c := newAPIClient(t)
	root := request[board.DirectoryList](c, "GET", "project-directories", nil, 200)
	plan := request[board.ProjectPreview](c, "POST", "projects/preview", bp.Values{"mode": "blank", "name": "订单"}, 200)
	if plan.Path != filepath.Join(root.Path, "订单") || len(root.Directories) != 0 {
		t.Fatal(root, plan)
	}
	// 预览后目录被占用，提交时不能覆盖，也不能悄悄改到另一个位置。
	if err := os.Mkdir(plan.Path, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(plan.Path, "readme")
	if err := os.WriteFile(file, []byte("原内容"), 0644); err != nil {
		t.Fatal(err)
	}
	in := bp.Values{"mode": "clone", "name": plan.Name, "path": plan.Path, "repository": "git@example.com:team/orders.git"}
	request[any](c, "POST", "projects", in, 409)
	suggestion := request[board.ProjectPreview](c, "POST", "projects/preview", in, 200)
	if suggestion.Conflict == "" || suggestion.Path != plan.Path+"-2" || suggestion.Name != plan.Name {
		t.Fatal(suggestion)
	}
	folder := request[board.DirectoryList](c, "GET", "project-directories?path=订单", nil, 200)
	if folder.Path != plan.Path || folder.Parent != root.Path || len(folder.Directories) != 0 {
		t.Fatal(folder)
	}
	p := request[board.Project](c, "POST", "projects", bp.Values{"mode": "existing", "path": "订单"}, 201)
	again := request[board.ProjectPreview](c, "POST", "projects/preview", bp.Values{"mode": "existing", "path": plan.Path}, 200)
	if p.Name != plan.Name || again.ExistingID != p.ID {
		t.Fatal(p, again)
	}
	request[any](c, "POST", "projects", bp.Values{"name": "另一个名字", "path": plan.Path}, 409)
	request[any](c, "POST", "projects", bp.Values{"mode": "blank", "name": p.Name, "path": "另一个目录"}, 409)
	if data, err := os.ReadFile(file); err != nil || string(data) != "原内容" {
		t.Fatal("原目录被修改", err)
	}
}

func (c apiClient) addGraph(path, name string, enabled bool, nodes []bp.Node, edges ...bp.Edge) board.Blueprint {
	graph := bp.Graph{Format: 1, Nodes: nodes, Edges: edges}
	return request[board.Blueprint](c, "POST", path+"blueprints", bp.Values{"name": name, "enabled": enabled, "graph": graph}, 201)
}

func entry(id string, op bp.Operation) bp.Node {
	return bp.Node{ID: id, Kind: "event.operation." + op.Target, Config: bp.Values{"operationId": op.ID}}
}

func link(a, b string) bp.Edge {
	return bp.Edge{Kind: "exec", From: bp.Endpoint{a, "next"}, To: bp.Endpoint{b, "in"}}
}

func TestExternalProviderSelection(t *testing.T) {
	c := newAPIClient(t)
	// 不依赖机器上已安装的客户端，通过指定可执行文件验证检测和自动选择。
	t.Setenv("PATH", t.TempDir())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	set := agent.LaunchSet{ActiveID: "work", Items: []agent.Launch{{ID: "work", Name: "工作", Executable: exe, Config: "dev", Model: "selected"}}}
	path := "providers/codex/launches"
	request[any](c, "PUT", "providers/api/launches", set, 404)
	request[any](c, "POST", "profiles", bp.Values{"name": "旧版", "value": bp.Values{"provider": "api", "model": "", "instructions": "", "mcpIds": []string{}, "skillIds": []string{}}}, 422)
	request[agent.LaunchSet](c, "PUT", path, set, 200)
	request[any](c, "PUT", path, agent.LaunchSet{ActiveID: "removed", Items: set.Items}, 422)
	providers := request[[]struct {
		ID        string
		Available bool
		Sessions  bool
		Models    []string
		Launches  agent.LaunchSet
	}](c, "GET", "providers", nil, 200)
	if len(providers) != 4 || providers[0].ID != "codex" || !providers[0].Available || !reflect.DeepEqual(providers[0].Launches, set) || !reflect.DeepEqual(providers[0].Models, []string{"selected"}) {
		t.Fatal(providers)
	}
	for _, provider := range providers {
		if !provider.Sessions {
			t.Fatalf("未声明 %s 的续接能力", provider.ID)
		}
	}
	for _, d := range request[[]bp.TypeDef](c, "GET", "types", nil, 200) {
		if d.ID == "provider" && (len(d.Members) != 4 || slices.ContainsFunc(d.Members, func(m bp.Member) bool { return m.ID == "api" })) {
			t.Fatal(d)
		}
	}
	p := request[board.Project](c, "POST", "projects", bp.Values{"name": "自动选择", "managed": true}, 201)
	if p.DefaultProfileID == "" {
		t.Fatal("没有使用指定的客户端")
	}
	set.ActiveID = ""
	request[agent.LaunchSet](c, "PUT", path, set, 200)
	list, err := c.board.Agents.Providers()
	if err != nil || list[0].Available || len(list[0].Launches.Items) != 1 {
		t.Fatal(list, err)
	}
}

func TestOperationEventAndListeners(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("文档")
	op := request[bp.Operation](c, "POST", path+"operations", bp.Operation{Name: "总结项目功能", Target: "project", Pinned: true, Params: []bp.Field{
		{ID: "scope", Name: "分析范围", Type: "text", Rule: bp.Values{"default": "整个项目"}},
		{ID: "requirements", Name: "补充要求", Type: "text", Rule: bp.Values{"optional": true}},
		{ID: "create", Name: "生成任务", Type: "bool", Rule: bp.Values{"default": true}},
	}}, 201)
	events := request[struct{ Items []any }](c, "GET", "events?operationId="+op.ID, nil, 200)
	if len(events.Items) != 0 {
		t.Fatal("定义操作时不应发出事件")
	}
	route := "operations/" + op.ID
	trigger := func() board.Dispatch {
		return request[board.Dispatch](c, "POST", route+"/trigger", bp.Values{"args": bp.Values{"create": false}}, 202)
	}
	if d := trigger(); len(d.RunIDs) != 0 || d.EventID == "" {
		t.Fatal("未关联蓝图也应保留空事件", d)
	}
	nodes := []bp.Node{entry("a", op), entry("b", op), {ID: "display", Kind: "ui.show"}}
	a := c.addGraph(path, "甲", true, nodes, link("a", "display"), bp.Edge{Kind: "data", From: bp.Endpoint{"a", "scope"}, To: bp.Endpoint{"display", "text"}})
	b := c.addGraph(path, "乙", true, nodes[:1])
	c.addGraph(path, "丙", false, nodes[:1])
	op.Name = "生成功能清单"
	renamed := request[bp.Operation](c, "PUT", route, op, 200)
	if renamed.ID != op.ID || renamed.Params[0].ID != "scope" {
		t.Fatal(renamed)
	}
	d := trigger()
	group := request[struct {
		Event bp.Values
		Runs  []board.Run
	}](c, "GET", "events/"+d.EventID, nil, 200)
	want := bp.Values{"create": false, "scope": "整个项目"}
	if group.Event["operationName"] != op.Name || !reflect.DeepEqual(group.Event["args"], want) || len(group.Runs) != 3 || len(d.RunIDs) != 3 {
		t.Fatalf("事件分发错误 %+v", group)
	}
	seen := map[string]int{}
	for i, id := range d.RunIDs {
		if group.Runs[i].ID != id {
			t.Fatal("事件记录应按入口启动顺序展示", group.Runs, d.RunIDs)
		}
		view := c.wait(id, "completed")
		seen[view.Run.BlueprintID+view.Run.EntryID]++
		if view.Run.EventID != d.EventID {
			t.Fatal(view.Run)
		}
		for _, step := range view.Steps {
			detail := request[struct{ Outputs bp.Values }](c, "GET", fmt.Sprintf("runs/%s/steps/%d", id, step.ID), nil, 200)
			expected := want
			if step.NodeID == "display" {
				expected = bp.Values{"text": "整个项目"}
			}
			if !reflect.DeepEqual(detail.Outputs, expected) {
				t.Fatalf("引脚取值错误 %v", detail.Outputs)
			}
		}
	}
	if !reflect.DeepEqual(seen, map[string]int{a.ID + "a": 1, a.ID + "b": 1, b.ID + "a": 1}) {
		t.Fatal(seen)
	}
}

func TestActiveStepsAcrossHistoryPages(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("并发等待")
	op := request[bp.Operation](c, "POST", path+"operations", bp.Operation{Name: "核对", Target: "project"}, 201)
	nodes := []bp.Node{{ID: "wait", Kind: "ui.confirm"}}
	var edges []bp.Edge
	// 同一状态的执行超过历史列表默认的 50 条。每个入口只留一个等待步骤。
	for i := range 51 {
		id := fmt.Sprintf("entry%d", i)
		nodes = append(nodes, entry(id, op))
		edges = append(edges, link(id, "wait"))
	}
	h := c.addGraph(path, "批量核对", true, nodes, edges...)
	d := request[board.Dispatch](c, "POST", "operations/"+op.ID+"/trigger", bp.Values{}, 202)
	for _, id := range d.RunIDs {
		c.wait(id, "waiting")
	}
	url := "blueprints/" + h.ID + "/active-steps?version="
	steps := request[[]board.ActiveStep](c, "GET", url+"1", nil, 200)
	seen := map[string]bool{}
	for _, s := range steps {
		if s.NodeID != "wait" || s.Phase != "waiting" || s.RequestID == "" || seen[s.RunID] || !slices.Contains(d.RunIDs, s.RunID) {
			t.Fatal(s)
		}
		seen[s.RunID] = true
	}
	if len(seen) != 51 || len(request[[]board.ActiveStep](c, "GET", url+"2", nil, 200)) != 0 {
		t.Fatalf("活动步骤缺失或跨版本显示，v1 共 %d 个", len(seen))
	}
}

func TestRunReplayAcrossStepPages(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("执行回放")
	op := request[bp.Operation](c, "POST", path+"operations", bp.Operation{Name: "批量展示", Target: "project"}, 201)
	c.addGraph(path, "核对并展示", true, []bp.Node{
		entry("start", op), {ID: "wait", Kind: "ui.confirm"},
		{ID: "loop", Kind: "for", Inputs: map[string]bp.Values{"start": {"default": 1}, "end": {"default": 26}, "step": {"default": 1}}},
		{ID: "show", Kind: "ui.show", Inputs: map[string]bp.Values{"text": {"default": "已核对"}}},
	}, link("start", "wait"),
		bp.Edge{Kind: "exec", From: bp.Endpoint{"wait", "confirm"}, To: bp.Endpoint{"loop", "in"}},
		bp.Edge{Kind: "exec", From: bp.Endpoint{"loop", "body"}, To: bp.Endpoint{"show", "in"}})
	start := func() runView {
		d := request[board.Dispatch](c, "POST", "operations/"+op.ID+"/trigger", bp.Values{}, 202)
		return c.wait(d.RunIDs[0], "waiting")
	}
	first := start()
	url := "runs/" + first.Run.ID
	type summary struct {
		Steps, CanvasSteps    []board.Step
		StepCount, ErrorCount int
		Branches              []bp.Values
	}
	live := request[summary](c, "GET", url+"?summary=true", nil, 200)
	if live.Steps != nil || !reflect.DeepEqual(live.CanvasSteps, first.Steps) || len(live.Branches) != 1 || live.Branches[0]["waitingFor"] != "confirm" {
		t.Fatal("等待时应保留请求和活动分支", live)
	}
	// 另一执行先占用一段编号，随后本次执行继续生成超过一页的步骤。
	gap := start().Steps[0].ID
	wait := first.Steps[1]
	request[any](c, "POST", "requests/"+wait.RequestID+"/answer", board.Answer{Action: "submit", Indices: []int{0}}, 200)
	all := c.wait(first.Run.ID, "completed").Steps
	done := request[summary](c, "GET", url+"?summary=true", nil, 200)
	if len(all) != 55 || done.StepCount != len(all) || done.ErrorCount != 0 || len(done.Branches) != 0 ||
		!reflect.DeepEqual(done.CanvasSteps, []board.Step{all[0], all[1], all[53], all[54]}) {
		t.Fatal("回放应保留每个节点最近的到达", done)
	}

	check := func(query string, want []board.Step, before, after bool) {
		t.Helper()
		page := request[struct {
			Items               []board.Step
			HasBefore, HasAfter bool
		}](c, "GET", url+"/steps"+query, nil, 200)
		if !reflect.DeepEqual(page.Items, want) || page.HasBefore != before || page.HasAfter != after {
			t.Fatalf("分页 %s 与完整记录不符，得到 %+v", query, page)
		}
	}
	check("", all[5:], true, false)
	check("?after=0&limit=3", all[:3], false, true)
	check(fmt.Sprintf("?after=%d&limit=3", wait.ID), all[2:5], true, true)
	check(fmt.Sprintf("?before=%d&limit=3", gap), all[:2], false, true)
	check(fmt.Sprintf("?around=%d&limit=3", all[2].ID), all[1:4], true, true)
	check(fmt.Sprintf("?around=%d&limit=3", all[54].ID), all[52:], true, false)
	check(fmt.Sprintf("?nodeId=loop&around=%d&limit=1", all[2].ID), all[2:3], false, true)
	check("?errors=true", []board.Step{}, false, false)
	request[any](c, "GET", fmt.Sprintf("%s/steps?around=%d", url, gap), nil, 404)
	request[any](c, "GET", fmt.Sprintf("%s/steps?around=%d&nodeId=loop", url, wait.ID), nil, 404)
	request[any](c, "GET", "runs/missing/steps", nil, 404)
	for _, query := range []string{"before=1&after=0", "after=0&around=1", "before=0", "after=-1", "around=x", "limit=0", "limit=101"} {
		request[any](c, "GET", url+"/steps?"+query, nil, 400)
	}
}

func TestTaskRequestsKeepSeparateTargetsAndAnswers(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("任务交互")
	op := request[bp.Operation](c, "POST", path+"operations", bp.Operation{Name: "拆分子任务", Target: "task"}, 201)
	c.addGraph(path, "选择子任务", true, []bp.Node{entry("e", op),
		{ID: "q", Kind: "ui.choose.multiple", Config: bp.Values{"itemType": "text", "min": 0}, Inputs: map[string]bp.Values{"items": {"default": []string{"开发", "测试"}}}},
		{ID: "show", Kind: "ui.show", Inputs: map[string]bp.Values{"text": {"default": "已选择"}}}}, link("e", "q"), link("q", "show"))
	type target struct {
		task          board.Task
		run, question string
	}
	var targets []target
	for _, title := range []string{"导出订单", "导入订单"} {
		m := request[board.Mutation](c, "POST", path+"tasks", bp.Values{"title": title, "status": "done"}, 201)
		d := request[board.Dispatch](c, "POST", "operations/"+op.ID+"/trigger", bp.Values{"taskId": m.Task.ID}, 202)
		view := c.wait(d.RunIDs[0], "waiting")
		q := request[[]bp.Values](c, "GET", fmt.Sprintf("requests?summary=true&taskId=%d", m.Task.ID), nil, 200)
		id := view.Steps[1].RequestID
		if len(q) != 1 || q[0]["runId"] != view.Run.ID || q[0]["id"] != id || q[0]["multiple"] != true || view.Event["task"].(bp.Values)["title"] != title {
			t.Fatal(q, view)
		}
		full := request[bp.Values](c, "GET", "requests/"+id, nil, 200)
		if !reflect.DeepEqual(full["items"], []any{"开发", "测试"}) {
			t.Fatal("详情应保留原始候选项", full)
		}
		delete(full, "items")
		if !reflect.DeepEqual(q[0], full) {
			t.Fatal("选择请求的摘要只应省略候选项", q[0], full)
		}
		targets = append(targets, target{*m.Task, view.Run.ID, id})
	}
	first, second := targets[0], targets[1]
	answer := func(id, action string, indices []int) {
		data := bp.Values{"action": action}
		if indices != nil {
			data["indices"] = indices
		}
		request[bp.Values](c, "POST", "requests/"+id+"/answer", data, 200)
	}
	answer(second.question, "submit", []int{})
	done := c.wait(second.run, "completed")
	if len(done.Steps) != 3 || done.Steps[1].ExitPort != "next" {
		t.Fatal(done)
	}
	detail := request[struct{ Outputs bp.Values }](c, "GET", fmt.Sprintf("runs/%s/steps/%d", second.run, done.Steps[1].ID), nil, 200)
	if !reflect.DeepEqual(detail.Outputs["selected"], []any{}) {
		t.Fatalf("空选丢失 %v", detail.Outputs)
	}
	pending := request[[]bp.Values](c, "GET", "requests", nil, 200)
	if len(pending) != 1 || pending[0]["id"] != first.question || !reflect.DeepEqual(pending[0]["items"], []any{"开发", "测试"}) {
		t.Fatal(pending)
	}
	answer(first.question, "cancel", nil)
	cancel := c.wait(first.run, "completed")
	if len(cancel.Steps) != 2 || cancel.Steps[1].ExitPort != "cancel" {
		t.Fatal(cancel)
	}
	for i, want := range targets {
		path := fmt.Sprintf("tasks/%d", want.task.ID)
		view := request[struct {
			Card    board.Card
			Results []bp.Values
		}](c, "GET", path, nil, 200)
		if !reflect.DeepEqual(view.Card.Task, want.task) || len(view.Results) != i || len(view.Card.Requests) != 0 {
			t.Fatal(view)
		}
		summary := request[bp.Values](c, "GET", path+"?summary=true", nil, 200)
		if _, ok := summary["results"]; ok || summary["resultCount"] != float64(len(view.Results)) {
			t.Fatal("任务摘要只应返回成果数", summary)
		}
	}
}

func TestCopiedOperationUsesTargetProjectAndCreatesIndependentRun(t *testing.T) {
	c := newAPIClient(t)
	source := c.project("来源")
	target := request[board.Project](c, "POST", "projects", bp.Values{"managed": true, "name": "目标项目", "description": "目标说明"}, 201)
	path := "projects/" + target.ID + "/"
	original := request[bp.Operation](c, "POST", source+"operations", bp.Operation{Target: "project", Name: "项目确认", Params: []bp.Field{
		{ID: "info", Name: "说明", Type: "text", Rule: bp.Values{"optional": true}},
	}}, 201)
	copied := request[bp.Operation](c, "POST", "operations/"+original.ID+"/copy", bp.Values{"projectId": target.ID}, 201)
	if copied.ID == original.ID || copied.ListenerCount != 0 {
		t.Fatalf("应创建独立操作 %+v", copied)
	}
	parent := request[bp.Operation](c, "POST", path+"operations", bp.Operation{Target: "project", Name: "开始盘点"}, 201)
	c.addGraph(path, "请求确认", true, []bp.Node{entry("e", copied),
		{ID: "q", Kind: "ui.input", Config: bp.Values{"fields": []bp.Field{
			{ID: "name", Name: "名称", Type: "text", Rule: bp.Values{"optional": true}},
			{ID: "status", Name: "状态", Type: "enum:status", Rule: bp.Values{"default": "todo"}},
			{ID: "ok", Name: "确认", Type: "bool", Rule: bp.Values{"default": true}},
		}}}}, link("e", "q"), bp.Edge{Kind: "data", From: bp.Endpoint{"e", "info"}, To: bp.Endpoint{"q", "prompt"}})
	c.addGraph(path, "盘点", true, []bp.Node{entry("e", parent),
		{ID: "project", Kind: "project.info", Expand: []bp.Projection{
			{ID: "name", Port: "value", Path: []string{"name"}},
			{ID: "path", Port: "value", Path: []string{"path"}},
			{ID: "desc", Port: "value", Path: []string{"description"}},
		}},
		{ID: "emit", Kind: "operation.emit.project", Config: bp.Values{"operationId": copied.ID}},
		{ID: "first", Kind: "ui.show"}, {ID: "last", Kind: "ui.show"}},
		link("e", "emit"), link("emit", "first"), link("first", "last"),
		bp.Edge{Kind: "data", From: bp.Endpoint{"project", "desc"}, To: bp.Endpoint{"emit", "info"}},
		bp.Edge{Kind: "data", From: bp.Endpoint{"project", "name"}, To: bp.Endpoint{"first", "text"}},
		bp.Edge{Kind: "data", From: bp.Endpoint{"project", "path"}, To: bp.Endpoint{"last", "text"}})
	d := request[board.Dispatch](c, "POST", "operations/"+parent.ID+"/trigger", bp.Values{}, 202)
	view := c.wait(d.RunIDs[0], "completed")
	if len(view.ChildEventIDs) != 1 || len(view.Steps) != 4 {
		t.Fatal(view)
	}
	for i, want := range []string{target.Name, target.Path} {
		detail := request[struct{ Outputs bp.Values }](c, "GET", fmt.Sprintf("runs/%s/steps/%d", view.Run.ID, view.Steps[i+2].ID), nil, 200)
		if detail.Outputs["text"] != want {
			t.Fatal(detail, want)
		}
	}
	child := request[struct {
		Event bp.Values
		Runs  []board.Run
	}](c, "GET", "events/"+view.ChildEventIDs[0], nil, 200)
	if child.Event["source"] != "blueprint" || child.Event["parentRunId"] != view.Run.ID || child.Event["parentStepId"] != float64(view.Steps[1].ID) || len(child.Runs) != 1 {
		t.Fatal(child)
	}
	runID := child.Runs[0].ID
	waiting := c.wait(runID, "waiting")
	step := waiting.Steps[1]
	req := "requests/" + step.RequestID
	q := request[bp.Values](c, "GET", req, nil, 200)
	if q["prompt"] != target.Description || q["projectId"] != target.ID {
		t.Fatal(q)
	}
	values := bp.Values{"name": "新增项目", "status": "doing", "ok": false}
	request[bp.Values](c, "POST", req+"/answer", bp.Values{"action": "submit", "values": values}, 200)
	c.wait(runID, "completed")
	detail := request[struct{ Outputs bp.Values }](c, "GET", fmt.Sprintf("runs/%s/steps/%d", runID, step.ID), nil, 200)
	if !reflect.DeepEqual(detail.Outputs, values) {
		t.Fatal(detail)
	}
}

func TestRestoreInventoryKeepsConnections(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("工作区")
	read := func() bp.Operation { return request[bp.Catalog](c, "GET", path+"catalog", nil, 200).Operations[0] }
	original := read()
	edited := original
	edited.Name, edited.Pinned, edited.Params = "自定义统计", true, []bp.Field{}
	op := "operations/" + original.ID
	request[bp.Operation](c, "PUT", op, edited, 200)
	request[bp.Operation](c, "POST", op+"/reset", nil, 200)
	original.Pinned = true
	if actual := read(); !reflect.DeepEqual(actual, original) || actual.ListenerCount != 1 {
		t.Fatalf("恢复后的参数与原入口不匹配 %+v", actual)
	}
}

func TestSupplierReferencesAndDefaults(t *testing.T) {
	c := newAPIClient(t)
	t.Setenv("WORKSPACE_TOKEN", "")
	create := agent.Supplier{Name: "团队网关", KeyEnv: "WORKSPACE_TOKEN", Clients: map[string]agent.Endpoint{
		"claude": {Protocol: "anthropic", Auth: "bearer", BaseURL: "https://example.test", Models: []string{"assist"}},
		"codex":  {Protocol: "responses", BaseURL: "https://example.test/v1/", Models: []string{" main ", "other", "main"}},
	}}
	s := request[service.SupplierInfo](c, "POST", "suppliers", create, 201)
	if !s.MissingKey || !slices.Equal(s.Clients["codex"].Models, []string{"main", "other"}) || s.Clients["codex"].BaseURL != "https://example.test/v1" {
		t.Fatal(s)
	}
	t.Setenv("WORKSPACE_TOKEN", "fixture")
	if list := request[[]service.SupplierInfo](c, "GET", "suppliers", nil, 200); len(list) != 1 || list[0].MissingKey {
		t.Fatal(list)
	}
	path := "suppliers/" + s.ID
	defaultPath := "providers/claude/supplier"
	binding := bp.Values{"supplierId": s.ID}
	request[any](c, "PUT", "providers/gemini/supplier", binding, 422)
	request[any](c, "PUT", defaultPath, binding, 200)
	request[any](c, "DELETE", path, nil, 422)
	delete(create.Clients, "claude")
	request[any](c, "PUT", path, create, 422)
	request[any](c, "PUT", defaultPath, bp.Values{"supplierId": ""}, 200)
	request[any](c, "PUT", path, create, 200)
	request[any](c, "PUT", "providers/codex/launches", agent.LaunchSet{Items: []agent.Launch{{ID: "work", Name: "团队"}}}, 200)
	v := bp.Values{"provider": "codex", "model": "", "instructions": "", "mcpIds": []string{}, "skillIds": []string{}, "supplierId": s.ID, "launchId": "work"}
	params := bp.Values{"name": "开发", "value": v}
	p := request[service.Profile](c, "POST", "profiles", params, 201)
	request[any](c, "DELETE", path, nil, 422)
	request[any](c, "PUT", "providers/codex/launches", agent.LaunchSet{Items: []agent.Launch{}}, 422)
	v["supplierId"], v["launchId"] = "native", "native"
	request[any](c, "PUT", "profiles/"+p.ID, params, 200)
	request[any](c, "DELETE", path, nil, 200)
	v["supplierId"] = s.ID
	request[any](c, "POST", "profiles", params, 422)
	create.Clients["codex"] = agent.Endpoint{Protocol: "openai", BaseURL: "https://example.test/v1"}
	request[any](c, "POST", "suppliers", create, 422)
}

func TestExtensionEditingHidesStoredValues(t *testing.T) {
	c := newAPIClient(t)
	body := bp.Values{"kind": "mcp", "name": "docs", "server": bp.Values{"transport": "stdio", "command": "node", "env": bp.Values{"SECRET": "private", "PUBLIC": "${TOKEN}"}}}
	item := request[agent.Summary](c, "POST", "extensions", body, 201)
	path := "extensions/" + item.ID
	request[any](c, "PUT", "extensions/activation", service.ExtensionSelection{IDs: []string{item.ID}, Client: "codex", Enabled: true}, 200)
	list := request[[]bp.Values](c, "GET", "extensions", nil, 200)
	if len(list) != 1 || list[0]["server"] != nil || list[0]["transport"] != "stdio" {
		t.Fatal(list)
	}
	detail := request[agent.Extension](c, "GET", path, nil, 200)
	if detail.Server.Env["SECRET"] != "••••••" || detail.Server.Env["PUBLIC"] != "${TOKEN}" || !slices.Equal(detail.Clients, []string{"codex"}) {
		t.Fatal(detail)
	}
	detail.Name = "new-docs"
	if got := request[agent.Summary](c, "PUT", path, detail, 200); got.ID != item.ID || got.Name != detail.Name {
		t.Fatal(got)
	}
	request[any](c, "DELETE", path, nil, 200)
	request[any](c, "GET", path, nil, 404)
}

func TestVerificationBackupAndVersionConflict(t *testing.T) {
	c := newAPIClient(t)
	path := c.project("任务服务")
	request[board.Project](c, "PATCH", path[:len(path)-1], bp.Values{"commands": []board.ProjectCommand{
		{ID: "check", Name: "检查", Program: "go", Args: []string{"test", "./..."}},
	}}, 200)
	h := request[board.Blueprint](c, "POST", path+"verification-blueprint", bp.Values{"name": "开发后验收", "commandId": "check", "repairs": 2}, 201)
	route := "blueprints/" + h.ID
	graph := request[board.Revision](c, "GET", route, nil, 200).Graph
	change := bp.Values{"graph": graph}
	request[any](c, "POST", route+"/versions", change, 400)
	change["baseVersion"] = 1
	request[board.Blueprint](c, "POST", route+"/versions", change, 201)
	request[any](c, "POST", route+"/versions", change, 409)
	versions := request[[]board.VersionInfo](c, "GET", route+"/versions", nil, 200)
	if len(versions) != 2 || versions[0].Version != 2 {
		t.Fatal(versions)
	}
	backup := request[board.ProjectBackup](c, "GET", path+"backup", nil, 200)
	restored := request[board.Project](c, "POST", "projects/restore", bp.Values{"backup": backup}, 201)
	graphs := request[[]board.Blueprint](c, "GET", "projects/"+restored.ID+"/blueprints", nil, 200)
	if len(graphs) != len(backup.Blueprints) || slices.ContainsFunc(graphs, func(h board.Blueprint) bool { return h.Enabled }) {
		t.Fatal(graphs)
	}
	request[any](c, "POST", "storage/cleanup", bp.Values{"days": 0}, 422)
	stats := request[board.StorageStats](c, "GET", "storage?days=2", nil, 200)
	if stats.Days != 2 || stats.Records.Versions == 0 || stats.Eligible.Versions != 0 {
		t.Fatal(stats)
	}
	monitor := request[board.Monitor](c, "GET", "monitor?state=running", nil, 200)
	if monitor.Total != 0 {
		t.Fatal(monitor)
	}
}
