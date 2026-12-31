package blueprint

import (
	"slices"
	"strings"
	"testing"
)

func TestLibraryPresetsOnlyApplyToNewNodes(t *testing.T) {
	nodes := Library()
	for i, n := range nodes {
		if n.Name == "" || n.Menu == nil || n.Menu.Group == "" || i > 0 && nodes[i-1].Kind >= n.Kind {
			t.Fatal("节点目录应按种类排列，每种只出现一次并附带创建信息", n)
		}
		for field, choices := range n.Config {
			if preset, ok := n.Menu.Preset[field]; ok && !hasOption(choices, Text(preset)) {
				t.Fatalf("%s 的预设 %s=%v 不在可选项中", n.Kind, field, preset)
			}
		}
	}
	index := slices.IndexFunc(nodes, func(n Descriptor) bool { return n.Kind == "ui.buttons" })
	if index < 0 {
		t.Fatal("目录中没有自定义按钮")
	}
	example := nodes[index]
	saved, err := Describe(Node{Kind: example.Kind, Config: Values{
		"buttons": []Member{{ID: "review", Name: "单独复核"}},
	}}, Graph{}, Catalog{})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Menu != nil || !slices.ContainsFunc(saved.Ports, func(p Port) bool {
		return p.ID == "button.review" && p.Name == "单独复核"
	}) || slices.ContainsFunc(saved.Ports, func(p Port) bool { return p.ID == "button.first" }) {
		t.Fatal("已保存节点应保留原有按钮和端口", saved)
	}
}

func TestEventLibraryMatchesCompiledEntries(t *testing.T) {
	g := Graph{Format: 1}
	for _, d := range Library() {
		if d.Category != "event" || strings.HasPrefix(d.Kind, "event.operation.") {
			continue
		}
		if d.Config["event"] != nil || !hasOption(d.Config["source"], "user") {
			t.Fatal("事件节点仅提供筛选项", d)
		}
		task := strings.HasPrefix(d.Kind, "event.task.")
		if hasOption(d.Config["beforeStatus"], "todo") != (task && d.Kind != "event.task.added") ||
			hasOption(d.Config["status"], "done") != (task && d.Kind != "event.task.deleted") {
			t.Fatal("状态筛选应与任务快照一致", d)
		}
		g.Nodes = append(g.Nodes, Node{ID: d.Kind, Kind: d.Kind})
	}
	plan, issues := Compile(g, Catalog{})
	if len(issues) != 0 || len(plan.Entries) != 11 {
		t.Fatal("每个任务和文档事件都应有独立入口", plan.Entries, issues)
	}
	for _, n := range g.Nodes {
		key := strings.TrimPrefix(n.Kind, "event.")
		if !slices.Equal(plan.Entries[key], []string{n.ID}) {
			t.Fatal("事件分发应使用业务事件名称", key, plan.Entries)
		}
	}
}

