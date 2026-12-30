package blueprint

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

func (p *portBuilder) agent(c Catalog) error {
	n := p.node
	switch n.Kind {
	case "agent.default", "agent.profile":
		p.value("agent")
	case "session.agent":
		p.input("session", "会话", "session").Required = true
		p.value("agent")
	case "agent.call", "session.continue":
		p.standardAction()
		if n.Kind == "agent.call" {
			p.inputDefault("agent", "代理", "agent", Values{"resolve": "projectAgent"}).Required = true
			p.input("model", "模型", "text").Advanced = true
		} else {
			p.input("session", "会话", "session").Required = true
		}
		p.input("prompt", "提示词", "text")
		if n.Kind == "agent.call" {
			p.input("mcpIds", "MCP 服务", "text[]").Advanced = true
			p.input("skillIds", "技能", "text[]").Advanced = true
			p.input("directory", "工作目录", "text").Advanced = true
		}
		p.input("timeout", "超时秒数", "int").Advanced = true
		for _, f := range n.Fields("args") {
			p.param(f)
		}
		p.output("session", "会话", "session")
		outputs := n.Fields("outputs")
		for _, f := range outputs {
			if ref := c.runtimeReference(f.Type); ref != "" {
				return fmt.Errorf("回复字段不能生成%s，请使用已有的%s输出", ref, ref)
			}
			p.output(f.ID, f.Name, f.Type)
		}
		if len(outputs) == 0 {
			p.output("raw", "回复正文", "text")
		} else {
			p.output("raw", "结果 JSON", "text")
		}
	case "mcp.call":
		p.standardAction()
		in, _ := n.Config["inputSchema"].(Values)
		properties, _ := in["properties"].(Values)
		required := Decode[[]string](in["required"])
		bindings := Decode[map[string]string](n.Config["inputTypes"])
		for _, key := range slices.Sorted(maps.Keys(properties)) {
			prop, _ := properties[key].(Values)
			name := cmp.Or(Text(prop["title"]), key)
			typ := cmp.Or(bindings[key], toolType(prop))
			if typ == "text" && prop["type"] != "string" {
				name += "（JSON）"
			}
			p.input(key, name, typ).Required = slices.Contains(required, key)
		}
		out, _ := n.Config["outputSchema"].(Values)
		outputType := cmp.Or(n.Str("outputType"), toolType(out))
		if ref := c.runtimeReference(outputType); ref != "" {
			return fmt.Errorf("工具返回值不能生成%s", ref)
		}
		p.value(outputType)
		p.output("raw", "原始结果", "text")
	}
	return nil
}

func toolType(schema Values) string {
	switch schema["type"] {
	case "integer":
		return "int"
	case "number":
		return "decimal"
	case "boolean":
		return "bool"
	case "array":
		elem, _ := schema["items"].(Values)
		typ := toolType(elem)
		if elem["type"] == "string" || typ != "text" {
			return typ + "[]"
		}
	}
	return "text"
}

func (p *portBuilder) interaction() error {
	n := p.node
	typ := n.Str("type")
	item := n.Str("itemType")
	switch n.Kind {
	case "ui.confirm", "ui.buttons", "debug.break":
		p.action()
		p.inputDefault("prompt", "提示语", "text", "")
		if n.Kind == "debug.break" {
			p.exec("out", "next", "继续")
			p.input("value", "观察值", typ)
			break
		}
		if n.Kind == "ui.confirm" {
			p.exec("out", "confirm", "确认")
			p.exec("out", "reject", "拒绝")
			p.output("confirmed", "已确认", "bool")
		} else {
			buttons := Decode[[]Member](n.Config["buttons"])
			if len(buttons) == 0 {
				return fmt.Errorf("请添加按钮")
			}
			for _, btn := range buttons {
				if btn.ID == "" || strings.TrimSpace(btn.Name) == "" {
					return fmt.Errorf("请填写按钮名称")
				}
				p.exec("out", "button."+btn.ID, btn.Name)
			}
			p.output("selected", "所选按钮", "text")
		}
		p.exec("out", "cancel", "取消")
	case "ui.diff.text", "ui.diff.patch":
		p.standardAction()
		p.inputDefault("title", "标题", "text", "变更对比")
		if n.Kind == "ui.diff.patch" {
			p.input("diff", "差异", "text")
		} else {
			p.inputDefault("before", "修改前", "text", "")
			p.inputDefault("after", "修改后", "text", "")
		}
	case "debug.log":
		p.standardAction()
		p.inputDefault("label", "标题", "text", "")
		p.input("value", "数据", typ)
		p.output("value", "数据", typ)
	case "debug.error":
		p.action()
		p.inputDefault("message", "错误信息", "text", "主动报错")
	case "ui.show":
		p.standardAction()
		p.inputDefault("text", "内容", "text", "")
	case "ui.input", "ui.choose.single", "ui.choose.multiple":
		p.standardAction()
		p.exec("out", "cancel", "取消")
		p.inputDefault("prompt", "提示语", "text", "")
		if n.Kind == "ui.input" {
			for _, f := range n.Fields("fields") {
				p.output(f.ID, f.Name, f.Type)
			}
		} else {
			p.input("items", "候选项", item+"[]").Required = true
			if n.Kind == "ui.choose.multiple" {
				item += "[]"
			}
			p.output("selected", "所选内容", item)
		}
	}
	return nil
}
