package blueprint

import (
	"reflect"
	"strings"
	"testing"
)

func TestSelectionReadsOnlyChosenInput(t *testing.T) {
	for _, tc := range []struct {
		kind, key, chosen, ignored string
		input                      any
	}{
		{"select", "condition", "no", "yes", false},
		{"pick", "key", "case.todo", "case.done", "todo"},
		{"coalesce", "", "item1", "item2", nil},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			rules := map[string]Values{tc.chosen: {"default": ""}}
			if tc.key != "" {
				rules[tc.key] = Values{"default": tc.input}
			}
			g := Graph{Format: 1, Nodes: []Node{
				{ID: "absent", Kind: "file.read"},
				{ID: "value", Kind: tc.kind, Config: Values{"type": "text", "keyType": "enum:status", "count": 3}, Inputs: rules},
				{ID: "show", Kind: "ui.show", Inputs: map[string]Values{"text": {"default": "兜底"}}},
			}, Edges: []Edge{
				{Kind: "data", From: Endpoint{"absent", "value"}, To: Endpoint{"value", tc.ignored}},
				{Kind: "data", From: Endpoint{"value", "value"}, To: Endpoint{"show", "text"}},
			}}
			p, issues := Compile(g, Catalog{})
			if len(issues) > 0 {
				t.Fatal(issues)
			}
			res, d := p.ResolveInputs("show", Reads{Read: func(Node, Values) (any, error) {
				t.Fatal("读取了未选中的文件")
				return nil, nil
			}})
			if d != nil || res.Values["text"] != "" || res.Functions["absent"] != nil {
				t.Fatal(res, d)
			}
		})
	}
}

func TestStructProjectionConversionAndTemplate(t *testing.T) {
	c := Catalog{Types: []TypeDef{{ID: "item", Name: "事项", Kind: "struct", Fields: []Field{{ID: "name", Name: "名称", Type: "text"}, {ID: "count", Name: "数量", Type: "int"}}}}}
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "parse", Kind: "convert", Config: Values{"of": "text", "type": "struct:item[]"}, Inputs: map[string]Values{"value": {"default": `[{"name":"中文📦","count":0}]`}}},
		{ID: "first", Kind: "array.at", Config: Values{"itemType": "struct:item"}, Expand: []Projection{{ID: "qty", Port: "value", Path: []string{"count"}}}},
		{ID: "format", Kind: "text.format", Config: Values{
			"args":     []Field{{ID: "detail", Name: "事项", Type: "struct:item", Rule: Values{"optional": true}}, {ID: "quantity", Name: "数量", Type: "int", Rule: Values{"optional": true}}},
			"template": []Values{{"input": "detail", "path": []string{"name"}}, {"text": " × "}, {"input": "quantity"}},
		}},
		{ID: "slice", Kind: "text.slice", Inputs: map[string]Values{"start": {"default": float64(2)}}},
		{ID: "show", Kind: "ui.show"},
	}, Edges: []Edge{
		{Kind: "data", From: Endpoint{"parse", "value"}, To: Endpoint{"first", "items"}},
		{Kind: "data", From: Endpoint{"first", "value"}, To: Endpoint{"format", "detail"}},
		{Kind: "data", From: Endpoint{"first", "qty"}, To: Endpoint{"format", "quantity"}},
		{Kind: "data", From: Endpoint{"format", "value"}, To: Endpoint{"slice", "text"}},
		{Kind: "data", From: Endpoint{"slice", "value"}, To: Endpoint{"show", "text"}},
	}}
	p, issues := Compile(g, c)
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	out, d := p.ResolveInputs("show", Reads{})
	if d != nil || out.Values["text"] != "📦 × 0" {
		t.Fatal(out, d)
	}
	g.Nodes[0].Inputs["value"]["default"] = `[{"name":"订单","count":false}]`
	p, _ = Compile(g, c)
	if _, d := p.ResolveInputs("show", Reads{}); d == nil || d.NodeID != "parse" || !strings.Contains(d.Message, "第 1 项.count") {
		t.Fatal(d)
	}
}

