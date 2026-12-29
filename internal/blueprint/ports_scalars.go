package blueprint

import "fmt"

func (p *portBuilder) number() error {
	n := p.node
	typ := n.Str("type")
	if !hasOption(numberTypes, typ) {
		return fmt.Errorf("请选择数值类型")
	}
	if n.Kind == "math" {
		op := n.Str("op")
		if hasOption(unaryOps, op) {
			p.input("left", "数值", typ)
		} else {
			p.input("left", "左值", typ)
			if !hasOption(binaryOps, op) {
				return fmt.Errorf("请检查算术运算类型")
			}
			p.input("right", "右值", typ)
		}
		p.value(typ)
		return nil
	}
	if n.Kind == "between" {
		p.input("value", "输入", typ)
		p.value("bool")
	} else {
		p.value(typ)
	}
	p.inputDefault("min", "下限", typ, float64(0))
	p.inputDefault("max", "上限", typ, float64(100))
	return nil
}

func (p *portBuilder) text() error {
	n := p.node
	switch n.Kind {
	case "text.concat":
		return p.repeatedInputs("text", "text")
	case "text.format":
		for _, f := range n.Fields("args") {
			p.param(f)
		}
		p.value("text")
	case "text.join":
		p.input("items", "文本数组", "text[]")
		p.inputDefault("separator", "分隔符", "text", "\n")
		p.value("text")
	default:
		p.input("text", "文本", "text")
		switch n.Kind {
		case "text.trim":
			p.value("text")
		case "text.split":
			p.inputDefault("separator", "分隔符", "text", "\n")
			p.value("text[]")
		case "text.contains":
			p.input("part", "查找内容", "text")
			p.value("bool")
		case "text.replace":
			p.input("old", "查找内容", "text")
			p.inputDefault("new", "替换为", "text", "")
			p.value("text")
		case "text.slice":
			p.inputDefault("start", "起始下标", "int", float64(0))
			p.input("length", "长度", "int")
			p.value("text")
		case "text.length":
			p.value("int")
		case "text.match":
			p.input("pattern", "正则表达式", "text")
			p.value("text[]")
		}
	}
	return nil
}

func (p *portBuilder) time() {
	if p.Kind == "time.now" {
		p.value("text")
		return
	}
	p.input("time", "时间", "text")
	switch p.Kind {
	case "time.format":
		p.inputDefault("layout", "时间格式", "text", "2006-01-02 15:04:05")
		p.value("text")
	case "time.add":
		p.input("seconds", "增减秒数", "decimal")
		p.value("text")
	case "time.diff":
		p.input("end", "结束时间", "text")
		p.value("decimal")
	}
}
