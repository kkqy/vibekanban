package blueprint

import (
	"encoding/json"
	"fmt"
	"slices"
)

func arrays(n Node, in Values) (any, error) {
	out := []any{}
	if n.Kind == "array.make" || n.Kind == "array.merge" {
		for i := range Decode[int](n.Config["count"]) {
			v, ok := in[fmt.Sprintf("item%d", i)]
			if !ok {
				continue
			}
			if n.Kind == "array.merge" {
				out = append(out, v.([]any)...)
			} else {
				out = append(out, v)
			}
		}
		return out, nil
	}
	items, ok := in["items"].([]any)
	if !ok {
		return nil, fmt.Errorf("未提供数组")
	}
	path := n.Path()
	switch n.Kind {
	case "array.count":
		return float64(len(items)), nil
	case "array.slice":
		a, b, err := bounds(in, len(items))
		if err != nil {
			return nil, err
		}
		return items[a:b], nil
	case "array.at", "array.removeAt":
		i, ok := in["index"].(float64)
		if !ok || i < 0 || i >= float64(len(items)) {
			return nil, fmt.Errorf("下标 %v 超出数组范围", in["index"])
		}
		if n.Kind == "array.at" {
			return items[int(i)], nil
		}
		return slices.Delete(slices.Clone(items), int(i), int(i)+1), nil
	case "array.append":
		if in["value"] == nil {
			return nil, fmt.Errorf("未提供要追加的元素")
		}
		return append(slices.Clone(items), in["value"]), nil
	case "array.remove", "array.contains":
		if in["value"] == nil {
			return nil, fmt.Errorf("未提供比较值")
		}
		equal := func(v any) bool { return matches("eq", ReadPath(v, path), in["value"]) }
		if n.Kind == "array.contains" {
			return slices.ContainsFunc(items, equal), nil
		}
		return slices.DeleteFunc(slices.Clone(items), equal), nil
	case "array.project":
		for i, v := range items {
			value := ReadPath(v, path)
			if value == nil {
				return nil, fmt.Errorf("第 %d 项未提供指定属性", i+1)
			}
			out = append(out, value)
		}
		return out, nil
	case "array.sort":
		sorted := slices.Clone(items)
		slices.SortStableFunc(sorted, func(a, b any) int {
			x, y := ReadPath(a, path), ReadPath(b, path)
			if x == nil && y != nil {
				return 1
			}
			if y == nil && x != nil {
				return -1
			}
			if n.Config["descending"] == true {
				return compare(y, x)
			}
			return compare(x, y)
		})
		return sorted, nil
	case "array.unique", "array.diff", "array.intersect":
		// 同类型的值按完整 JSON 比较，文本与数值、空数组与空文本各自独立。
		key := func(v any) string { raw, _ := json.Marshal(ReadPath(v, path)); return string(raw) }
		seen := map[string]bool{}
		if n.Kind != "array.unique" {
			other, ok := in["other"].([]any)
			if !ok {
				return nil, fmt.Errorf("未提供对照数组")
			}
			for _, x := range other {
				seen[key(x)] = true
			}
		}
		for _, x := range items {
			k := key(x)
			if seen[k] == (n.Kind == "array.intersect") {
				out = append(out, x)
			}
			if n.Kind == "array.unique" {
				seen[k] = true
			}
		}
		return out, nil
	}
	conditions := Decode[[]Condition](n.Config["conditions"])
	for i, v := range items {
		match, err := n.condition(in, v, conditions)
		if err != nil {
			return nil, err
		}
		if !match {
			continue
		}
		switch n.Kind {
		case "array.findIndex":
			return float64(i), nil
		case "array.find":
			return v, nil
		case "array.filter":
			out = append(out, v)
		}
	}
	switch n.Kind {
	case "array.findIndex":
		return float64(-1), nil
	case "array.find":
		return nil, nil
	}
	return out, nil
}