func TestDataNodePresetsAndPins(t *testing.T) {
	nodes := Library()
	for _, tc := range []struct {
		kind, inputs, output string
	}{
		{"math.pow", "left right", "decimal"},
		{"math.abs", "value", "decimal"},
		{"math.round", "value", "int"},
		{"compare.le", "left right", "bool"},
		{"text.starts", "text part", "bool"},
		{"array.find", "items value", "task"},
		{"array.findIndex", "items value", "int"},
		{"array.filter", "items value", "task[]"},
		{"array.remove", "items value", "task[]"},
		{"array.removeAt", "items index", "task[]"},
		{"array.sort", "items", "task[]"},
		{"array.project", "items", "text[]"},
	} {
		i := slices.IndexFunc(nodes, func(n Descriptor) bool { return n.Kind == tc.kind })
		if i < 0 {
			t.Fatal("缺少节点", tc.kind)
		}
		node := nodes[i]
		for _, key := range []string{"op", "by", "result"} {
			if key == "op" && (tc.kind == "array.filter" || tc.kind == "array.find" || tc.kind == "array.findIndex") {
				if node.Menu.Preset[key] != "eq" || !hasOption(node.Config[key], "contains") || node.Ports[1].Type != "enum:status" {
					t.Fatal("数组比较应默认按任务状态判断相等，并提供比较方式选项", tc.kind, node)
				}
				continue
			}
			if node.Menu.Preset[key] != nil || node.Config[key] != nil {
				t.Fatal("操作由节点种类决定", tc.kind, key)
			}
		}
		d, err := Describe(Node{Kind: tc.kind, Config: node.Menu.Preset}, Graph{}, Catalog{})
		var inputs []string
		for _, pin := range d.Ports {
			if pin.Direction == "in" {
				inputs = append(inputs, pin.ID)
			}
		}
		if err != nil || strings.Join(inputs, " ") != tc.inputs || d.ValueType() != tc.output {
			t.Fatal("预设引脚与节点用途不符", tc.kind, d.Ports, err)
		}
	}
	for _, n := range []Node{
		{Kind: "math.add"},
		{Kind: "compare.lt", Config: Values{"type": "bool"}},
		{Kind: "array.find", Config: Values{"itemType": "text"}},
		{Kind: "array.filter", Config: Values{"itemType": "task", "path": []string{"status"}, "op": "contains"}},
	} {
		if _, err := Describe(n, Graph{}, Catalog{}); err == nil {
			t.Fatal("无效配置不应继承菜单预设", n)
		}
	}
}

func TestInputRequirementsAreIndependentOfDefaults(t *testing.T) {
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "branch", Kind: "branch"},
		{ID: "create", Kind: "task.create", Inputs: map[string]Values{"title": {"default": "预设"}}},
		{ID: "edit", Kind: "task.edit"},
		{ID: "slice", Kind: "text.slice"},
		{ID: "call", Kind: "agent.call"},
		{ID: "resume", Kind: "session.continue"},
		{ID: "doc", Kind: "document.edit"},
		{ID: "tool", Kind: "mcp.call", Config: Values{"serverId": "m", "tool": "search", "inputSchema": Values{
			"properties": Values{"query": Values{"type": "string"}, "limit": Values{"type": "integer"}},
			"required":   []string{"query"},
		}}},
	}}
	plan, issues := Compile(g, Catalog{})
	if len(issues) != 0 {
		t.Fatal("运行时所需输入可以稍后提供", issues)
	}
	for _, tc := range []struct{ id, required, advanced string }{
		{"branch", "condition", ""},
		{"create", "title", ""},
		{"edit", "task", ""},
		{"slice", "text start", ""},
		{"tool", "query", ""},
		{"call", "agent", "model mcpIds skillIds directory timeout allowQuestions interactive onLimit"},
		{"resume", "session", "timeout allowQuestions interactive onLimit"},
		{"doc", "document", "baseVersion"},
	} {
		var required, advanced []string
		for _, pin := range plan.Layout[tc.id].Ports {
			if (pin.Required || pin.Advanced) && (pin.Kind != "data" || pin.Direction != "in") {
				t.Fatal("只标记数据输入", pin)
			}
			if pin.Required {
				required = append(required, pin.ID)
			}
			if pin.Advanced {
				advanced = append(advanced, pin.ID)
			}
		}
		if strings.Join(required, " ") != tc.required || strings.Join(advanced, " ") != tc.advanced {
			t.Fatal(tc.id, required, advanced)
		}
	}
}

func TestEnumChoicePorts(t *testing.T) {
	for _, tc := range []struct{ kind, key, other string }{
		{"switch", "enum:status", "未提供"}, {"pick", "enum:status", ""},
		{"switch", "text", "其他"}, {"pick", "text", "其他"},
	} {
		n := Node{Kind: tc.kind, Config: Values{"type": "text", "keyType": tc.key, "cases": []Member{{ID: "x", Name: "甲", Value: "x"}}}}
		d, err := Describe(n, Graph{}, Catalog{})
		if err != nil {
			t.Fatal(err)
		}
		var other string
		for _, pin := range d.Ports {
			if pin.ID == "other" {
				other = pin.Name
			}
		}
		if other != tc.other {
			t.Fatal(tc, d.Ports)
		}
	}
}
