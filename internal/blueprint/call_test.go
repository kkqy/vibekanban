package blueprint

import (
	"reflect"
	"slices"
	"testing"
)

func TestCallReturnsDeclaredOutputs(t *testing.T) {
	c := Catalog{Operations: []Operation{{ID: "export", Name: "导出报告", Target: "project", Outputs: []Field{
		{ID: "reports", Key: "files", Name: "报告", Type: "artifact[]"},
		{ID: "origin", Name: "来源", Type: "text"},
	}}}}
	nodes := Library()
	info := nodes[slices.IndexFunc(nodes, func(d Descriptor) bool { return d.Kind == "call.info" })]
	g := Graph{Format: 1, Nodes: []Node{
		{ID: "info", Kind: "call.info", Expand: info.Menu.Expand},
		{ID: "file", Kind: "artifact.publish"},
		{ID: "array", Kind: "array.make", Config: Values{"itemType": "artifact", "count": 1}},
		{ID: "done", Kind: "call.return", Config: Values{"operationId": "export"}},
		{ID: "error", Kind: "call.error"},
	}, Edges: []Edge{
		{"exec", Endpoint{"file", "next"}, Endpoint{"done", "in"}},
		{"exec", Endpoint{"file", "fail"}, Endpoint{"error", "in"}},
		{"data", Endpoint{"file", "error"}, Endpoint{"error", "message"}},
		{"data", Endpoint{"file", "artifact"}, Endpoint{"array", "item0"}},
		{"data", Endpoint{"array", "value"}, Endpoint{"done", "reports"}},
		{"data", Endpoint{"info", "source"}, Endpoint{"done", "origin"}},
	}}
	p, issues := Compile(g, c)
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	for _, id := range []string{"done", "error"} {
		if slices.ContainsFunc(p.Layout[id].Ports, func(pin Port) bool { return pin.Direction == "out" }) {
			t.Fatal("返回节点不能继续连线", id)
		}
	}
	file := Values{"id": "f", "projectId": "p", "runId": "r", "name": "报告", "size": float64(10),
		"sha256": "摘要", "taskIds": []any{}, "createdAt": "发布时间"}
	got, issue := p.ResolveInputs("done", Reads{
		Output: func(node, pin string) (any, error) { return file, nil },
		Read: func(n Node, values Values) (any, error) {
			return Values{"callId": "c", "source": "external", "appId": "a", "appName": "测试", "externalId": ""}, nil
		},
	})
	if issue != nil || !reflect.DeepEqual(got.Values, Values{"reports": []any{file}, "origin": "external"}) {
		t.Fatal("蓝图内按稳定字段标识传递产物数组和调用信息", got, issue)
	}
	c.Operations[0].Outputs = nil
	if d, err := Describe(g.Nodes[3], g, c); err != nil || len(d.Ports) != 1 || d.Ports[0].Kind != "exec" {
		t.Fatal("操作没有输出时也能返回", d, err)
	}
}

func TestArtifactOnlyComesFromRuntime(t *testing.T) {
	c := Catalog{Types: []TypeDef{{ID: "batch", Kind: "struct", Fields: []Field{
		{ID: "files", Name: "报告", Type: "artifact[]"},
	}}}}
	if typ, err := c.FieldType("artifact", []string{"size"}, false); err != nil || typ != "int" {
		t.Fatal("产物大小可读", typ, err)
	}
	if _, err := c.FieldType("artifact", []string{"size"}, true); err == nil {
		t.Fatal("不应能写入产物属性")
	}
	fields := []Field{{ID: "result", Name: "结果", Type: "struct:batch", Rule: Values{"optional": true}}}
	for _, n := range []Node{
		{Kind: "constant", Config: Values{"type": "artifact[]", "value": []any{}}},
		{Kind: "convert", Config: Values{"of": "text", "type": "artifact"}},
		{Kind: "struct.make", Config: Values{"type": "artifact"}},
		{Kind: "struct.make", Config: Values{"type": "struct:artifact"}},
		{Kind: "agent.call", Config: Values{"outputs": fields}},
		{Kind: "session.continue", Config: Values{"outputs": fields}},
		{Kind: "ui.input", Config: Values{"fields": fields}},
		{Kind: "mcp.call", Config: Values{"serverId": "a", "tool": "t", "outputType": "struct:batch"}},
		{Kind: "debug.log", Config: Values{"type": "struct:batch"}, Inputs: map[string]Values{
			"value": {"default": Values{"files": []any{}}},
		}},
	} {
		n.ID = "fake"
		if _, issues := Compile(Graph{Format: 1, Nodes: []Node{n}}, c); len(issues) == 0 {
			t.Fatal("不允许创建产物引用", n)
		}
	}
}
