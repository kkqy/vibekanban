// Package agents 定义代理、会话和 MCP 工具的蓝图接口。
package agents

import (
	"cmp"
	_ "embed"
	"fmt"
	"maps"
	"slices"

	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

const ID = "agent"

//go:embed schema.sql
var Schema string

//go:embed help.json
var help []byte

func Module() nm.Module {
	task := nm.Field{ID: "task", Name: "目标任务", Type: "task", Required: true}
	name := nm.Field{ID: "name", Name: "会话名称", Type: "text", Required: true}
	session := nm.Field{ID: "session", Name: "会话", Type: "session", Required: true}
	agent := nm.Field{ID: "value", Name: "值", Type: "agent"}
	prompt := nm.Field{ID: "prompt", Name: "提示词", Type: "text"}
	timeout := nm.Field{ID: "timeout", Name: "超时秒数", Type: "int", Advanced: true}
	quota := nm.Field{ID: "onLimit", Name: "额度或限流处理", Type: "enum:agent.limit", Advanced: true}
	interactive := nm.Field{ID: "interactive", Name: "Codex 实时交互", Type: "bool", Advanced: true}
	questions := nm.Field{ID: "allowQuestions", Name: "允许 Agent 提问", Type: "bool", Advanced: true}
	preset := nm.Values{"args": []nm.Field{}, "outputs": []nm.Field{}, "template": []nm.Values{}}
	nodes := []nm.Node{
		{Kind: "task.session.get", Name: "获取任务会话", Icon: "session", Group: "任务管理", Runtime: "read",
			Inputs: []nm.Field{task, name}, Outputs: []nm.Field{{ID: "value", Name: "会话", Type: "session"}}},
		{Kind: "task.session.set", Name: "设置任务会话", Icon: "save", Group: "任务管理", Runtime: "write",
			Inputs: []nm.Field{task, name, session}, Outputs: []nm.Field{session}},
		{Kind: "task.session.remove", Name: "移除任务会话", Icon: "close", Group: "任务管理", Runtime: "write",
			Inputs: []nm.Field{task, name}},
		{Kind: "agent.call", Name: "调用 Agent", Runtime: "call", Preset: preset,
			Inputs: []nm.Field{
				{ID: "agent", Name: "代理", Type: "agent", Required: true, Rule: nm.Values{"default": nm.Values{"resolve": "projectAgent"}}},
				{ID: "model", Name: "模型", Type: "text", Advanced: true}, prompt,
				{ID: "mcpIds", Name: "MCP 服务", Type: "text[]", Advanced: true},
				{ID: "skillIds", Name: "技能", Type: "text[]", Advanced: true},
				{ID: "directory", Name: "工作目录", Type: "text", Advanced: true}, timeout, questions, interactive, quota,
			}, Outputs: []nm.Field{session}, Dynamic: replyPorts},
		{Kind: "session.continue", Name: "继续会话", Icon: "session", Runtime: "call", SessionInput: "session", Preset: preset,
			Inputs: []nm.Field{session, prompt, timeout, questions, interactive, quota}, Outputs: []nm.Field{session}, Dynamic: replyPorts},
		{Kind: "agent.handoff", Name: "生成交接内容", Icon: "session", Runtime: "handoff", Inputs: []nm.Field{
			{ID: "session", Name: "来源会话", Type: "session"},
			{ID: "task", Name: "需求", Type: "task"},
			{ID: "messages", Name: "附上公开消息", Type: "bool", Rule: nm.Values{"default": true}},
			{ID: "tests", Name: "测试记录", Type: "text"},
			{ID: "note", Name: "补充说明", Type: "text"},
			{ID: "changes", Name: "附上工作区差异", Type: "bool"},
		}, Outputs: []nm.Field{{ID: "text", Name: "交接内容", Type: "text"}, {ID: "source", Name: "来源步骤", Type: "int"}}},
		{Kind: "session.agent", Name: "获取会话代理", Runtime: "read", Inputs: []nm.Field{session}, Outputs: []nm.Field{agent}},
		{Kind: "mcp.call", Name: "调用 MCP 工具", Icon: "plug", Runtime: "tool", Dynamic: toolPorts, Validate: func(config nm.Values) error {
			if nm.Text(config["serverId"]) == "" || nm.Text(config["tool"]) == "" {
				return fmt.Errorf("请选择服务和工具")
			}
			return nil
		}},
		{Kind: "agent.default", Name: "获取项目默认代理", Runtime: "read", Outputs: []nm.Field{agent}},
		{Kind: "agent.profile", Name: "读取代理配置", Runtime: "read", Outputs: []nm.Field{agent}, Validate: func(config nm.Values) error {
			if nm.Text(config["profileId"]) == "" {
				return fmt.Errorf("请选择代理配置")
			}
			return nil
		}},
	}
	for i := range nodes {
		n := &nodes[i]
		n.Group = cmp.Or(n.Group, "代理和工具")
		n.Style = "action"
		n.Editor = n.Kind
	}
	return nm.Module{
		Schema: Schema, ID: ID, Name: "Agent", Icon: "robot", Version: "1.0.0", Description: "配置和调用外部代理，管理供应商、会话、MCP 服务和技能。",
		Pages: []nm.Page{{Path: "agent-calls", Name: "Agent 调用", Icon: "robot"}, {Path: "agents", Name: "代理中心", Icon: "robot"}, {Path: "suppliers", Name: "供应商", Icon: "layers"}},
		Nodes: nodes, Help: help,
		Types: []nm.TypeDef{
			{ID: "agent.limit", Name: "额度不足时", Kind: "enum", Base: "text", Members: []nm.Member{
				{ID: "fail", Name: "走失败出口", Value: "fail"}, {ID: "wait", Name: "等到重置时间", Value: "wait"}, {ID: "ask", Name: "询问用户", Value: "ask"},
			}},
			{ID: "provider", Name: "代理类型", Kind: "enum", Base: "text", Members: []nm.Member{
				{ID: "codex", Name: "Codex", Value: "codex"}, {ID: "claude", Name: "Claude Code", Value: "claude"}, {ID: "gemini", Name: "Gemini CLI", Value: "gemini"}, {ID: "opencode", Name: "OpenCode", Value: "opencode"}, {ID: "api", Name: "内置代理", Value: "api", Hidden: true},
			}},
			{ID: "agent", Name: "代理", Kind: "struct", Fields: []nm.Field{
				{ID: "provider", Name: "代理类型", Type: "enum:provider"}, {ID: "model", Name: "模型", Type: "text"},
				{ID: "instructions", Name: "常用指令", Type: "text"}, {ID: "mcpIds", Name: "MCP 服务", Type: "text[]"}, {ID: "skillIds", Name: "技能", Type: "text[]"},
			}},
		},
	}
}

func replyPorts(config nm.Values, runtimeReference func(string) string) ([]nm.Field, []nm.Field, error) {
	args := nm.Decode[[]nm.Field](config["args"])
	outputs := nm.Decode[[]nm.Field](config["outputs"])
	for i, f := range outputs {
		if ref := runtimeReference(f.Type); ref != "" {
			return args, outputs[:i], fmt.Errorf("回复字段不能生成%s，请使用已有的%s输出", ref, ref)
		}
	}
	name := "回复正文"
	if len(outputs) > 0 {
		name = "结果 JSON"
	}
	return args, append(outputs, nm.Field{ID: "raw", Name: name, Type: "text"}), nil
}

func toolPorts(config nm.Values, runtimeReference func(string) string) ([]nm.Field, []nm.Field, error) {
	in, _ := config["inputSchema"].(nm.Values)
	properties, _ := in["properties"].(nm.Values)
	required := nm.Decode[[]string](in["required"])
	bindings := nm.Decode[map[string]string](config["inputTypes"])
	var inputs []nm.Field
	for _, key := range slices.Sorted(maps.Keys(properties)) {
		prop, _ := properties[key].(nm.Values)
		name := cmp.Or(nm.Text(prop["title"]), key)
		typ := cmp.Or(bindings[key], toolType(prop))
		if typ == "text" && prop["type"] != "string" {
			name += "（JSON）"
		}
		inputs = append(inputs, nm.Field{ID: key, Name: name, Type: typ, Required: slices.Contains(required, key)})
	}
	out, _ := config["outputSchema"].(nm.Values)
	outputType := cmp.Or(nm.Text(config["outputType"]), toolType(out))
	if ref := runtimeReference(outputType); ref != "" {
		return inputs, nil, fmt.Errorf("工具返回值不能生成%s", ref)
	}
	return inputs, []nm.Field{{ID: "value", Name: "值", Type: outputType}, {ID: "raw", Name: "原始结果", Type: "text"}}, nil
}

func toolType(schema nm.Values) string {
	switch schema["type"] {
	case "integer":
		return "int"
	case "number":
		return "decimal"
	case "boolean":
		return "bool"
	case "array":
		elem, _ := schema["items"].(nm.Values)
		typ := toolType(elem)
		if elem["type"] == "string" || typ != "text" {
			return typ + "[]"
		}
	}
	return "text"
}
