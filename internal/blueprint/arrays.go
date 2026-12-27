package blueprint

import (
	"encoding/json"
	"fmt"
	"reflect"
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
	case "array.at", "array.remove":
		if n.Kind == "array.remove" && n.Str("by") != "index" {
			break
		}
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
	if len(conditions) == 0 && in["value"] == nil {
		return nil, fmt.Errorf("未提供比较值")
	}
	for i, v := range items {
		match := reflect.DeepEqual(ReadPath(v, path), in["value"])
		if len(conditions) > 0 {
			var err error
			match, err = n.condition(in, v, conditions)
			if err != nil {
				return nil, err
			}
		}
		if match {
			switch n.Kind {
			case "array.contains":
				return true, nil
			case "array.find":
				if n.Str("result") == "index" {
					return float64(i), nil
				}
				return v, nil
			}
		}
		if match != (n.Kind == "array.remove") {
			out = append(out, v)
		}
	}
	switch n.Kind {
	case "array.contains":
		return false, nil
	case "array.find":
		if n.Str("result") == "index" {
			return float64(-1), nil
		}
		return nil, nil
	}
	return out, nil
}