func TestArrayComparisonAndStableResults(t *testing.T) {
	a := Values{"name": "订单一", "score": float64(0)}
	b := Values{"name": "报告", "score": float64(1)}
	c := Values{"name": "订单二", "score": float64(1)}
	items := []any{a, b, c, a}
	in := Values{"items": items, "value": float64(1)}
	config := Values{"path": []string{"score"}, "op": "ge"}
	eval := func(kind string, config Values, want any) any {
		t.Helper()
		got, err := arrays(Node{Kind: "array." + kind, Config: config}, in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s 得到 %v，期望 %v，错误 %v", kind, got, want, err)
		}
		return got
	}
	filtered := eval("filter", config, []any{b, c})
	eval("find", config, b)
	eval("findIndex", config, float64(1))
	config = Values{"path": []string{"name"}, "op": "contains"}
	in["value"] = "订单"
	in["items"] = filtered
	eval("filter", config, []any{c})
	in["items"] = items
	eval("filter", config, []any{a, c, a})
	in["value"] = "不存在"
	eval("find", config, nil)
	eval("findIndex", config, float64(-1))
	in["index"], in["value"] = float64(0), a
	eval("removeAt", nil, []any{b, c, a})
	eval("remove", nil, []any{b, c})
	byScore := Values{"path": []string{"score"}, "descending": true}
	eval("sort", byScore, []any{b, c, a, a})
	eval("unique", byScore, []any{a, b})
	in["other"] = []any{a}
	eval("diff", byScore, []any{b, c})
	eval("intersect", byScore, []any{a, a})
	eval("project", Values{"path": []string{"name"}}, []any{"订单一", "报告", "订单二", "订单一"})
}

func TestIndependentScalarNodes(t *testing.T) {
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "floor", Kind: "math.floor", Inputs: map[string]Values{"value": {"default": -1.2}}},
		{ID: "limit", Kind: "compare.le", Config: Values{"type": "int"}, Inputs: map[string]Values{"right": {"default": float64(-2)}}},
		{ID: "suffix", Kind: "text.ends", Inputs: map[string]Values{"text": {"default": "修复文档"}, "part": {"default": "修复"}}},
		{ID: "and", Kind: "and"},
	}, Edges: []Edge{
		{Kind: "data", From: Endpoint{"floor", "value"}, To: Endpoint{"limit", "left"}},
		{Kind: "data", From: Endpoint{"limit", "value"}, To: Endpoint{"and", "left"}},
		{Kind: "data", From: Endpoint{"suffix", "value"}, To: Endpoint{"and", "right"}},
	}}
	p, issues := Compile(g, Catalog{})
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	result, d := p.ResolveInputs("and", Reads{})
	if d != nil || result.Values["left"] != true || result.Values["right"] != false {
		t.Fatal("负数向下取整应命中边界，前缀不能当作后缀", result, d)
	}
}

func TestNumericAndTimeBoundaries(t *testing.T) {
	for _, tc := range []struct {
		op   string
		a, b float64
	}{
		{"mod", 1, 0}, {"pow", -1, 0.5}, {"pow", 10, 999},
	} {
		if _, err := numbers(Node{Kind: "math." + tc.op, Config: Values{"type": "decimal"}}, Values{"left": tc.a, "right": tc.b}); err == nil {
			t.Fatal(tc)
		}
	}
	start := "2026-12-31T23:59:59.75+08:00"
	end, err := times(Node{Kind: "time.add"}, Values{"time": start, "seconds": 0.5})
	if err != nil || end != "2027-01-01T00:00:00.25+08:00" {
		t.Fatal(end, err)
	}
	if diff, err := times(Node{Kind: "time.diff"}, Values{"time": start, "end": "2026-12-31T16:00:00.25Z"}); err != nil || diff != 0.5 {
		t.Fatal(diff, err)
	}
}
