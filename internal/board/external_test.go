package board

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestInventoryReadsProjectAndDoesNotDevelopItsOwnCards(t *testing.T) {
	b, runner := openBoard(t, 2)
	p := sampleProject(t, b)
	inventory := must(b.Catalog(p.ID)).Operations[0]
	if inventory.ListenerCount != 1 {
		t.Fatal(inventory)
	}
	id := must(b.Trigger(inventory.ID, 0, nil)).RunIDs[0]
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
	call.reply <- `{"implemented":[{"title":"查询","content":"按日期查询","priority":"normal","files":[]},{"title":"筛选","content":"按金额筛选","priority":"low","files":[]}],"planned":[{"title":"下载","content":"CSV","priority":"high","files":[]}]}`
	waitRun(t, b, id, "completed")
	events := must(b.RunDetail(id))["childEventIds"].([]string)
	if len(events) != 3 {
		t.Fatal(events)
	}
	for _, eventID := range events {
		group := must(b.Event(eventID))
		event := group["event"].(object)
		runs := group["runs"].([]Run)
		if event["source"] != "blueprint" || event["parentRunId"] != id || event["kind"] != "task.added" || len(runs) != 1 {
			t.Fatal(group)
		}
		waitRun(t, b, runs[0].ID, "completed")
	}
	cards := must(cards(b.db, p.ID, false))
	if len(runner) != 0 || len(cards) != 3 || cards[0].Status != "todo" || cards[0].Title != "下载" || cards[1].Status != "done" || cards[2].Status != "done" {
		t.Fatal(cards)
	}
}

func TestAgentCallSnapshotsProfilesAndOnlyResumesExplicitParent(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	if err := b.Import([]agent.Extension{
		{Summary: agent.Summary{ID: "mcp:first", Kind: "mcp", Name: "检查"}},
		{Summary: agent.Summary{ID: "skill:first", Kind: "skill", Name: "规范"}},
	}); err != nil {
		t.Fatal(err)
	}
	pr := must(profile(b.db, p.DefaultProfileID))
	pr.Value["model"] = "基础"
	pr.Value["mcpIds"] = []any{"mcp:first"}
	pr.Value["skillIds"] = []any{"skill:first"}
	must(b.SaveProfile(pr.ID, pr))
	op, _ := operationGraph(t, b, p.ID, "会话", `{"format":1,"nodes":[
 {"id":"e","kind":"event.operation","config":{"operationId":"OPERATION"}},
 {"id":"a","kind":"agent.call","inputs":{"prompt":{"default":"第一轮"},"model":{"default":"指定"}}},
 {"id":"b","kind":"agent.call","inputs":{"prompt":{"default":"第二轮"},"skillIds":{"default":[]}}},
 {"id":"c","kind":"agent.call","inputs":{"prompt":{"default":"第三轮"},"mcpIds":{"default":[]}}},
 {"id":"d","kind":"agent.call","inputs":{"agent":{"default":{"provider":"codex","instructions":"","model":"","mcpIds":[],"skillIds":[]}}}}],
 "edges":[{"kind":"exec","from":["e","next"],"to":["a","in"]},
 {"kind":"exec","from":["a","next"],"to":["b","in"]},
 {"kind":"exec","from":["b","next"],"to":["c","in"]},
 {"kind":"exec","from":["c","next"],"to":["d","in"]},
 {"kind":"data","from":["b","sessionId"],"to":["c","sessionId"]},
 {"kind":"data","from":["c","sessionId"],"to":["d","sessionId"]}]}`)
	id := must(b.Trigger(op.ID, 0, nil)).RunIDs[0]
	first := runner.next(t)
	if first.Model != "指定" || len(first.Extensions) != 2 || len(first.History) > 0 {
		t.Fatal(first.Request)
	}
	pr.Value["model"] = "更新后"
	must(b.SaveProfile(pr.ID, pr))
	first.reply <- "第一轮回复"
	second := runner.next(t)
	if second.Model != "更新后" || len(second.Extensions) != 1 || second.Extensions[0].Kind != "mcp" || len(second.History) > 0 {
		t.Fatal(second.Request)
	}
	second.reply <- "第二轮回复"
	third := runner.next(t)
	if len(third.Extensions) != 1 || third.Extensions[0].Kind != "skill" || !slices.Equal(third.History, []agent.Turn{{Prompt: "第二轮", Reply: "第二轮回复"}}) {
		t.Fatal(third.Request)
	}
	third.reply <- "第三轮回复"
	waitRun(t, b, id, "failed")
	steps := must(b.RunDetail(id))["steps"].([]Step)
	if len(steps) != 5 || steps[4].Error == nil || !strings.Contains(steps[4].Error.Message, "不支持会话续接") || len(runner) != 0 {
		t.Fatal(steps)
	}
	data := bp.Decode[object](must(b.StepDetail(id, steps[1].ID))["call"])
	req := data["requested"].(object)
	if req["effectiveModel"] != "指定" || req["agent"].(object)["model"] != "基础" || req["prompt"] != "第一轮" || req["source"] != "project" {
		t.Fatal(data)
	}
}

