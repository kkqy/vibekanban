package blueprint

import "fmt"

func (p *portBuilder) number() error {
	n := p.node
	switch n.Kind {
	case "math.round", "math.floor", "math.ceil", "math.trunc":
		p.input("value", "数值", "decimal").Required = true
		p.value("int")
		return nil
	}
	typ := n.Str("type")
	if !hasOption(numberTypes, typ) {
		return fmt.Errorf("请选择数值类型")
	}
	switch n.Kind {
	case "between", "random":
		if n.Kind == "between" {
			p.input("value", "输入", typ).Required = true
		}
		p.inputDefault("min", "下限", typ, float64(0)).Required = true
		p.inputDefault("max", "上限", typ, float64(100)).Required = true
		if n.Kind == "between" {
			typ = "bool"
		}
	case "math.abs":
		p.input("value", "数值", typ).Required = true
	case "math.pow":
		p.input("left", "底数", typ).Required = true
		p.input("right", "指数", typ).Required = true
	case "math.div", "math.mod":
		p.input("left", "被除数", typ).Required = true
		p.input("right", "除数", typ).Required = true
	default:
		p.input("left", "左值", typ).Required = true
		p.input("right", "右值", typ).Required = true
	}
	p.value(typ)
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
		p.input("items", "文本数组", "text[]").Required = true
		p.inputDefault("separator", "分隔符", "text", "\n")
		p.value("text")
	default:
		p.input("text", "文本", "text").Required = true
		switch n.Kind {
		case "text.trim":
			p.value("text")
		case "text.split":
			p.inputDefault("separator", "分隔符", "text", "\n")
			p.value("text[]")
		case "text.contains":
			p.input("part", "查找内容", "text").Required = true
			p.value("bool")
		case "text.starts":
			p.input("part", "前缀", "text").Required = true
			p.value("bool")
		case "text.ends":
			p.input("part", "后缀", "text").Required = true
			p.value("bool")
		case "text.replace":
			p.input("old", "查找内容", "text").Required = true
			p.inputDefault("new", "替换为", "text", "")
			p.value("text")
		case "text.slice":
			p.inputDefault("start", "起始下标", "int", float64(0)).Required = true
			p.input("length", "长度", "int")
			p.value("text")
		case "text.length":
			p.value("int")
		case "text.match":
			p.input("pattern", "正则表达式", "text").Required = true
			p.value("text[]")
		}
	}
	return nil
}

func (p *portBuilder) time() {
	switch p.Kind {
	case "time.now":
		p.value("text")
	case "time.format":
		p.input("time", "时间", "text").Required = true
		p.inputDefault("layout", "时间格式", "text", "2006-01-02 15:04:05")
		p.value("text")
	case "time.add":
		p.input("time", "时间", "text").Required = true
		p.input("seconds", "增减秒数", "decimal").Required = true
		p.value("text")
	case "time.diff":
		p.input("time", "开始时间", "text").Required = true
		p.input("end", "结束时间", "text").Required = true
		p.value("decimal")
	}
}
