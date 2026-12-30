package blueprint

import (
	"fmt"
	"strings"
)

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
