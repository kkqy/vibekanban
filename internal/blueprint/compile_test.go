package blueprint

import (
	"encoding/json"
	"reflect"
	"slices"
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
	for _, name := range []string{"default-development", "clarify-development", "inventory", "review-agent", "parallel-review", "delivery", "task-session", "verified-development"} {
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

func TestOperationTargets(t *testing.T) {
	c := Catalog{Operations: []Operation{{ID: "review", Target: "task", Name: "评审"}}}
	for _, kind := range []string{"event.operation.project", "operation.emit.document"} {
		n := Node{ID: "review", Kind: kind, Config: Values{"operationId": "review"}}
		if _, issues := Compile(Graph{Format: 1, Nodes: []Node{n}}, c); len(issues) == 0 {
			t.Fatal("节点不能跨目标绑定任务操作", kind)
		}
	}
}

func TestDraftLayoutMatchesCompile(t *testing.T) {
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "start", Kind: "event.operation.project"},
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

func TestEventSnapshotPorts(t *testing.T) {
	for _, tc := range []struct{ target, event, pin, name string }{
		{"task", "task.added", "after", "新任务"},
		{"task", "task.deleted", "before", "删除前任务"},
		{"document", "document.created", "after", "新文档"},
	} {
		n := Node{Kind: "event." + tc.event,
			Expand: []Projection{{ID: "title", Port: tc.pin, Path: []string{"title"}}}}
		d, err := Describe(n, Graph{}, Catalog{})
		want := []Port{
			{ID: "next", Direction: "out", Kind: "exec", Name: "继续"},
			{ID: "source", Direction: "out", Kind: "data", Name: "来源", Type: "enum:source"},
			{ID: tc.pin, Direction: "out", Kind: "data", Name: tc.name, Type: tc.target},
			{ID: "title", Direction: "out", Kind: "data", Name: tc.name + ".标题", Type: "text"},
		}
		if err != nil || !reflect.DeepEqual(d.Ports, want) {
			t.Fatal(tc.event, d.Ports, err)
		}
	}

	n := Node{Kind: "event.document.deleted"}
	d, err := Describe(n, Graph{}, Catalog{})
	if err != nil || len(d.Ports) != 4 || d.Ports[2].ID != "before" || d.Ports[3].ID != "after" {
		t.Fatal("文档删除仍需保留变更前后的文档", d.Ports, err)
	}
}

func TestCompileRejectsMissingEventSnapshot(t *testing.T) {
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "start", Kind: "event.task.added"},
		{ID: "edit", Kind: "task.edit"},
	}, Edges: []Edge{{"data", Endpoint{"start", "before"}, Endpoint{"edit", "task"}}}}
	if _, issues := Compile(g, Catalog{}); len(issues) != 1 || issues[0].PortID != "task" {
		t.Fatal("任务添加不能连接变更前的任务", issues)
	}
	g.Nodes[0].Expand = []Projection{{ID: "oldTitle", Port: "before", Path: []string{"title"}}}
	g.Edges[0] = Edge{"data", Endpoint{"start", "oldTitle"}, Endpoint{"edit", "title"}}
	if _, issues := Compile(g, Catalog{}); len(issues) == 0 || issues[0].NodeID != "start" {
		t.Fatal("任务添加不能展开变更前的标题", issues)
	}
}

func TestCompileEventFilters(t *testing.T) {
	for _, n := range []Node{
		{Kind: "event.task.added", Config: Values{"beforeStatus": "todo"}},
		{Kind: "event.task.deleted", Config: Values{"status": "done"}},
		{Kind: "event.document.edited", Config: Values{"source": "unknown"}},
		{Kind: "event.document.created", Config: Values{"event": "document.edited"}},
	} {
		n.ID = "start"
		if _, issues := Compile(Graph{Format: 1, Nodes: []Node{n}}, Catalog{}); len(issues) == 0 {
			t.Fatal("不应接受与事件不符的筛选条件或事件类型", n)
		}
	}
}

func TestMultipleChoiceMinimum(t *testing.T) {
	config := Values{"itemType": "text", "max": 0}
	g := Graph{Format: 1, Nodes: []Node{{ID: "pick", Kind: "ui.choose.multiple", Config: config}}}
	if _, issues := Compile(g, Catalog{}); len(issues) == 0 {
		t.Fatal("多选默认至少一项，不能把上限设为零")
	}
	config["min"] = 0
	if _, issues := Compile(g, Catalog{}); len(issues) != 0 {
		t.Fatal("显式设置零项时应允许提交空数组", issues)
	}
}

func TestActionNodesRejectUnrelatedInputs(t *testing.T) {
	for _, tc := range []struct{ kind, input string }{
		{"ui.diff.text", "diff"},
		{"ui.diff.patch", "before"},
		{"git.diff.working", "staged"},
		{"git.diff.staged", "to"},
		{"git.diff.versions", "staged"},
		{"branch", "first.left"},
	} {
		n := Node{ID: "action", Kind: tc.kind, Inputs: map[string]Values{tc.input: {"optional": true}}}
		if _, issues := Compile(Graph{Format: 1, Nodes: []Node{n}}, Catalog{}); len(issues) != 1 || issues[0].PortID != tc.input {
			t.Fatal("不适用的输入应定位到对应引脚", tc, issues)
		}
	}
	if _, err := Describe(Node{Kind: "branch", Config: Values{"logic": "any"}}, Graph{}, Catalog{}); err == nil {
		t.Fatal("判断不能在节点内设置条件组合方式")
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
			if p.Direction == "in" && (id == "call" && p.ID == "session" ||
				id == "continue" && p.Kind == "data" && !slices.Contains([]string{"session", "prompt", "timeout", "allowQuestions", "interactive", "onLimit"}, p.ID)) {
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
	get := Node{Kind: "variable.getField", Config: Values{"variableId": "item", "path": []string{"doc", "title"}}}
	if d, err := Describe(get, g, c); err != nil || len(d.Ports) != 1 || d.ValueType() != "text" || d.Name != "读取资料.文档.标题" {
		t.Fatal("读取嵌套文档属性只需提供一个文本输出", d, err)
	}
	for _, n := range []Node{
		{Kind: "variable.getField", Config: Values{"variableId": "item", "path": []string{}}},
		{Kind: "variable.setField", Config: Values{"variableId": "item"}},
		{Kind: "variable.set", Config: Values{"variableId": "item", "path": []string{"doc"}}},
		{Kind: "variable.setField", Config: Values{"variableId": "item", "path": []string{"doc", "title"}}},
		{Kind: "struct.make", Config: Values{"type": "document"}},
		{Kind: "struct.make", Config: Values{"type": "task"}},
		{Kind: "field", Config: Values{"of": "document", "path": []string{"content"}}},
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
