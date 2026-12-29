package blueprint

import (
	"cmp"
	"fmt"
	"strings"
)

func (p *portBuilder) conditionPins(c Catalog, conditions []Condition) error {
	if len(conditions) == 0 {
		return fmt.Errorf("请至少添加一个条件")
	}
	n := p.node
	item := n.Str("itemType")
	for i, test := range conditions {
		origin := item
		if n.Kind == "branch" {
			origin = test.Type
			p.input(test.ID+".left", fmt.Sprintf("条件 %d 左值", i+1), origin)
		}
		t, e := c.FieldType(origin, test.Path, false)
		if e != nil {
			return e
		}
		if test.ID == "" || !validComparison(t, test.Op) {
			return fmt.Errorf("请检查第 %d 个条件的字段及比较方式", i+1)
		}
		p.input(test.ID+".right", fmt.Sprintf("条件 %d 比较值", i+1), t)
	}
	return nil
}

func (p *portBuilder) control(c Catalog) error {
	n := p.node
	typ := n.Str("type")
	switch n.Kind {
	case "equals", "compare.ne", "compare.lt", "compare.le", "compare.gt", "compare.ge", "and", "or":
		if n.Kind == "and" || n.Kind == "or" {
			typ = "bool"
		}
		if op, ok := strings.CutPrefix(n.Kind, "compare."); ok && !validComparison(typ, op) {
			return fmt.Errorf("请选择文本、整数或小数")
		}
		p.input("left", "左值", typ)
		p.input("right", "右值", typ)
		p.value("bool")
	case "not":
		p.input("value", "输入", "bool")
		p.value("bool")
	case "provided", "empty":
		if n.Kind == "empty" && typ != "text" && !strings.HasSuffix(typ, "[]") {
			return fmt.Errorf("请选择文本或数组")
		}
		p.input("value", "输入", typ)
		p.value("bool")
	case "select":
		p.input("condition", "条件", "bool")
		p.input("yes", "为真时", typ)
		p.input("no", "为假时", typ)
		p.value(typ)
	case "coalesce":
		return p.repeatedInputs(typ, typ)
	case "pick", "switch":
		actionNode := n.Kind == "switch"
		if actionNode {
			p.action()
			p.failure = "失败"
		}
		p.input("key", "匹配值", n.Str("keyType"))
		cases, err := n.Cases(c)
		if err != nil {
			return err
		}
		for _, m := range cases {
			if actionNode {
				p.exec("out", "case."+m.ID, m.Name)
			} else {
				p.input("case."+m.ID, m.Name, typ)
			}
		}
		if actionNode {
			p.exec("out", "other", "其他")
		} else {
			p.input("other", "其他", typ)
			p.value(typ)
		}
	case "branch.bool", "branch":
		p.action()
		p.failure = "失败"
		if n.Kind == "branch.bool" {
			p.input("condition", "条件", "bool")
		} else if err := p.conditionPins(c, Decode[[]Condition](n.Config["conditions"])); err != nil {
			return err
		}
		p.exec("out", "yes", "真")
		p.exec("out", "no", "假")
	case "fork":
		p.action()
		labels := Decode[[]string](n.Config["outputs"])
		if len(labels) < 2 {
			return fmt.Errorf("并发至少需要两条分支")
		}
		names := Decode[map[string]string](n.Config["names"])
		for i, id := range labels {
			p.exec("out", id, cmp.Or(names[id], fmt.Sprintf("分支 %d", i+1)))
		}
	case "join":
		p.Category = "action"
		count := Decode[int](n.Config["count"])
		if count < 1 {
			return fmt.Errorf("请输入汇合路数")
		}
		for i := range count {
			p.exec("in", fmt.Sprintf("in%d", i), fmt.Sprintf("输入 %d", i+1))
		}
		p.exec("out", "next", "继续")
	case "while", "for":
		p.action()
		p.failure = "失败"
		if n.Kind == "while" {
			p.input("condition", "继续条件", "bool")
		} else {
			p.inputDefault("start", "起始值", "int", float64(0))
			p.input("end", "结束值（含）", "int")
			p.inputDefault("step", "步长", "int", float64(1))
		}
		p.exec("out", "body", "循环体")
		p.exec("out", "done", "循环结束")
		p.output("index", "当前序号", "int")
	case "break", "continue":
		p.action()
	case "delay", "wait":
		p.standardAction()
		if n.Kind == "wait" {
			p.input("condition", "条件", "bool")
			p.inputDefault("interval", "检查间隔（秒）", "decimal", float64(1))
		} else {
			p.inputDefault("seconds", "延时（秒）", "decimal", float64(1))
		}
	case "once":
		p.action()
		p.exec("in", "reset", "重置")
		p.exec("out", "next", "首次执行")
		p.exec("out", "skipped", "已执行")
		p.exec("out", "reset", "已重置")
	case "gate":
		p.action()
		p.exec("in", "open", "打开")
		p.exec("in", "close", "关闭")
		p.exec("in", "toggle", "切换")
		p.exec("out", "next", "放行")
		p.exec("out", "closed", "未放行")
		p.exec("out", "changed", "已设置")
		p.output("open", "已打开", "bool")
	case "end":
		p.action()
		p.inputDefault("reason", "结束原因", "text", "")
	case "foreach":
		item := n.Str("itemType")
		p.action()
		p.failure = "失败"
		p.input("items", "数组", item+"[]")
		p.exec("out", "body", "逐项执行")
		p.exec("out", "done", "遍历完成")
		p.output("item", "当前项", item)
		p.output("index", "下标", "int")
	}
	return nil
}
