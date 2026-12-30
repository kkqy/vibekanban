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
		if c.HasArtifact(typ) || c.HasArtifact(n.Str("of")) {
			return fmt.Errorf("产物只能通过连线传递，请使用「发布文件」生成产物")
		}
		p.input("value", "输入", n.Str("of")).Required = true
		p.value(typ)
	case "constant":
		p.Category = "constant"
		p.value(typ)
	case "variable.get", "variable.set", "variable.getField", "variable.setField":
		write := n.Kind == "variable.set" || n.Kind == "variable.setField"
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
			p.Name = "设置" + v.Name
		}
		valueType := v.Type
		if n.Kind == "variable.getField" || n.Kind == "variable.setField" {
			path := n.Path()
			if len(path) == 0 {
				return fmt.Errorf("请选择变量属性")
			}
			for _, key := range path {
				field, err := c.field(valueType, key, write)
				if err != nil {
					return err
				}
				p.Name += "." + field.Name
				valueType = field.Type
			}
		} else if _, hasPath := n.Config["path"]; hasPath {
			return fmt.Errorf("读写属性请使用变量属性节点")
		}
		if write {
			p.input("value", "新值", valueType)
			p.value(v.Type)
		} else {
			p.value(valueType)
		}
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
		if !ok || def.Kind != "struct" || def.ID == "task" || def.ID == "document" || def.ID == "artifact" {
			return fmt.Errorf("请选择结构体")
		}
		for _, f := range def.Fields {
			p.input(f.ID, f.Name, f.Type).Required = true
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
	p.input("items", "数组", item+"[]").Required = true
	var path []string
	t := item
	switch n.Kind {
	case "array.filter", "array.find", "array.findIndex", "array.remove", "array.contains",
		"array.unique", "array.diff", "array.intersect", "array.sort", "array.project":
		path = n.Path()
		var err error
		t, err = c.FieldType(item, path, false)
		if err != nil {
			return err
		}
	}
	result := item + "[]"
	switch n.Kind {
	case "array.count":
		result = "int"
	case "array.at":
		p.inputDefault("index", "下标", "int", float64(0)).Required = true
		result = item
	case "array.filter", "array.find", "array.findIndex":
		if !validComparison(t, n.Str("op")) {
			return fmt.Errorf("请选择与字段类型匹配的比较方式")
		}
		p.input("value", "比较值", t).Required = true
		if n.Kind == "array.find" {
			result = item
		} else if n.Kind == "array.findIndex" {
			result = "int"
		}
	case "array.append":
		p.input("value", "元素", item).Required = true
	case "array.remove":
		p.input("value", "移除值", t).Required = true
	case "array.removeAt":
		p.inputDefault("index", "下标", "int", float64(0)).Required = true
	case "array.contains":
		p.input("value", "查找值", t).Required = true
		result = "bool"
	case "array.sort":
		def, _ := c.Type(t)
		if !slices.Contains([]string{"text", "int", "decimal", "bool"}, t) && def.Kind != "enum" {
			return fmt.Errorf("请选择可排序的字段")
		}
	case "array.slice":
		p.inputDefault("start", "起始下标", "int", float64(0)).Required = true
		p.input("length", "长度", "int")
	case "array.project":
		if len(path) == 0 {
			return fmt.Errorf("请选择要提取的属性")
		}
		result = t + "[]"
	case "array.diff", "array.intersect":
		p.input("other", "对照数组", item+"[]").Required = true
	}
	p.value(result)
	return nil
}
