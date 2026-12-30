package board

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAgentCorrectionKeepsCallAndValidatesBusinessOutputs(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	pr := must(service.LoadProfile(b.db, p.DefaultProfileID))
	pr.Value["provider"], pr.Value["model"] = "codex", "原模型"
	must(b.Agents.SaveProfile(pr.ID, pr))
	m := must(b.ChangeTask(p.ID, 0, object{"title": "导出订单"}, false))
	id := m.Events[0].RunIDs[0]
	first := runner.next(t)
	if first.Agent != "codex" || !bytes.Contains(first.OutputSchema, []byte(`"complete"`)) ||
		!strings.Contains(first.ResponseInstructions, "是否完成") || strings.Contains(first.Prompt, "是否完成") {
		t.Fatal(first.Request)
	}
	pr.Value["model"] = "新模型"
	must(b.Agents.SaveProfile(pr.ID, pr))
	first.outputs(`{"complete":"是","report":"已实现"}`)
	next := runner.next(t)
	if next.SessionID != first.nativeID || next.SessionDir != first.SessionDir || next.Model != "原模型" ||
		next.ResponseInstructions != first.ResponseInstructions || !bytes.Equal(next.OutputSchema, first.OutputSchema) ||
		!strings.Contains(next.Prompt, "是否完成") || !strings.Contains(next.Prompt, "不要重复") {
		t.Fatal("纠偏应说明错误原因并沿用原会话配置", next.Request)
	}
	const good = `{"complete":true,"report":"已实现"}`
	next.respond(`{"status":"completed","reason":"","summary":"沿用项目现有的导出范围","outputs":` + good + `}`)
	waitRun(t, b, id, "completed")
	step := must(b.RunDetail(id))["steps"].([]Step)[2]
	detail := bp.Decode[object](must(b.StepDetail(id, step.ID)))
	call := detail["call"].(object)
	requested, reported := call["requested"].(object), call["reported"].(object)
	if step.NodeID != "work" || step.Phase != "succeeded" || step.RequestID != "" || must(b.Task(m.Task.ID)).Status != "done" ||
		requested["prompt"] != first.Prompt || requested["responseInstructions"] != first.ResponseInstructions ||
		reported["status"] != "completed" || reported["corrections"] != float64(1) || reported["summary"] != "沿用项目现有的导出范围" ||
		detail["outputs"].(object)["raw"] != good {
		t.Fatal(detail)
	}
}

func TestAgentFailureReturnsToTodoWithoutInteraction(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	for _, c := range []struct{ status, code, reason string }{
		{"blocked", "agent_blocked", "缺少必要的测试数据"},
		{"failed", "agent_failed", "无法完成验证"},
		{"failed", "output_format", "未提供可续接的会话"},
	} {
		m := must(b.ChangeTask(p.ID, 0, object{"title": "导出订单"}, false))
		id := m.Events[0].RunIDs[0]
		call := runner.next(t)
		if c.code == "output_format" {
			// 即使旧格式的业务字段声称完成，也不能在没有会话时重开一轮。
			call.reply <- agent.Result{Text: `{"complete":true,"report":"已实现"}`}
		} else {
			call.respond(encode(object{"status": c.status, "reason": c.reason, "summary": "", "outputs": nil}))
		}
		waitRun(t, b, id, "completed")
		step := must(b.RunDetail(id))["steps"].([]Step)[2]
		detail := bp.Decode[object](must(b.StepDetail(id, step.ID)))
		reported := detail["call"].(object)["reported"].(object)
		if step.Error == nil || step.Error.Code != c.code || !strings.Contains(step.Error.Message, c.reason) || step.ExitPort != "fail" ||
			reported["status"] != c.status || reported["corrections"] != float64(0) || must(b.Task(m.Task.ID)).Status != "todo" ||
			len(runner) != 0 || step.RequestID != "" || len(must(b.Requests(p.ID, m.Task.ID, id, false))) != 0 {
			t.Fatal(detail)
		}
	}
}