func TestStandaloneMCPWorksWhileAgentQueueIsFull(t *testing.T) {
	b, runner := openBoard(t, 1)
	p := sampleProject(t, b)
	task := must(b.ChangeTask(p.ID, 0, object{"title": "占用唯一名额"}, false))
	first := runner.next(t)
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
	if err := b.Import([]agent.Extension{ext}); err != nil {
		t.Fatal(err)
	}
	tools := must(b.Tools(t.Context(), p.ID, ext.ID))
	if len(tools) != 1 {
		t.Fatal(tools)
	}
	op := must(b.SaveOperation(p.ID, "", bp.Operation{Name: "计数", Target: "project"}, false))
	tool := tools[0]
	node := bp.Node{ID: "tool", Kind: "mcp.call", Config: object{"serverId": ext.ID, "tool": tool.Name, "inputSchema": tool.Input, "outputSchema": tool.Output},
		Inputs: map[string]object{"filter": {"default": `{"tag":"已完成"}`}}}
	graph := bp.Graph{Format: 1, Nodes: []bp.Node{{ID: "e", Kind: "event.operation", Config: object{"operationId": op.ID}}, node}, Edges: []bp.Edge{{Kind: "exec", From: bp.Endpoint{"e", "next"}, To: bp.Endpoint{"tool", "in"}}}}
	h := must(b.CreateBlueprint(p.ID, "计数", true, graph))
	invoke := func(status string) object {
		id := must(b.Trigger(op.ID, 0, nil)).RunIDs[0]
		waitRun(t, b, id, status)
		st := must(b.RunDetail(id))["steps"].([]Step)[1]
		return bp.Decode[object](must(b.StepDetail(id, st.ID)))
	}
	if d := invoke("failed"); !strings.Contains(encode(d["step"]), "enabled") || calls.Load() != 0 {
		t.Fatal(d)
	}
	node.Inputs["enabled"] = object{"default": false}
	must(b.UpdateBlueprint(h.ID, nil, nil, &graph))
	out := invoke("completed")["outputs"].(object)
	var parsed result
	if err := json.Unmarshal([]byte(bp.Text(out["value"])), &parsed); err != nil || parsed.Count != 2 || bp.Text(out["raw"]) == "" {
		t.Fatal(out, err)
	}
	ty := must(b.SaveType(p.ID, "", bp.TypeDef{Name: "数量", Kind: "struct", Fields: []bp.Field{{ID: "count", Name: "数量", Type: "int"}}}))
	node.Config["outputType"] = "struct:" + ty.ID
	must(b.UpdateBlueprint(h.ID, nil, nil, &graph))
	out = invoke("completed")["outputs"].(object)
	if out["value"].(object)["count"] != float64(2) || calls.Load() != 2 || len(runner) != 0 || b.ActiveAgents() != 1 {
		t.Fatal(out, calls.Load())
	}
	first.reply <- `{"complete":true,"report":"完成"}`
	waitRun(t, b, task.Events[0].RunIDs[0], "completed")
}
