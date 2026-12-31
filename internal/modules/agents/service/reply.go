package service

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

func Instructions(catalog bp.Catalog, fields []bp.Field) string {
	return instructions(catalog, fields, false, false)
}

func instructions(catalog bp.Catalog, fields []bp.Field, questions, interactive bool) string {
	var prompt strings.Builder
	if interactive {
		prompt.WriteString("请核对进度，继续完成任务并独立验证结果。确需用户决定时，可使用 request_user_input 提问。工具需要权限时通过客户端请求本次批准。不要在终端等待输入。")
		if questions {
			prompt.WriteString("需要结束本轮等待用户时也可返回 needs_input，reason 写明问题，summary 简述进度，outputs 填 null。")
		}
	} else if questions {
		prompt.WriteString(`请先核对进度并继续完成任务，独立验证结果。仅在确实需要用户决定时，结束本轮并返回 needs_input，reason 写明一个具体问题，summary 简述进度，outputs 填 null。不要在终端等待输入。`)
	} else {
		prompt.WriteString(`本轮为无人值守任务。请先核对当前进度，接着完成剩余工作，不要重复执行已完成的操作。遇到选项或歧义时，查阅项目代码、文档和规范，在授权范围内自行选择方案，并简要说明依据。独立验证结果，如实报告。不要请求确认、等待用户回复或用提问代替成果。只有任务明确要求时，计划、问卷等才是最终成果。`)
	}
	prompt.WriteString(`

最终只返回一个 JSON 对象，不加代码围栏。必须包含且仅包含 status、reason、summary、outputs 四个键。前三项为字符串。status 只能取以下值之一。
- completed 表示已按本轮要求执行、验证并得出结论，reason 填空字符串。审查不通过等有效结论也使用 completed。不得虚报完成。
- blocked 表示缺少必要条件且无法自行解决，reason 必须写明具体缺少什么。
- failed 表示执行失败且无法自行修复，reason 必须写明失败原因。
blocked 和 failed 时，summary 可说明已完成的部分或填空字符串，outputs 填 null，不要编造结果。
`)
	if questions {
		prompt.WriteString("另允许 needs_input 表示请求用户回答。\n")
	}
	if len(fields) == 0 {
		prompt.WriteString("completed 时，summary 必须提供实际成果的完整正文，不能为空，outputs 填 null。")
		return prompt.String()
	}
	prompt.WriteString("completed 时，summary 可简述自主决定的依据，没有补充说明时填空字符串。outputs 必须直接给出 JSON 对象。按字段 ID 提供以下全部字段，结构体按字段 ID 填写，枚举使用成员的 value。\n")
	used := map[string]bool{}
	var describe func(string)
	describe = func(t string) {
		for strings.HasSuffix(t, "[]") {
			t = strings.TrimSuffix(t, "[]")
		}
		d, ok := catalog.Type(t)
		if !ok || used[t] {
			return
		}
		used[t] = true
		fmt.Fprintf(&prompt, "%s 定义 %s\n", t, bp.Render(d))
		for _, f := range d.Fields {
			describe(f.Type)
		}
	}
	for _, f := range fields {
		fmt.Fprintf(&prompt, "%s (%s) %s %s\n", f.ID, f.Type, f.Name, f.Description)
		describe(f.Type)
	}
	return prompt.String()
}