func TestInventoryReadsProjectAndDoesNotDevelopItsOwnCards(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	inventory := must(b.Catalog(p.ID)).Operations[0]
	if inventory.ListenerCount != 1 {
		t.Fatal(inventory)
	}
	id := must(b.Trigger(inventory.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, b, id, "failed")
	steps := must(b.RunDetail(id))["steps"].([]Step)
	if d := steps[len(steps)-1].Error; d == nil || d.NodeID != "doc" || len(runner) != 0 {
		t.Fatal(steps)
	}
	if err := os.Mkdir(filepath.Join(p.Path, "docs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Path, "docs", "prd.md"), []byte("项目中的验收清单"), 0644); err != nil {
		t.Fatal(err)
	}
	id = must(b.Retry(id, "resume")).ID
	call := runner.next(t)
	if !strings.Contains(call.Prompt, "项目中的验收清单") || call.Dir != p.Path {
		t.Fatal(call.Request)
	}
	call.outputs(`{"implemented":[{"title":"查询","content":"按日期查询","priority":"normal","files":[]},{"title":"筛选","content":"按金额筛选","priority":"low","files":[]}],"planned":[{"title":"下载","content":"CSV","priority":"high","files":[]}]}`)
	waitRun(t, b, id, "completed")
	events := must(b.RunDetail(id))["childEventIds"].([]string)
	if len(events) != 3 {
		t.Fatal(events)
	}
	for _, eventID := range events {
		group := must(b.Event(eventID))
		event := group["event"].(object)
		runs := group["runs"].([]Run)
		if event["source"] != "blueprint" || event["parentRunId"] != id || event["kind"] != "task.added" || len(runs) != 0 {
			t.Fatal(group)
		}
	}
	cards := must(cards(b.db, p.ID, false))
	if len(runner) != 0 || len(cards) != 3 || cards[0].Status != "todo" || cards[0].Title != "下载" || cards[1].Status != "done" || cards[2].Status != "done" {
		t.Fatal(cards)
	}
}

func TestAgentCallSnapshotsProfilesAndContinuesOnlyExplicitSession(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	if err := b.Agents.Import([]agent.Extension{
		{Summary: agent.Summary{ID: "mcp:first", Kind: "mcp", Name: "检查"}},
		{Summary: agent.Summary{ID: "skill:first", Kind: "skill", Name: "规范"}},
	}); err != nil {
		t.Fatal(err)
	}
	pr := must(service.LoadProfile(b.db, p.DefaultProfileID))
	must(b.Agents.SaveLaunches("claude", agent.LaunchSet{ActiveID: "base", Items: []agent.Launch{{
		ID: "base", Name: "通用", Model: "启动方案",
		ModelOptions: agent.ModelOptions{HaikuModel: "启动快", SonnetModel: "启动中"},
	}}}))
	supplier := must(b.Agents.SaveSupplier("", agent.Supplier{
		Name: "团队", BaseURL: "https://team.example", Protocols: []string{"openai"},
		Models: []agent.Model{{ID: "基础", ContextWindow: 32000}, {ID: "指定", ContextWindow: 100000}},
		Overrides: map[string]agent.Endpoint{"claude": {
			Protocol: "openai", ModelOptions: agent.ModelOptions{HaikuModel: "接入快", SonnetModel: "接入中", SubagentModel: "接入助手"},
		}},
	}))
	pr.Value["supplierId"] = supplier.ID
	pr.Value["model"] = "基础"
	pr.Value["modelOptions"] = object{"haikuModel": "自选"}
	pr.Value["mcpIds"] = []any{"mcp:first"}
	pr.Value["skillIds"] = []any{"skill:first"}
	must(b.Agents.SaveProfile(pr.ID, pr))
	op, _ := operationGraph(t, b, p.ID, "会话", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"a","kind":"agent.call","inputs":{"prompt":{"default":"第一轮"},"model":{"default":"指定"}}},
 {"id":"b","kind":"agent.call","inputs":{"prompt":{"default":"第二轮"},"skillIds":{"default":[]}}},
 {"id":"c","kind":"agent.call","inputs":{"prompt":{"default":"第三轮"},"mcpIds":{"default":[]}}},
 {"id":"d","kind":"session.continue","inputs":{"prompt":{"default":"接着第一轮"}}},
 {"id":"copy","kind":"session.agent"},
 {"id":"fresh","kind":"agent.call","inputs":{"prompt":{"default":"独立审查"}}},
 {"id":"missing","kind":"session.continue"}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]},
 {"kind":"exec","from":["a","next"],"to":["b","in"]},
 {"kind":"exec","from":["b","next"],"to":["c","in"]},
 {"kind":"exec","from":["c","next"],"to":["d","in"]},
 {"kind":"data","from":["a","session"],"to":["d","session"]},
 {"kind":"exec","from":["d","next"],"to":["fresh","in"]},
 {"kind":"data","from":["d","session"],"to":["copy","session"]},
 {"kind":"data","from":["copy","value"],"to":["fresh","agent"]},
 {"kind":"exec","from":["fresh","next"],"to":["missing","in"]}]}`)
	id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	first := runner.next(t)
	options := agent.ModelOptions{HaikuModel: "自选", SonnetModel: "启动中", SubagentModel: "接入助手"}
	if first.Model != "指定" || first.Supplier.ModelOptions != options || first.Supplier.ModelInfo.ContextWindow != 100000 || len(first.Extensions) != 2 {
		t.Fatal(first.Request)
	}
	read, unsubscribe := b.Subscribe()
	defer unsubscribe()
	_, changed := read()
	first.Log("读取项目")
	progress, _ := read()
	if b.Changed() == changed || progress.Global || len(progress.Projects) != 0 || len(progress.Steps) != 1 || progress.ActiveAgents != 1 {
		t.Fatal("调用日志应只通知对应步骤并保留全局并发数", progress)
	}
	must(b.Agents.SaveSupplierModels(supplier.ID, "", []agent.Model{{ID: "指定", ContextWindow: 200000}, {ID: "更新后", ContextWindow: 160000}}))
	pr.Value["model"] = "更新后"
	delete(pr.Value, "modelOptions")
	must(b.Agents.SaveProfile(pr.ID, pr))
	first.summary("第一轮回复")
	second := runner.next(t)
	if second.Prompt != "第二轮" || second.Model != "更新后" || second.Supplier.ModelInfo.ContextWindow != 160000 ||
		second.Supplier.ModelOptions.HaikuModel != "启动快" ||
		len(second.Extensions) != 1 || second.Extensions[0].Kind != "mcp" {
		t.Fatal(second.Request)
	}
	second.summary("第二轮回复")
	third := runner.next(t)
	if third.Prompt != "第三轮" || len(third.Extensions) != 1 || third.Extensions[0].Kind != "skill" {
		t.Fatal(third.Request)
	}
	third.summary("第三轮回复")
	resumed := runner.next(t)
	if first.SessionID != "" || second.SessionID != "" || third.SessionID != "" || resumed.SessionID == "" ||
		resumed.Supplier.ModelOptions != options ||
		resumed.Supplier.ModelInfo.ContextWindow != 100000 || resumed.Supplier.ClientProtocol != "anthropic" ||
		resumed.SessionDir != first.SessionDir || resumed.Model != first.Model || len(resumed.Extensions) != 2 || resumed.Prompt != "接着第一轮" {
		t.Fatal("只应接续第一轮并使用当时的配置", resumed.Request)
	}
	resumed.summary("已继续")
	fresh := runner.next(t)
	if fresh.SessionID != "" || fresh.SessionDir == first.SessionDir || fresh.Model != first.Model || len(fresh.Extensions) != 2 ||
		fresh.Supplier.ModelOptions != options || fresh.Supplier.ModelInfo.ContextWindow != 200000 {
		t.Fatal("从会话提取代理后应开启独立对话", fresh.Request)
	}
	fresh.summary("已审查")
	waitRun(t, b, id, "failed")
	steps := must(b.RunDetail(id))["steps"].([]Step)
	if len(steps) != 7 || steps[6].Error == nil || !strings.Contains(steps[6].Error.Message, "未提供会话") || len(runner) != 0 {
		t.Fatal(steps)
	}
	detail := must(b.StepDetail(id, steps[1].ID))
	if logs := detail["logs"].([]object); len(logs) != 1 || logs[0]["message"] != "读取项目" || progress.Steps[0] != steps[1].ID {
		t.Fatal(logs)
	}
	data := bp.Decode[object](detail["call"])
	req := data["requested"].(object)
	upstream := req["supplier"].(object)
	if upstream["clientProtocol"] != "anthropic" || upstream["protocol"] != "openai" || upstream["baseUrl"] != "https://team.example/v1" {
		t.Fatal("转接快照应保留实际供应商地址和转换方向", upstream)
	}
	effective := options
	effective.OpusModel = "指定" // 转接时未指定的系列自动使用主模型，只应出现在生效设置中。
	if req["effectiveModel"] != "指定" || bp.Decode[agent.ModelOptions](req["effectiveModelOptions"]) != effective ||
		req["agent"].(object)["model"] != "基础" || req["prompt"] != "第一轮" || req["source"] != "project" {
		t.Fatal(data)
	}
}

func TestSwitchLaunchDuringParallelCalls(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "检查", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"a","kind":"agent.call","inputs":{"prompt":{"default":"检查项目"}}}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]}]}`)
	set := agent.LaunchSet{Items: []agent.Launch{
		{ID: "dev", Name: "开发", Model: "model-1", ModelOptions: agent.ModelOptions{SubagentModel: "dev-helper"}},
		{ID: "review", Name: "审查", Model: "model-2", ModelOptions: agent.ModelOptions{FallbackModel: "backup"}},
	}}
	var pending []invocation
	var runs []string
	for _, item := range set.Items {
		set.ActiveID = item.ID
		must(b.Agents.SaveLaunches("claude", set))
		runs = append(runs, must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0])
		call := runner.next(t)
		if call.Launch != item || call.Model != item.Model || call.Supplier.ModelOptions != item.ModelOptions {
			t.Fatal(call.Request)
		}
		pending = append(pending, call)
	}
	// 两个进程仍在执行时恢复默认方案，按相反顺序返回，核对每次实际使用的快照。
	set.ActiveID = ""
	must(b.Agents.SaveLaunches("claude", set))
	for i := len(pending) - 1; i >= 0; i-- {
		pending[i].summary("完成")
		id := runs[i]
		waitRun(t, b, id, "completed")
		step := must(b.RunDetail(id))["steps"].([]Step)[1]
		record := bp.Decode[object](must(b.StepDetail(id, step.ID))["call"])
		req := record["requested"].(object)
		if bp.Decode[agent.Launch](req["launch"]) != set.Items[i] || req["effectiveModel"] != set.Items[i].Model ||
			bp.Decode[agent.ModelOptions](req["effectiveModelOptions"]) != set.Items[i].ModelOptions {
			t.Fatal(req)
		}
	}
}

