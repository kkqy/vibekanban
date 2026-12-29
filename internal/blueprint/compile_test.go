package blueprint

import (
	"encoding/json"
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