func Schema(catalog bp.Catalog, fields []bp.Field) []byte { return schemaFor(catalog, fields, false) }
func schemaFor(catalog bp.Catalog, fields []bp.Field, questions bool) []byte {
	statuses := []string{"completed", "blocked", "failed"}
	if questions {
		statuses = append(statuses, "needs_input")
	}
	scalars := map[string]string{"text": "string", "int": "integer", "decimal": "number", "bool": "boolean"}
	var schema func(string) bp.Values
	object := func(fields []bp.Field) bp.Values {
		properties := bp.Values{}
		required := make([]string, 0, len(fields))
		for _, f := range fields {
			properties[f.ID] = schema(f.Type)
			required = append(required, f.ID)
		}
		return bp.Values{"type": "object", "additionalProperties": false, "properties": properties, "required": required}
	}
	schema = func(t string) bp.Values {
		if element, array := strings.CutSuffix(t, "[]"); array {
			return bp.Values{"type": "array", "items": schema(element)}
		}
		if primitive, ok := scalars[t]; ok {
			return bp.Values{"type": primitive}
		}
		d, _ := catalog.Type(t)
		if d.Kind == "enum" {
			values := make([]any, len(d.Members))
			for i, member := range d.Members {
				values[i] = member.Value
			}
			return bp.Values{"type": scalars[d.Base], "enum": values}
		}
		return object(d.Fields)
	}

	outputs := bp.Values{"type": "null"}
	if len(fields) != 0 {
		outputs = bp.Values{"anyOf": []bp.Values{object(fields), outputs}}
	}
	data, _ := json.Marshal(bp.Values{
		"type": "object", "additionalProperties": false,
		"required": []string{"status", "reason", "summary", "outputs"},
		"properties": bp.Values{
			"status":  bp.Values{"type": "string", "enum": statuses},
			"reason":  bp.Values{"type": "string"},
			"summary": bp.Values{"type": "string"},
			"outputs": outputs,
		},
	}, json.Deterministic(true))
	return data
}

type replyEnvelope struct {
	Status  string         `json:"status"`
	Reason  string         `json:"reason"`
	Summary string         `json:"summary"`
	Outputs jsontext.Value `json:"outputs"`
}

// Reply 将业务引脚与执行说明分开。客户端可能省略空字段，只校验当前状态需要的内容。
func Reply(catalog bp.Catalog, nodeID string, fields []bp.Field, raw string) (values bp.Values, summary string, issue *bp.Diagnostic) {
	return parseReply(catalog, nodeID, fields, raw, false)
}
func parseReply(catalog bp.Catalog, nodeID string, fields []bp.Field, raw string, questions bool) (values bp.Values, summary string, issue *bp.Diagnostic) {
	var reply replyEnvelope
	out := bp.Values{"raw": raw}
	invalid := func(message string) (bp.Values, string, *bp.Diagnostic) {
		return out, "", &bp.Diagnostic{Code: "output_format", NodeID: nodeID, Message: message}
	}
	if err := json.Unmarshal([]byte(raw), &reply, json.RejectUnknownMembers(true)); err != nil {
		return invalid("代理没有按约定格式返回完整结果")
	}
	switch reply.Status {
	case "needs_input":
		if !questions || strings.TrimSpace(reply.Reason) == "" || string(reply.Outputs) != "null" {
			return invalid("未开启提问或问题格式不正确")
		}
		return out, reply.Summary, &bp.Diagnostic{Code: "agent_question", NodeID: nodeID, Message: strings.TrimSpace(reply.Reason)}
	case "blocked", "failed":
		reason := strings.TrimSpace(reply.Reason)
		if reason == "" {
			return invalid("代理没有说明受阻或失败的原因")
		}
		out["raw"] = cmp.Or(strings.TrimSpace(reply.Summary), reason)
		return out, "", &bp.Diagnostic{Code: "agent_" + reply.Status, NodeID: nodeID, Message: reason}
	case "completed":
	default:
		return invalid("代理没有说明本轮是已完成、受阻还是失败")
	}

	if len(fields) == 0 {
		if strings.TrimSpace(reply.Summary) == "" || len(reply.Outputs) != 0 && reply.Outputs.Kind() != 'n' {
			return invalid("代理应将完整成果写入回复正文，留空具名输出")
		}
		out["raw"] = reply.Summary
		return out, "", nil
	}

	var answer bp.Values
	if err := json.Unmarshal(reply.Outputs, &answer); err != nil || answer == nil {
		return invalid("代理没有按要求提供具名输出")
	}
	for _, f := range fields {
		if d := catalog.Check(f.Type, answer[f.ID], f.ID); d != nil {
			d.Code = "output_type"
			d.NodeID = nodeID
			d.PortID = f.ID
			d.Message = "输出「" + f.Name + "」" + d.Message
			return out, "", d
		}
	}
	for _, f := range fields {
		out[f.ID] = answer[f.ID]
	}
	out["raw"] = string(reply.Outputs)
	return out, strings.TrimSpace(reply.Summary), nil
}
