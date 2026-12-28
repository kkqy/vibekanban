package blueprint

import (
	"encoding/json/v2"
	"reflect"
	"testing"
)

func TestAgentReplySeparatesStatusFromContent(t *testing.T) {
	p := Plan{}
	n := Node{ID: "continue", Kind: "session.continue"}
	out, summary, d := p.AgentReply(n, `{"status":"completed","reason":"","summary":"问题清单\n需要用户确认吗？\n","outputs":null}`)
	if d != nil || summary != "" || !reflect.DeepEqual(out, Values{"raw": "问题清单\n需要用户确认吗？\n"}) {
		t.Fatal(out, d)
	}

	n.Config = Values{"outputs": []Field{{ID: "status", Type: "text"}, {ID: "outputs", Type: "bool"}}}
	body := `{"status":"needs_input","outputs":false}`
	out, summary, d = p.AgentReply(n, `{"status":"completed","summary":"结果","outputs":`+body+`}`)
	if d != nil || summary != "结果" || !reflect.DeepEqual(out, Values{"raw": body, "status": "needs_input", "outputs": false}) {
		t.Fatal(out, d)
	}

	for _, tc := range []struct{ reply, code, reason, raw string }{
		{`{"status":"blocked","reason":"缺少项目权限"}`, "agent_blocked", "缺少项目权限", "缺少项目权限"},
		{`{"status":"failed","reason":"编译失败","summary":"已修改代码","outputs":null}`, "agent_failed", "编译失败", "已修改代码"},
	} {
		out, _, d := p.AgentReply(n, tc.reply)
		if d == nil || d.Code != tc.code || d.NodeID != n.ID || d.Message != tc.reason || !reflect.DeepEqual(out, Values{"raw": tc.raw}) {
			t.Fatal(out, d)
		}
	}
}

func TestAgentReplyRejectsIncompleteResults(t *testing.T) {
	p := Plan{}
	n := Node{ID: "review", Kind: "agent.call"}
	for _, raw := range []string{
		"要继续吗？",
		`{"summary":"没有执行结果"}`,
		`{"status":"needs_input","summary":"请选择"}`,
		`{"status":"completed","summary":"  "}`,
		`{"status":"completed","summary":"已完成","outputs":{}}`,
		`{"status":"blocked","reason":" "}`,
		`{"status":"failed","summary":"部分完成"}`,
	} {
		out, _, d := p.AgentReply(n, raw)
		if d == nil || d.Code != "output_format" || d.NodeID != n.ID || !reflect.DeepEqual(out, Values{"raw": raw}) {
			t.Fatal(raw, out, d)
		}
	}
}

func TestAgentSchemaAllowsNullOrStrictNamedOutputs(t *testing.T) {
	p := Plan{Catalog: fixture[Catalog](t, "catalog")}
	n := Node{Kind: "agent.call", Config: Values{}}
	var root Values
	if err := json.Unmarshal(p.AgentSchema(n), &root); err != nil {
		t.Fatal(err)
	}
	if ReadPath(root, []string{"properties", "outputs", "type"}) != "null" ||
		!reflect.DeepEqual(ReadPath(root, []string{"properties", "status", "enum"}), []any{"completed", "blocked", "failed"}) {
		t.Fatal(root)
	}

	n.Config["outputs"] = []Field{{ID: "items", Type: "struct:suggestion[][]"}, {ID: "score", Type: "decimal"}}
	if err := json.Unmarshal(p.AgentSchema(n), &root); err != nil {
		t.Fatal(err)
	}
	choices := ReadPath(root, []string{"properties", "outputs", "anyOf"}).([]any)
	outputs := choices[0].(Values)
	item := ReadPath(outputs, []string{"properties", "items", "items", "items"}).(Values)
	for _, obj := range []Values{root, outputs, item} {
		if obj["type"] != "object" || obj["additionalProperties"] != false || len(obj["required"].([]any)) != len(obj["properties"].(Values)) {
			t.Fatal(obj)
		}
	}
	if ReadPath(choices[1], []string{"type"}) != "null" || ReadPath(outputs, []string{"properties", "score", "type"}) != "number" ||
		!reflect.DeepEqual(ReadPath(item, []string{"properties", "priority", "enum"}), []any{"low", "normal", "high"}) {
		t.Fatal(choices)
	}
}