func TestReplaceRetiredProfileAfterUpgrade(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	op, _ := operationGraph(t, b, p.ID, "汇报", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
 {"id":"a","kind":"agent.call","inputs":{"prompt":{"default":"汇报进度"}}}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]}]}`)
	// 还原旧版本的配置和项目引用，升级时不能为用户擅自改选客户端。
	downgradeTestBoard(t, b, `UPDATE agent_profiles SET value_json=json_set(value_json,'$.provider','api','$.instructions','简明扼要');
	DROP TABLE agent_defaults;
	DROP TABLE suppliers;
	DROP TABLE agent_launches;
	PRAGMA user_version=2;`)
	upgraded := must(Open(t.Context(), b.dataDir, runner))
	defer upgraded.Close()
	id := must(upgraded.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	waitRun(t, upgraded, id, "failed")
	step := must(upgraded.RunDetail(id))["steps"].([]Step)[1]
	if step.Error == nil || !strings.Contains(step.Error.Message, "外部代理") || len(runner) > 0 {
		t.Fatal(step)
	}
	pr := must(service.LoadProfile(upgraded.db, p.DefaultProfileID))
	if pr.Value["provider"] != "api" || pr.Value["instructions"] != "简明扼要" {
		t.Fatal(pr)
	}
	pr.Value["provider"] = "codex"
	must(upgraded.Agents.SaveProfile(pr.ID, pr))
	id = must(upgraded.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	call := runner.next(t)
	if call.Agent != "codex" || !strings.Contains(call.Prompt, "简明扼要") {
		t.Fatal(call.Request)
	}
	call.summary("完成")
	waitRun(t, upgraded, id, "completed")
}

func TestStandaloneMCPWorksWhileAgentQueueIsFull(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	task := must(b.ChangeTask(p.ID, 0, object{"title": "占用唯一名额"}, false))
	first := runner.next(t)
	queued := must(b.ChangeTask(p.ID, 0, object{"title": "等待代理"}, false))
	var calls atomic.Int32
	type args struct {
		Enabled bool `json:"enabled"`
		Filter  struct {
			Tag string `json:"tag"`
		} `json:"filter"`
	}
	type result struct {
		Count int `json:"count"`
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "board", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "count_items"}, func(_ context.Context, _ *mcp.CallToolRequest, v args) (*mcp.CallToolResult, result, error) {
		calls.Add(1)
		if v.Enabled || v.Filter.Tag != "已完成" {
			t.Error(v)
		}
		return nil, result{2}, nil
	})
	server := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{JSONResponse: true}))
	defer server.Close()
	ext := agent.Extension{Summary: agent.Summary{ID: "mcp:test", Kind: "mcp", Name: "测试"}, Server: agent.Server{Transport: "http", URL: server.URL}}
	if err := b.Agents.Import([]agent.Extension{ext}); err != nil {
		t.Fatal(err)
	}
	tools := must(b.Agents.Tools(t.Context(), p.ID, ext.ID))
	if len(tools) != 1 {
		t.Fatal(tools)
	}
	op := must(b.SaveOperation(p.ID, "", bp.Operation{Name: "计数", Target: "project"}, false))
	tool := tools[0]
	node := bp.Node{ID: "tool", Kind: "mcp.call", Config: object{"serverId": ext.ID, "tool": tool.Name, "inputSchema": tool.Input, "outputSchema": tool.Output},
		Inputs: map[string]object{"filter": {"default": `{"tag":"已完成"}`}}}
	graph := bp.Graph{Format: 1, Nodes: []bp.Node{{ID: "e", Kind: "event.operation.project", Config: object{"operationId": op.ID}}, node}, Edges: []bp.Edge{{Kind: "exec", From: bp.Endpoint{"e", "next"}, To: bp.Endpoint{"tool", "in"}}}}
	h := must(b.CreateBlueprint(p.ID, "计数", true, graph))
	invoke := func(status string) object {
		id := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
		waitRun(t, b, id, status)
		st := must(b.RunDetail(id))["steps"].([]Step)[1]
		return bp.Decode[object](must(b.StepDetail(id, st.ID)))
	}
	if d := invoke("failed"); !strings.Contains(encode(d["step"]), "enabled") || calls.Load() != 0 {
		t.Fatal(d)
	}
	node.Inputs["enabled"] = object{"default": false}
	h = must(b.SaveBlueprint(h.ID, h.SavedVersion, graph))
	out := invoke("completed")["outputs"].(object)
	var parsed result
	if err := json.Unmarshal([]byte(bp.Text(out["value"])), &parsed); err != nil || parsed.Count != 2 || bp.Text(out["raw"]) == "" {
		t.Fatal(out, err)
	}
	ty := must(b.SaveType(p.ID, "", bp.TypeDef{Name: "数量", Kind: "struct", Fields: []bp.Field{{ID: "count", Name: "数量", Type: "int"}}}))
	node.Config["outputType"] = "struct:" + ty.ID
	must(b.SaveBlueprint(h.ID, h.SavedVersion, graph))
	out = invoke("completed")["outputs"].(object)
	if out["value"].(object)["count"] != float64(2) || calls.Load() != 2 || len(runner) != 0 || b.ActiveAgents() != 1 {
		t.Fatal(out, calls.Load())
	}
	must(b.Stop(queued.Events[0].RunIDs[0]))
	first.outputs(`{"complete":true,"report":"完成"}`)
	waitRun(t, b, task.Events[0].RunIDs[0], "completed")
}

func TestParallelProfilesKeepSupplierAndExtensionChoices(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	supplier := func(name, key string) service.SupplierInfo {
		return must(b.Agents.SaveSupplier("", agent.Supplier{Name: name, KeyEnv: key, Clients: map[string]agent.Endpoint{
			"claude": {Protocol: "anthropic", BaseURL: "https://" + name + ".example", Models: []string{name + "-model"}},
		}}))
	}
	t.Setenv("TEAM_ONE", "test-credential")
	first, second := supplier("first", "TEAM_ONE"), supplier("second", "")
	if err := b.Agents.SetDefaultSupplier("claude", first.ID); err != nil {
		t.Fatal(err)
	}
	must(b.Agents.SaveLaunches("claude", agent.LaunchSet{ActiveID: "work", Items: []agent.Launch{
		{ID: "work", Name: "开发"}, {ID: "review", Name: "审查", Model: "review-model"},
	}}))
	mcp := must(b.Agents.SaveExtension("", agent.Extension{Summary: agent.Summary{Kind: "mcp", Name: "docs", Clients: []string{"claude"}}, Server: agent.Server{Transport: "stdio", Command: "docs"}}))
	skill := must(b.Agents.SaveExtension("", agent.Extension{Summary: agent.Summary{Kind: "skill", Name: "check", Clients: []string{"claude"}}, Content: "审查"}))
	original := must(service.LoadProfile(b.db, p.DefaultProfileID))
	original.Value["skillIds"] = []any{skill.ID, skill.ID}
	must(b.Agents.SaveProfile(original.ID, original))
	custom := must(b.Agents.SaveProfile("", service.Profile{Name: "指定审查", Value: object{
		"provider": "claude", "launchId": "review", "supplierId": second.ID, "instructions": "", "model": "",
		"mcpIds": []any{}, "mcpOnly": true, "skillIds": []any{},
	}}))
	op, _ := operationGraph(t, b, p.ID, "检查", `{"format":1,"nodes":[
		{"id":"e","kind":"event.operation.project","config":{"operationId":"OPERATION"}},
		{"id":"a","kind":"agent.call","inputs":{"prompt":{"default":"检查"}}},
		{"id":"b","kind":"agent.call","inputs":{"prompt":{"default":"复核"},"mcpIds":{"default":[]},"skillIds":{"default":[]}}},
		{"id":"resume","kind":"session.continue","inputs":{"prompt":{"default":"补充结论"}}}],
		"edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]},{"kind":"exec","from":["a","next"],"to":["b","in"]},
		{"kind":"exec","from":["b","next"],"to":["resume","in"]},{"kind":"data","from":["a","session"],"to":["resume","session"]}]}`)
	one := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	a := runner.next(t)
	if a.Supplier.ID != first.ID || a.Launch.ID != "work" || a.Model != "first-model" || len(a.Extensions) != 2 ||
		a.Extensions[0].ID != mcp.ID || a.Extensions[1].ID != skill.ID {
		t.Fatal(a.Request)
	}
	must(b.SaveProject(p.ID, object{"defaultProfileId": custom.ID}))
	two := must(b.Trigger(op.ID, TriggerInput{})).RunIDs[0]
	c := runner.next(t)
	if c.Supplier.ID != second.ID || c.Launch.ID != "review" || c.Model != "review-model" || len(c.Extensions) != 1 || c.Extensions[0].ID != skill.ID {
		t.Fatal(c.Request)
	}
	// 两次调用都未返回时，调整默认值和固定配置。后续步骤可读到新的设置。
	if err := b.Agents.SetDefaultSupplier("claude", second.ID); err != nil {
		t.Fatal(err)
	}
	custom.Value["supplierId"], custom.Value["launchId"] = "native", "native"
	must(b.Agents.SaveProfile(custom.ID, custom))
	for _, r := range []struct {
		id   string
		call invocation
		s    service.SupplierInfo
	}{{two, c, second}, {one, a, first}} {
		r.call.summary("完成")
		next := runner.next(t)
		if next.Supplier.ID != "" || next.Launch.ID != "" || len(next.Extensions) != 0 || next.Model != "" {
			t.Fatal(next.Request)
		}
		next.summary("已复核")
		resumed := runner.next(t)
		if resumed.SessionID == "" || resumed.Supplier.ID != r.s.ID || resumed.Supplier.KeyEnv != r.s.KeyEnv ||
			resumed.Launch != r.call.Launch || resumed.Model != r.call.Model || len(resumed.Extensions) != len(r.call.Extensions) {
			t.Fatal("续接时应沿用首轮选择", resumed.Request)
		}
		resumed.summary("已补充")
		waitRun(t, b, r.id, "completed")
		step := must(b.RunDetail(r.id))["steps"].([]Step)[1]
		record := bp.Decode[object](must(b.StepDetail(r.id, step.ID))["call"])
		req := record["requested"].(object)
		got := req["supplier"].(object)
		if got["id"] != r.s.ID || got["baseUrl"] != r.s.Clients["claude"].BaseURL || req["effectiveModel"] != r.call.Model || strings.Contains(string(encode(req)), "test-credential") {
			t.Fatal(req)
		}
	}
}

func TestExtensionEditAndReimportPreserveBindings(t *testing.T) {
	b, _ := openBoard(t, 1)
	server := agent.Server{Transport: "http", URL: "https://example.test/mcp", Headers: map[string]string{"Access": "private", "Authorization": "Bearer ${TOKEN}"}}
	item := must(b.Agents.SaveExtension("", agent.Extension{Summary: agent.Summary{Kind: "mcp", Name: "docs", Clients: []string{"codex"}}, Server: server}))
	edit := must(b.Agents.Extension(item.ID))
	if edit.Server.Headers["Access"] != service.KeepValue || edit.Server.Headers["Authorization"] != "Bearer ${TOKEN}" {
		t.Fatal(edit)
	}
	edit.Description = "改说明"
	must(b.Agents.SaveExtension(item.ID, edit))
	stored := must(service.LoadExtension(b.db, item.ID))
	if stored.Server.Headers["Access"] != "private" {
		t.Fatal("原值未保留")
	}
	parsed := must(agent.ParseFile(agent.ImportFile{Name: ".mcp.json", Content: `{"mcpServers":{"docs":{"url":"https://new.example/mcp"}}}`}))
	if err := b.Agents.Import(parsed); err != nil {
		t.Fatal(err)
	}
	item2 := must(b.Agents.Extension(item.ID))
	if len(item2.Clients) != 1 || item2.Clients[0] != "codex" || item2.Server.URL != "https://new.example/mcp" || item2.Source != ".mcp.json" {
		t.Fatal(item2)
	}
	item2.Name = "new-docs"
	must(b.Agents.SaveExtension(item.ID, item2))
	parsed = must(agent.ParseFile(agent.ImportFile{Name: "config.toml", Content: `[mcp_servers.new-docs]
