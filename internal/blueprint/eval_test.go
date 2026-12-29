package blueprint

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestReadsAreLocalToOneAction(t *testing.T) {
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "read", Kind: "file.read"},
		{ID: "edit", Kind: "task.edit", Inputs: map[string]Values{"title": {"default": "标题"}}},
	}, Edges: []Edge{
		{Kind: "data", From: Endpoint{"read", "value"}, To: Endpoint{"edit", "title"}},
		{Kind: "data", From: Endpoint{"read", "value"}, To: Endpoint{"edit", "content"}},
	}}
	p, issues := Compile(g, Catalog{})
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	count := 0
	reads := Reads{Read: func(_ Node, _ Values) (any, error) {
		count++
		switch count {
		case 1:
			return "", nil
		case 2:
			return "发生变化", nil
		default:
			return nil, errors.New("读取失败")
		}
	}}
	for i, want := range []string{"", "发生变化"} {
		v, d := p.ResolveInputs("edit", reads)
		if d != nil || v.Values["title"] != want || v.Values["content"] != want || count != i+1 {
			t.Fatal(i, v, count, d)
		}
	}
	if v, d := p.ResolveInputs("edit", reads); d == nil || d.NodeID != "read" || v.Functions["read"] == nil {
		t.Fatal(v, d)
	}
}

func TestWireDoesNotReplaceFalsyValuesWithDefaults(t *testing.T) {
	c := Catalog{}
	for _, tc := range []struct {
		typ           string
		got, fallback any
	}{
		{"text", "", "文本"}, {"int", float64(0), float64(1)}, {"bool", false, true}, {"text[]", []any{}, []any{"x"}},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			n := Node{ID: "source", Kind: "ui.input", Config: Values{"fields": []Field{{ID: "field", Name: "值", Type: tc.typ, Rule: Values{"optional": true}}}}}
			consume := Node{ID: "use", Kind: "equals", Config: Values{"type": tc.typ}, Inputs: map[string]Values{"left": {"default": tc.fallback}}}
			g := Graph{Format: 1, Nodes: []Node{n, consume}, Edges: []Edge{{"data", Endpoint{"source", "field"}, Endpoint{"use", "left"}}}}
			p, issues := Compile(g, c)
			if len(issues) > 0 {
				t.Fatal(issues)
			}
			for _, input := range []any{tc.got, nil} {
				v, d := p.ResolveInputs("use", Reads{Output: func(string, string) (any, error) { return input, nil }})
				expected := input
				if input == nil {
					expected = tc.fallback
				}
				if _, set := v.Values["right"]; d != nil || set || v.Wired["left"] != (input != nil) || !reflect.DeepEqual(v.Values["left"], expected) {
					t.Fatal(v, d)
				}
			}
			if c.CheckRule(tc.typ, Values{"optional": true, "default": tc.got}) == nil || c.CheckRule(tc.typ, Values{}) == nil {
				t.Fatal("设置默认值与不设置默认值需要二选一")
			}
		})
	}
}

