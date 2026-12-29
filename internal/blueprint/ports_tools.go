package blueprint

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

func (p *portBuilder) agent(g Graph, c Catalog) error {
	n := p.node
	switch n.Kind {
	case "agent.default", "agent.profile":
		p.value("agent")
	case "session.agent":
		p.input("session", "会话", "session")
		p.value("agent")
	case "agent.call", "session.continue":
		p.standardAction()
		if n.Kind == "agent.call" {
			p.inputDefault("agent", "代理", "agent", Values{"resolve": "projectAgent"})
			p.input("model", "模型", "text")
		} else {
			p.input("session", "会话", "session")
		}
		p.input("prompt", "提示词", "text")
		if n.Kind == "agent.call" {
			p.input("mcpIds", "MCP 服务", "text[]")
			p.input("skillIds", "技能", "text[]")
			p.input("directory", "工作目录", "text")
			// 旧版本的文本引脚从未产生会话。只保留已被旧图引用的端点，历史版本仍可编译。
			legacy := Endpoint{n.ID, "sessionId"}
			_, oldInput := n.Inputs["sessionId"]
			oldOutput := false
			for _, edge := range g.Edges {
				oldInput = oldInput || edge.To == legacy
				oldOutput = oldOutput || edge.From == legacy
			}
			for _, group := range g.Composites {
				for _, port := range group.Ports {
					if slices.Contains(port.Targets, legacy) {
						oldInput = oldInput || port.Direction == "in"
						oldOutput = oldOutput || port.Direction == "out"
					}
				}
			}
			if oldInput {
				p.input("sessionId", "旧会话标识", "text")
			}
			if oldOutput {
				p.output("sessionId", "旧会话标识", "text")
			}
		}
		p.input("timeout", "超时秒数", "int")
		for _, f := range n.Fields("args") {
			p.param(f)
		}
		p.output("session", "会话", "session")
		for _, f := range n.Fields("outputs") {
			if c.HasSession(f.Type) {
				return fmt.Errorf("请使用节点的会话输出，回复字段不能生成会话")
			}
			p.output(f.ID, f.Name, f.Type)
		}
		p.output("raw", "原始回复", "text")
	case "mcp.call":
		p.standardAction()
		in, _ := n.Config["inputSchema"].(Values)
		properties, _ := in["properties"].(Values)
		bindings := Decode[map[string]string](n.Config["inputTypes"])
		for _, key := range slices.Sorted(maps.Keys(properties)) {
			prop, _ := properties[key].(Values)
			name := cmp.Or(Text(prop["title"]), key)
			typ := cmp.Or(bindings[key], toolType(prop))
			if typ == "text" && prop["type"] != "string" {
				name += "（JSON）"
			}
			p.input(key, name, typ)
		}
		out, _ := n.Config["outputSchema"].(Values)
		outputType := cmp.Or(n.Str("outputType"), toolType(out))
		if c.HasSession(outputType) {
			return fmt.Errorf("工具返回值不能生成会话")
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
	case "ui.diff":
		p.standardAction()
		p.inputDefault("title", "标题", "text", "变更对比")
		if n.Str("mode") == "patch" {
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
	case "ui.input", "ui.choose":
		p.standardAction()
		p.exec("out", "cancel", "取消")
		p.inputDefault("prompt", "提示语", "text", "")
		if n.Kind == "ui.input" {
			for _, f := range n.Fields("fields") {
				p.output(f.ID, f.Name, f.Type)
			}
		} else {
			p.input("items", "候选项", item+"[]")
			if n.Config["multiple"] == true {
				item += "[]"
			}
			p.output("selected", "所选内容", item)
		}
	}
	return nil
}