url = "https://updated.example/mcp"`}))
	if err := b.Agents.Import(parsed); err != nil {
		t.Fatal(err)
	}
	if rows := must(b.Agents.Extensions()); len(rows) != 1 || rows[0].ID != item.ID || rows[0].Name != "new-docs" || len(rows[0].Clients) != 1 || must(b.Agents.Extension(item.ID)).Server.URL != "https://updated.example/mcp" {
		t.Fatal("用新名称导入应更新原来的条目", rows)
	}
	skill := must(b.Agents.SaveExtension("", agent.Extension{Summary: agent.Summary{Kind: "skill", Name: "sample"}, Content: "试用"}))
	legacy := must(b.Agents.SaveExtension("", agent.Extension{Summary: agent.Summary{Kind: "mcp", Name: "old"}, Server: agent.Server{Transport: "sse", URL: "https://example.test/sse"}}))
	if _, err := b.Agents.SaveProfile("", service.Profile{Name: "不兼容", Value: object{
		"provider": "codex", "instructions": "", "model": "", "mcpIds": []any{legacy.ID}, "skillIds": []any{},
	}}); err == nil || !strings.Contains(err.Error(), "SSE") {
		t.Fatal("切换到 Codex 前应指出不兼容的服务", err)
	}
	selection := service.ExtensionSelection{IDs: []string{skill.ID, legacy.ID}, Client: "codex", Enabled: true}
	if err := b.Agents.SetExtensions(selection); err == nil || len(must(b.Agents.Extension(skill.ID)).Clients) != 0 {
		t.Fatal("不兼容的批量设置应保持原有状态", err)
	}
	selection.Client = "claude"
	if err := b.Agents.SetExtensions(selection); err != nil {
		t.Fatal(err)
	}
	selection.IDs = []string{legacy.ID}
	selection.Enabled = false
	if err := b.Agents.SetExtensions(selection); err != nil || len(must(b.Agents.Extension(legacy.ID)).Clients) > 0 || len(must(b.Agents.Extension(skill.ID)).Clients) != 1 {
		t.Fatal("未按选择停用", err)
	}
}

func TestUpgradeLaunchesAndLegacyExtensionJSON(t *testing.T) {
	b, runner := openBoard(t, 1)
	project := sampleProject(t, b)
	launch := agent.Launch{ID: "old", Name: "旧环境", Model: "legacy-model"}
	must(b.Agents.SaveLaunches("claude", agent.LaunchSet{ActiveID: launch.ID, Items: []agent.Launch{launch}}))
	// 版本 3 的 Server、Headers、Content 等字段使用 Go 字段名。
	downgradeTestBoard(t, b, `DROP TABLE agent_defaults;
		DROP TABLE suppliers;
		INSERT INTO extensions VALUES('mcp:old','{"id":"mcp:old","kind":"mcp","name":"old","source":"old.json","Server":{"Name":"old","Transport":"http","URL":"https://example.test","Headers":{"Key":"old-value"}}}');
		INSERT INTO extensions VALUES('skill:old','{"id":"skill:old","kind":"skill","name":"old","source":"SKILL.md","Content":"旧版技能","Dir":"原资源目录"}');
		PRAGMA user_version=3;`)
	upgraded := must(Open(t.Context(), b.dataDir, runner))
	defer upgraded.Close()
	p := must(upgraded.Project(project.ID))
	info := must(upgraded.Agents.Providers())[0]
	ext := must(upgraded.Agents.Extensions())
	if p.DefaultProfileID != project.DefaultProfileID || info.Launches.Current() != launch || info.DefaultSupplierID != "" || len(must(upgraded.Agents.Suppliers())) != 0 ||
		len(ext) != 2 || ext[0].Transport != "http" || len(ext[0].Clients) != 0 {
		t.Fatal(p, info, ext)
	}
	if err := upgraded.Agents.SetExtensions(service.ExtensionSelection{Client: "claude", IDs: []string{"mcp:old", "skill:old"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	mcp := must(service.LoadExtension(upgraded.db, "mcp:old"))
	skill := must(upgraded.Agents.Extension("skill:old"))
	if mcp.Server.Headers["Key"] != "old-value" || mcp.Server.URL != "https://example.test" || skill.Dir != "原资源目录" || skill.Content != "旧版技能" {
		t.Fatal(mcp, skill)
	}
}
