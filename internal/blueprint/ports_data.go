package blueprint

import (
	"fmt"
	"slices"
)

func (p *portBuilder) object(g Graph, c Catalog) error {
	n := p.node
	typ := n.Str("type")
	switch n.Kind {
	case "convert":
		if c.HasSession(typ) || c.HasSession(n.Str("of")) {
			return fmt.Errorf("会话只能通过连线传递，请使用「获取会话代理」读取代理")
		}
		p.input("value", "输入", n.Str("of"))
		p.value(typ)
	case "constant":
		p.Category = "constant"
		p.value(typ)
	case "variable.get", "variable.set":
		write := n.Kind == "variable.set"
		if write {
			p.standardAction()
		} else {
			p.Category = "variable"
		}
		v, ok := g.Variable(n.Str("variableId"))
		if !ok {
			return fmt.Errorf("请选择本图变量")
		}
		p.Name = "读取" + v.Name
		if write {
			path := n.Path()
			typ, err := c.FieldType(v.Type, path, true)
			if err != nil {
				return err
			}
			p.Name = "设置" + v.Name
			part := v.Type
			for _, key := range path {
				def, _ := c.Type(part)
				for _, f := range def.Fields {
					if f.ID == key {
						p.Name += "." + f.Name
						part = f.Type
						break
					}
				}
			}
			p.input("value", "新值", typ)
		}
		p.value(v.Type)
	case "field":
		of := n.Str("of")
		p.input("value", "对象", of)
		path := n.Path()
		t, err := c.FieldType(of, path, false)
		if err != nil || len(path) == 0 {
			return fmt.Errorf("请选择读取的属性")
		}
		p.value(t)
	case "struct.make":
		def, ok := c.Type(typ)
		if !ok || def.Kind != "struct" || typ == "document" {
			return fmt.Errorf("请选择结构体")
		}
		for _, f := range def.Fields {
			p.input(f.ID, f.Name, f.Type)
		}
		p.value(typ)
	}
	return nil
}

func (p *portBuilder) repeatedInputs(inType, outType string) error {
	count := Decode[int](p.node.Config["count"])
	if count < 1 {
		return fmt.Errorf("至少需要一个输入")
	}
	if p.Kind == "text.concat" {
		p.inputDefault("separator", "分隔符", "text", "")
	}
	for i := range count {
		p.input(fmt.Sprintf("item%d", i), fmt.Sprintf("输入 %d", i+1), inType)
	}
	p.value(outType)
	return nil
}

func (p *portBuilder) array(c Catalog) error {
	n := p.node
	item := n.Str("itemType")
	switch n.Kind {
	case "array.make":
		return p.repeatedInputs(item, item+"[]")
	case "array.merge":
		return p.repeatedInputs(item+"[]", item+"[]")
	}
	p.input("items", "数组", item+"[]")
	path := n.Path()
	t, err := c.FieldType(item, path, false)
	if err != nil {
		return err
	}
	result := item + "[]"
	switch n.Kind {
	case "array.count":
		result = "int"
	case "array.at":
		p.inputDefault("index", "下标", "int", float64(0))
		result = item
	case "array.filter", "array.find":
		if conditions := Decode[[]Condition](n.Config["conditions"]); len(conditions) > 0 {
			if err := p.conditionPins(c, conditions); err != nil {
				return err
			}
		} else {
			p.input("value", "等于", t)
		}
		if n.Kind == "array.find" {
			result = item
			if n.Str("result") == "index" {
				result = "int"
			}
		}
	case "array.append":
		p.input("value", "元素", item)
	case "array.remove":
		if n.Str("by") == "index" {
			p.inputDefault("index", "下标", "int", float64(0))
		} else {
			p.input("value", "移除值", t)
		}
	case "array.contains":
		p.input("value", "查找值", t)
		result = "bool"
	case "array.sort":
		def, _ := c.Type(t)
		if !slices.Contains([]string{"text", "int", "decimal", "bool"}, t) && def.Kind != "enum" {
			return fmt.Errorf("请选择可排序的字段")
		}
	case "array.slice":
		p.inputDefault("start", "起始下标", "int", float64(0))
		p.input("length", "长度", "int")
	case "array.project":
		if len(path) == 0 {
			return fmt.Errorf("请选择要提取的属性")
		}
		result = t + "[]"
	case "array.diff", "array.intersect":
		p.input("other", "对照数组", item+"[]")
	}
	p.value(result)
	return nil
}
