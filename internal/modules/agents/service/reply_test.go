package service

import (
	"encoding/json/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/kkqy/vibekanban/docs/design"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func TestAgentQuestionProtocol(t *testing.T) {
	c := bp.Catalog{}
	for _, fields := range [][]bp.Field{nil, {{ID: "passed", Type: "bool"}}} {
		raw := `{"status":"needs_input","reason":"是否保留筛选？","summary":"已核对订单","outputs":null}`
		if _, _, d := Reply(c, "a", fields, raw); d == nil || d.Code != "output_format" || strings.Contains(string(Schema(c, fields)), "needs_input") {
			t.Fatal("改变了原有协议", d)
		}
		out, summary, d := parseReply(c, "a", fields, raw, true)
		if d == nil || d.Code != "agent_question" || d.Message != "是否保留筛选？" || summary != "已核对订单" || out["passed"] != nil || !strings.Contains(string(schemaFor(c, fields, true)), "needs_input") {
			t.Fatal(out, summary, d)
		}
		if _, _, d := parseReply(c, "a", fields, strings.Replace(raw, "needs_input", "blocked", 1), true); d == nil || d.Code != "agent_blocked" {
			t.Fatal(d)
		}
		if _, _, d := parseReply(c, "a", fields, strings.Replace(raw, "null", `{"passed":true}`, 1), true); d == nil || d.Code != "output_format" {
			t.Fatal(d)
		}
	}
}

func TestAgentReplySeparatesStatusFromContent(t *testing.T) {
	c := bp.Catalog{}
	const nodeID = "continue"
	out, summary, d := Reply(c, nodeID, nil, `{"status":"completed","reason":"","summary":"问题清单\n需要用户确认吗？\n","outputs":null}`)
	if d != nil || summary != "" || !reflect.DeepEqual(out, bp.Values{"raw": "问题清单\n需要用户确认吗？\n"}) {
		t.Fatal(out, d)
	}

	fields := []bp.Field{{ID: "status", Type: "text"}, {ID: "outputs", Type: "bool"}}
	body := `{"status":"needs_input","outputs":false}`
	out, summary, d = Reply(c, nodeID, fields, `{"status":"completed","summary":"结果","outputs":`+body+`}`)
	if d != nil || summary != "结果" || !reflect.DeepEqual(out, bp.Values{"raw": body, "status": "needs_input", "outputs": false}) {
		t.Fatal(out, d)
	}

	for _, tc := range []struct{ reply, code, reason, raw string }{
		{`{"status":"blocked","reason":"缺少项目权限"}`, "agent_blocked", "缺少项目权限", "缺少项目权限"},
		{`{"status":"failed","reason":"编译失败","summary":"已修改代码","outputs":null}`, "agent_failed", "编译失败", "已修改代码"},
	} {
		out, _, d := Reply(c, nodeID, fields, tc.reply)
		if d == nil || d.Code != tc.code || d.NodeID != nodeID || d.Message != tc.reason || !reflect.DeepEqual(out, bp.Values{"raw": tc.raw}) {
			t.Fatal(out, d)
		}
	}
}

func TestAgentReplyRejectsIncompleteResults(t *testing.T) {
	c := bp.Catalog{}
	const nodeID = "review"
	for _, raw := range []string{
		"要继续吗？",
		`{"summary":"没有执行结果"}`,
		`{"status":"needs_input","summary":"请选择"}`,
		`{"status":"completed","summary":"  "}`,
		`{"status":"completed","summary":"已完成","outputs":{}}`,
		`{"status":"blocked","reason":" "}`,
		`{"status":"failed","summary":"部分完成"}`,
	} {
		out, _, d := Reply(c, nodeID, nil, raw)
		if d == nil || d.Code != "output_format" || d.NodeID != nodeID || !reflect.DeepEqual(out, bp.Values{"raw": raw}) {
			t.Fatal(raw, out, d)
		}
	}
}

func replyCatalog(t *testing.T) bp.Catalog {
	t.Helper()
	var c bp.Catalog
	raw, err := design.Examples.ReadFile("examples/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAgentSchemaAllowsNullOrStrictNamedOutputs(t *testing.T) {
	c := replyCatalog(t)
	var root bp.Values
	if err := json.Unmarshal(Schema(c, nil), &root); err != nil {
		t.Fatal(err)
	}
	if bp.ReadPath(root, []string{"properties", "outputs", "type"}) != "null" ||
		!reflect.DeepEqual(bp.ReadPath(root, []string{"properties", "status", "enum"}), []any{"completed", "blocked", "failed"}) {
		t.Fatal(root)
	}

	fields := []bp.Field{{ID: "items", Type: "struct:suggestion[][]"}, {ID: "score", Type: "decimal"}}
	if err := json.Unmarshal(Schema(c, fields), &root); err != nil {
		t.Fatal(err)
	}
	choices := bp.ReadPath(root, []string{"properties", "outputs", "anyOf"}).([]any)
	outputs := choices[0].(bp.Values)
	item := bp.ReadPath(outputs, []string{"properties", "items", "items", "items"}).(bp.Values)
	for _, obj := range []bp.Values{root, outputs, item} {
		if obj["type"] != "object" || obj["additionalProperties"] != false || len(obj["required"].([]any)) != len(obj["properties"].(bp.Values)) {
			t.Fatal(obj)
		}
	}
	if bp.ReadPath(choices[1], []string{"type"}) != "null" || bp.ReadPath(outputs, []string{"properties", "score", "type"}) != "number" ||
		!reflect.DeepEqual(bp.ReadPath(item, []string{"properties", "priority", "enum"}), []any{"low", "normal", "high"}) {
		t.Fatal(choices)
	}
}

func TestAgentInstructionsAndNestedOutputs(t *testing.T) {
	c := replyCatalog(t)
	fields := []bp.Field{{ID: "ok", Name: "通过", Type: "bool"}, {ID: "items", Name: "后续工作", Type: "struct:suggestion[]"}}
	instructions := Instructions(c, fields)
	for _, want := range []string{"无人值守", "items (struct:suggestion[]) 后续工作", "建议细节", "enum:priority 定义"} {
		if !strings.Contains(instructions, want) {
			t.Fatal(instructions)
		}
	}
	good := `{"ok":false,"items":[{"title":"甲","content":"","priority":"low","files":[]}]}`
	reply := `{"status":"completed","outputs":` + good + `}`
	if out, _, d := Reply(c, "review", fields, reply); d != nil || out["ok"] != false || out["raw"] != good {
		t.Fatal(out, d)
	}
	bad := strings.Replace(reply, "}]", "},{}]", 1)
	out, _, d := Reply(c, "review", fields, bad)
	if d == nil || d.Code != "output_type" || d.Expected != "text" || !reflect.DeepEqual(d.Path, []any{"items", 1, "title"}) || out["raw"] != bad || len(out) != 1 {
		t.Fatal(out, d)
	}
	if _, _, d := Reply(c, "review", fields, `{"status":"completed","outputs":{"items":[]}}`); d == nil || d.Expected != "bool" {
		t.Fatal("缺少结论被误认为假")
	}
}
