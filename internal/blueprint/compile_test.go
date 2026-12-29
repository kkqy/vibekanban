package blueprint

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/kkqy/vibekanban/docs/design"
)

func fixture[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	raw, err := design.Examples.ReadFile("examples/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTemplates(t *testing.T) {
	c := fixture[Catalog](t, "catalog")
	for _, name := range []string{"default-development", "inventory", "review-agent", "parallel-review", "delivery", "task-session", "verified-development"} {
		t.Run(name, func(t *testing.T) {
			g := fixture[Graph](t, name)
			plan, issues := Compile(g, c)
			if len(issues) != 0 || len(plan.Entries) != 1 {
				t.Fatal(issues)
			}
		})
	}
	g := fixture[Graph](t, "review-agent")
	edge := g.Edges[0]
	g.Edges = append(g.Edges, edge)
	if _, issues := Compile(g, c); len(issues) != 1 || issues[0].NodeID != edge.From[0] || issues[0].PortID != edge.From[1] {
		t.Fatal("重复执行出口应定位到同一个源端口", issues)
	}
}

func TestDraftLayoutMatchesCompile(t *testing.T) {
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "start", Kind: "event.operation"},
		{ID: "start", Kind: "ui.show"},
		{Kind: "ui.show"},
		{ID: "next", Kind: "ui.show"},
	}}
	plan, _ := Compile(g, Catalog{})
	got := Layout(g, Catalog{})
	if !reflect.DeepEqual(got, plan.Layout) || len(got) != 2 || len(got["start"].Ports) != 1 {
		t.Fatal("草稿应保留未选择操作的入口引脚，忽略重复和空标识", got)
	}
}

func TestSessionPinsAreExplicitReferences(t *testing.T) {
	c := Catalog{}
	call := Node{ID: "call", Kind: "agent.call"}
	resume := Node{ID: "continue", Kind: "session.continue"}
	graph := Graph{Format: 1, Nodes: []Node{call, resume}, Edges: []Edge{
		{Kind: "data", From: Endpoint{"call", "session"}, To: Endpoint{"continue", "session"}},
	}}
	plan, issues := Compile(graph, c)
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	for id, layout := range plan.Layout {
		for _, p := range layout.Ports {
			if p.ID == "sessionId" || p.Direction == "in" && (id == "call" && p.ID == "session" ||
				id == "continue" && p.Kind == "data" && p.ID != "session" && p.ID != "prompt" && p.ID != "timeout") {
				t.Fatal("两种调用的固定参数不应混用", p)
			}
		}
	}
	graph.Edges[0].To = Endpoint{"call", "agent"}
	if _, issues = Compile(graph, c); len(issues) != 1 || issues[0].Code != "type_mismatch" {
		t.Fatal("不应把会话隐式用作代理", issues)
	}
	if c.Check("session[]", []any{Values{"id": "ref"}}) != nil || c.Check("session", "ref") == nil {
		t.Fatal("应支持会话引用数组，拒绝文本会话标识")
	}
	for _, n := range []Node{
		{ID: "const", Kind: "constant", Config: Values{"type": "session", "value": Values{"id": "ref"}}},
		{ID: "convert", Kind: "convert", Config: Values{"of": "agent", "type": "session"}},
		{ID: "fake", Kind: "agent.call", Config: Values{"outputs": []Field{{ID: "made", Name: "伪造会话", Type: "session"}}}},
		{ID: "default", Kind: "session.continue", Inputs: map[string]Values{"session": {"default": Values{"id": "ref"}}}},
	} {
		if _, issues = Compile(Graph{Format: 1, Nodes: []Node{n}}, c); len(issues) == 0 {
			t.Fatal("允许通过配置创建会话", n.Kind)
		}
	}
}

func TestDocumentReferencesExposeOnlyReadOnlyMetadata(t *testing.T) {
	ref := Values{"id": "d", "projectId": "p", "folderId": "", "title": "说明", "position": float64(0),
		"version": float64(3), "favorite": false, "createdAt": "起始时间", "updatedAt": "更新时间"}
	c := Catalog{Types: []TypeDef{{ID: "entry", Name: "条目", Kind: "struct",
		Fields: []Field{{ID: "doc", Name: "文档", Type: "document"}}}}}
	g := Graph{Format: 1,
		Variables: []Variable{{ID: "item", Type: "struct:entry", Name: "资料", Initial: Values{"doc": ref}}},
		Nodes: []Node{
			{ID: "docs", Kind: "constant", Config: Values{"type": "document[]", "value": []any{ref}}},
			{ID: "versions", Kind: "array.project", Config: Values{"itemType": "document", "path": []string{"version"}}},
			{ID: "log", Kind: "debug.log", Config: Values{"type": "int[]"}},
		},
		Edges: []Edge{
			{"data", Endpoint{"docs", "value"}, Endpoint{"versions", "items"}},
			{"data", Endpoint{"versions", "value"}, Endpoint{"log", "value"}},
		},
	}
	plan, issues := Compile(g, c)
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	in, issue := plan.ResolveInputs("log", Reads{})
	if issue != nil || in.Values["value"].([]any)[0] != float64(3) {
		t.Fatal("数组应能提取文档版本", in, issue)
	}
	for _, n := range []Node{
		{Kind: "variable.set", Config: Values{"variableId": "item", "path": []string{"doc", "title"}}},
		{Kind: "struct.make", Config: Values{"type": "document"}},
		{Kind: "field", Config: Values{"of": "document", "path": []string{"content"}}},
		{Kind: "event.task", Config: Values{"event": "document.created"}},
		{Kind: "event.document", Config: Values{"event": "document.edited", "source": "unknown"}},
	} {
		if _, err := Describe(n, g, c); err == nil {
			t.Fatal("不应接受此节点配置", n)
		}
	}
	ref["content"] = "正文"
	if c.Check("document", ref) == nil {
		t.Fatal("文档引用不能携带正文")
	}
}
