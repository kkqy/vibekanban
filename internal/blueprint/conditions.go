package blueprint

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Cases 同时生成 Switch 的执行出口和多路选择的数据输入。枚举按成员 ID 连线。
func (n Node) Cases(c Catalog) ([]Member, error) {
	t := n.Str("keyType")
	if def, ok := c.Type(t); ok && def.Kind == "enum" {
		return def.Members, nil
	}
	if t != "text" && t != "int" {
		return nil, fmt.Errorf("分支依据需要是文本、整数或枚举")
	}
	cases := Decode[[]Member](n.Config["cases"])
	if len(cases) == 0 {
		return nil, fmt.Errorf("请添加分支")
	}
	used := map[any]bool{}
	for _, m := range cases {
		if m.ID == "" || strings.TrimSpace(m.Name) == "" || c.Check(t, m.Value) != nil || used[m.Value] {
			return nil, fmt.Errorf("请检查分支名称、类型和重复匹配值")
		}
		used[m.Value] = true
	}
	return cases, nil
}

func (n Node) Choice(c Catalog, v any) string {
	cases, _ := n.Cases(c)
	for _, m := range cases {
		if reflect.DeepEqual(m.Value, v) {
			return "case." + m.ID
		}
	}
	return "other"
}

type Condition struct {
	ID   string   `json:"id"`
	Type string   `json:"type"`
	Path []string `json:"path"`
	Op   string   `json:"op"`
}

func validComparison(typ, op string) bool {
	switch op {
	case "eq", "ne":
		return true
	case "lt", "le", "gt", "ge":
		return slices.Contains([]string{"int", "decimal", "text"}, typ)
	case "contains", "starts", "ends":
		return typ == "text"
	}
	return false
}

func compare(a, b any) int {
	switch v := a.(type) {
	case float64:
		w, _ := b.(float64)
		return cmp.Compare(v, w)
	case bool:
		if a == b {
			return 0
		}
		if v {
			return 1
		}
		return -1
	}
	return strings.Compare(Text(a), Text(b))
}

func matches(op string, a, b any) bool {
	if a == nil || b == nil {
		return false
	}
	switch op {
	case "eq":
		return reflect.DeepEqual(a, b)
	case "ne":
		return !reflect.DeepEqual(a, b)
	case "lt":
		return compare(a, b) < 0
	case "le":
		return compare(a, b) <= 0
	case "gt":
		return compare(a, b) > 0
	case "ge":
		return compare(a, b) >= 0
	case "contains":
		return strings.Contains(Text(a), Text(b))
	case "starts":
		return strings.HasPrefix(Text(a), Text(b))
	case "ends":
		return strings.HasSuffix(Text(a), Text(b))
	}
	return false
}

// 判断和筛选共用同一组条件。筛选的左值来自当前元素，判断的左值来自对应输入。
func (n Node) condition(in Values, item any, conditions []Condition) (bool, error) {
	one := n.Str("logic") == "any"
	for i, c := range conditions {
		x := item
		if n.Kind == "branch" {
			x = in[c.ID+".left"]
		}
		y := in[c.ID+".right"]
		if x == nil || y == nil {
			return false, fmt.Errorf("第 %d 个条件缺少输入", i+1)
		}
		if matches(c.Op, ReadPath(x, c.Path), y) == one {
			return one, nil
		}
	}
	return !one, nil
}

func (n Node) Decide(in Values) (bool, error) {
	if conditions := Decode[[]Condition](n.Config["conditions"]); len(conditions) > 0 {
		return n.condition(in, nil, conditions)
	}
	v, ok := in["condition"].(bool)
	if !ok {
		return false, fmt.Errorf("未提供判断条件")
	}
	return v, nil
}
