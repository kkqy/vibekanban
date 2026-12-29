package blueprint

import (
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

func numbers(n Node, in Values) (any, error) {
	if n.Kind == "between" || n.Kind == "random" {
		lo, ok := in["min"].(float64)
		hi, has := in["max"].(float64)
		if !ok || !has || lo > hi {
			return nil, fmt.Errorf("请提供有效的上下限")
		}
		if n.Kind == "between" {
			x, ok := in["value"].(float64)
			if !ok {
				return nil, fmt.Errorf("未提供要判断的数值")
			}
			return x >= lo && x <= hi, nil
		}
		if n.Str("type") == "int" {
			return float64(rand.Int64N(int64(hi)-int64(lo)+1) + int64(lo)), nil
		}
		r := rand.Float64()
		return lo*(1-r) + hi*r, nil
	}
	if v, ok := in["value"].(float64); ok {
		switch n.Kind {
		case "math.abs":
			return math.Abs(v), nil
		case "math.round":
			return math.Round(v), nil
		case "math.floor":
			return math.Floor(v), nil
		case "math.ceil":
			return math.Ceil(v), nil
		case "math.trunc":
			return math.Trunc(v), nil
		}
	}
	a, ok := in["left"].(float64)
	if !ok {
		return nil, fmt.Errorf("未提供数值")
	}
	b, ok := in["right"].(float64)
	if !ok {
		return nil, fmt.Errorf("未提供右值")
	}
	var result float64
	switch n.Kind {
	case "math.add":
		result = a + b
	case "math.sub":
		result = a - b
	case "math.mul":
		result = a * b
	case "math.div", "math.mod":
		if b == 0 {
			return nil, fmt.Errorf("除数不能为零")
		}
		if n.Kind == "math.mod" {
			result = math.Mod(a, b)
		} else {
			result = a / b
			if n.Str("type") == "int" {
				result = math.Trunc(result)
			}
		}
	case "math.pow":
		result = math.Pow(a, b)
	case "math.min":
		result = min(a, b)
	case "math.max":
		result = max(a, b)
	default:
		return nil, fmt.Errorf("未知算术运算")
	}
	if math.IsNaN(result) || math.IsInf(result, 0) {
		return nil, fmt.Errorf("运算结果超出数值范围")
	}
	return result, nil
}

// 文本按字符切片，数组按元素切片。长度省略时一直取到末尾。
func bounds(in Values, size int) (int, int, error) {
	start, ok := in["start"].(float64)
	if !ok || start < 0 || start > float64(size) {
		return 0, 0, fmt.Errorf("起始下标超出范围")
	}
	end := size
	if count, ok := in["length"].(float64); ok {
		if count < 0 {
			return 0, 0, fmt.Errorf("长度不能为负数")
		}
		end = min(size, int(start)+int(count))
	}
	return int(start), end, nil
}

func texts(n Node, in Values) (any, error) {
	switch n.Kind {
	case "text.concat", "text.join":
		var parts []string
		if n.Kind == "text.join" {
			items, ok := in["items"].([]any)
			if !ok {
				return nil, fmt.Errorf("未提供文本数组")
			}
			for _, v := range items {
				parts = append(parts, Text(v))
			}
		} else {
			for i := range Decode[int](n.Config["count"]) {
				if v, ok := in[fmt.Sprintf("item%d", i)]; ok {
					parts = append(parts, Text(v))
				}
			}
		}
		return strings.Join(parts, Text(in["separator"])), nil
	}
	s, ok := in["text"].(string)
	if !ok {
		return nil, fmt.Errorf("未提供文本")
	}
	switch n.Kind {
	case "text.length":
		return float64(utf8.RuneCountInString(s)), nil
	case "text.trim":
		return strings.TrimSpace(s), nil
	case "text.slice":
		r := []rune(s)
		a, b, err := bounds(in, len(r))
		if err != nil {
			return nil, err
		}
		return string(r[a:b]), nil
	case "text.contains", "text.starts", "text.ends":
		if in["part"] == nil {
			return nil, fmt.Errorf("未提供查找内容")
		}
		return matches(strings.TrimPrefix(n.Kind, "text."), s, in["part"]), nil
	case "text.replace":
		if in["old"] == nil {
			return nil, fmt.Errorf("未提供查找内容")
		}
		return strings.ReplaceAll(s, Text(in["old"]), Text(in["new"])), nil
	}
	var matches []string
	if n.Kind == "text.match" {
		pattern := Text(in["pattern"])
		if pattern == "" {
			return nil, fmt.Errorf("未提供正则表达式")
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("正则表达式有误 %w", err)
		}
		matches = re.FindAllString(s, -1)
	} else {
		matches = strings.Split(s, Text(in["separator"]))
	}
	out := make([]any, len(matches))
	for i, m := range matches {
		out[i] = m
	}
	return out, nil
}

func times(n Node, in Values) (any, error) {
	if n.Kind == "time.now" {
		return time.Now().Format(time.RFC3339Nano), nil
	}
	start, err := time.Parse(time.RFC3339Nano, Text(in["time"]))
	if err != nil {
		return nil, fmt.Errorf("请输入带时区的时间，如 2026-01-02T15:04:05+08:00")
	}
	switch n.Kind {
	case "time.format":
		return start.Format(Text(in["layout"])), nil
	case "time.diff":
		end, err := time.Parse(time.RFC3339Nano, Text(in["end"]))
		if err != nil {
			return nil, fmt.Errorf("结束时间需要包含日期、时间和时区")
		}
		return end.Sub(start).Seconds(), nil
	default:
		seconds, ok := in["seconds"].(float64)
		if !ok {
			return nil, fmt.Errorf("未提供增减秒数")
		}
		return start.Add(time.Duration(seconds * float64(time.Second))).Format(time.RFC3339Nano), nil
	}
}