func TestPromptOnlyReferencesSelectedFieldAndChecksNestedOutputs(t *testing.T) {
	c := fixture[Catalog](t, "catalog")
	p := Plan{Catalog: c}
	n := Node{ID: "review", Kind: "agent.call", Config: Values{
		"template": []Values{{"text": "主题 "}, {"input": "t", "path": []string{"title"}}},
		"outputs":  []Field{{ID: "ok", Name: "通过", Type: "bool"}, {ID: "items", Name: "后续工作", Type: "struct:suggestion[]"}},
	}}
	prompt := p.Prompt(n, Values{"t": Values{"title": "订单", "content": "不传正文"}, "etc": "不传其他"})
	if prompt != "主题 订单" {
		t.Fatal(prompt)
	}
	if p.Prompt(n, Values{"prompt": "整段替代"}) != "整段替代" {
		t.Fatal("连线提示词没有优先使用")
	}
	instructions := p.AgentInstructions(n)
	for _, want := range []string{"无人值守", "items (struct:suggestion[]) 后续工作", "建议细节", "enum:priority 定义"} {
		if !strings.Contains(instructions, want) {
			t.Fatal(instructions)
		}
	}
	good := `{"ok":false,"items":[{"title":"甲","content":"","priority":"low","files":[]}]}`
	reply := `{"status":"completed","outputs":` + good + `}`
	if out, _, d := p.AgentReply(n, reply); d != nil || out["ok"] != false || out["raw"] != good {
		t.Fatal(out, d)
	}
	bad := strings.Replace(reply, "}]", "},{}]", 1)
	out, _, d := p.AgentReply(n, bad)
	if d == nil || d.Code != "output_type" || d.Expected != "text" || !reflect.DeepEqual(d.Path, []any{"items", 1, "title"}) || out["raw"] != bad || len(out) != 1 {
		t.Fatal(out, d)
	}
	if _, _, d := p.AgentReply(n, `{"status":"completed","outputs":{"items":[]}}`); d == nil || d.Expected != "bool" {
		t.Fatal("缺少结论被误认为假")
	}
}

func TestNominalTypesAndStablePorts(t *testing.T) {
	c := fixture[Catalog](t, "catalog")
	second := c.Types[0]
	second.ID = "other"
	c.Types = append(c.Types, second)
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "input", Kind: "constant", Config: Values{"type": "enum:priority", "value": "low"}},
		{ID: "test", Kind: "equals", Config: Values{"type": "enum:other"}},
	}, Edges: []Edge{{"data", Endpoint{"input", "value"}, Endpoint{"test", "left"}}}}
	if _, issues := Compile(g, c); len(issues) != 1 || issues[0].Code != "type_mismatch" {
		t.Fatal(issues)
	}
	g = fixture[Graph](t, "parallel-review")
	c.Operations[2].Name = "新入口"
	c.Operations[2].Params[0].Name = "新参数名"
	plan, issues := Compile(g, c)
	if len(issues) != 0 || plan.Label("event") != "新入口" || len(plan.Entries["operation:review"]) != 1 {
		t.Fatal(issues)
	}
}

func TestFunctionCycleShowsDependencyPath(t *testing.T) {
	g := Graph{Format: 1, Nodes: []Node{{ID: "use", Kind: "not"}, {ID: "a", Kind: "not"}, {ID: "b", Kind: "not"}}, Edges: []Edge{
		{"data", Endpoint{"a", "value"}, Endpoint{"use", "value"}},
		{"data", Endpoint{"a", "value"}, Endpoint{"b", "value"}},
		{"data", Endpoint{"b", "value"}, Endpoint{"a", "value"}},
	}}
	_, issues := Compile(g, Catalog{})
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "a → b → a") {
		t.Fatal(issues)
	}
}

func TestLogicalInputsShortCircuit(t *testing.T) {
	for _, kind := range []string{"and", "or"} {
		t.Run(kind, func(t *testing.T) {
			g := Graph{Format: 1, Nodes: []Node{
				{ID: "left", Kind: "ui.confirm"},
				{ID: "right", Kind: "file.exists"},
				{ID: "op", Kind: kind},
				{ID: "test", Kind: "branch"},
			}, Edges: []Edge{
				{"data", Endpoint{"left", "confirmed"}, Endpoint{"op", "left"}},
				{"data", Endpoint{"right", "value"}, Endpoint{"op", "right"}},
				{"data", Endpoint{"op", "value"}, Endpoint{"test", "condition"}},
			}}
			plan, issues := Compile(g, Catalog{})
			if len(issues) != 0 {
				t.Fatal(issues)
			}
			stop := kind == "or"
			var left any = stop
			reads := Reads{
				Output: func(string, string) (any, error) { return left, nil },
				Read:   func(Node, Values) (any, error) { return nil, errors.New("读取失败") },
			}
			v, d := plan.ResolveInputs("test", reads)
			if d != nil || v.Values["condition"] != stop || v.Functions["right"] != nil {
				t.Fatal("左值已确定结果时仍读取了右值", v, d)
			}
			left = !stop
			if _, d := plan.ResolveInputs("test", reads); d == nil || d.NodeID != "right" {
				t.Fatal("仍需右值时应保留读取错误", d)
			}
			left = nil
			if _, d := plan.ResolveInputs("test", reads); d == nil || d.NodeID != "op" || !strings.Contains(d.Message, "左值") {
				t.Fatal("缺少左值应报告输入错误", d)
			}
		})
	}
}

func TestTemplateReadsOnlyUsedArguments(t *testing.T) {
	for _, kind := range []string{"agent.call", "session.continue", "text.format"} {
		t.Run(kind, func(t *testing.T) {
			n := Node{ID: "render", Kind: kind, Config: Values{
				"args": []Field{
					{ID: "used", Name: "正文", Type: "text", Rule: Values{"optional": true}},
					{ID: "unused", Name: "备注", Type: "text", Rule: Values{"optional": true}},
				},
				"template": []Values{{"input": "used"}},
			}}
			g := Graph{Format: 1, Nodes: []Node{
				n, {ID: "source", Kind: "file.read"}, {ID: "absent", Kind: "file.read"},
			}, Edges: []Edge{
				{"data", Endpoint{"source", "value"}, Endpoint{n.ID, "used"}},
				{"data", Endpoint{"absent", "value"}, Endpoint{n.ID, "unused"}},
			}}
			if n.IsAgentCall() {
				g.Nodes[0].Inputs = map[string]Values{"timeout": {"default": float64(30)}}
				g.Nodes = append(g.Nodes, Node{ID: "input", Kind: "task.note"})
				g.Edges = append(g.Edges, Edge{"data", Endpoint{"input", "text"}, Endpoint{n.ID, "prompt"}})
			}
			plan, issues := Compile(g, Catalog{})
			if len(issues) != 0 {
				t.Fatal(issues)
			}
			reads := Reads{
				Output: func(string, string) (any, error) { return nil, nil },
				Read: func(src Node, _ Values) (any, error) {
					if src.ID != "source" {
						t.Fatal("读取了未引用的文件")
					}
					return "模板内容", nil
				},
				Default: func(typ string, value any) (any, error) {
					if typ == "agent" {
						return Values{"provider": "codex", "model": "", "instructions": "", "skillIds": []any{}, "mcpIds": []any{}}, nil
					}
					return value, nil
				},
			}
			v, d := plan.ResolveInputs(n.ID, reads)
			if d != nil || plan.Prompt(n, v.Values) != "模板内容" || v.Functions["source"] == nil || v.Functions["absent"] != nil {
				t.Fatal("未提供完整提示词时应按模板引用求值", v, d)
			}
			if kind == "text.format" {
				g.Edges[1].From = Endpoint{n.ID, "value"}
				if _, issues := Compile(g, Catalog{}); len(issues) != 1 || !strings.Contains(issues[0].Message, "循环引用") {
					t.Fatal("未引用的模板参数仍需检查循环依赖", issues)
				}
				return
			}
			g.Nodes[0].Inputs["prompt"] = Values{"default": "默认提示词"}
			plan, issues = Compile(g, Catalog{})
			if len(issues) != 0 {
				t.Fatal(issues)
			}
			v, d = plan.ResolveInputs(n.ID, reads)
			if d != nil || plan.Prompt(n, v.Values) != "默认提示词" || len(v.Functions) != 0 || v.Wired["prompt"] {
				t.Fatal("连线没有值时应使用默认提示词并跳过模板参数", v, d)
			}
			for _, prompt := range []string{"", "整段提示词"} {
				reads.Output = func(string, string) (any, error) { return prompt, nil }
				v, d = plan.ResolveInputs(n.ID, reads)
				if d != nil || plan.Prompt(n, v.Values) != prompt || len(v.Functions) != 0 ||
					v.Values["used"] != nil || !v.Wired["prompt"] || v.Values["timeout"] != float64(30) {
					t.Fatal("完整提示词应跳过模板参数并保留固定参数", v, d)
				}
			}
		})
	}
}
