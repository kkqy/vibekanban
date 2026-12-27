package blueprint

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type Reads struct {
	Output  func(node, pin string) (any, error)
	Read    func(Node, Values) (any, error)
	Default func(string, any) (any, error)
}

type Evaluation struct {
	Values    Values          `json:"values"`
	Functions Values          `json:"functions,omitempty"`
	Wired     map[string]bool `json:"-"`
}

func ReadPath(input any, path []string) any {
	for _, key := range path {
		obj, _ := input.(Values)
		input = obj[key]
	}
	return input
}

// 一轮动作取参共享缓存。同一函数在后续动作或下次遍历时重新计算。
func (p *Plan) ResolveInputs(id string, reads Reads) (Evaluation, *Diagnostic) {
	result := Evaluation{Values: Values{}, Functions: Values{}, Wired: map[string]bool{}}
	cache := map[string]any{}
	var inputs func(string) (Values, *Diagnostic)
	var resolve func(Endpoint) (any, *Diagnostic)
	resolveBase := func(source Endpoint) (any, *Diagnostic) {
		key := source[0]
		n := p.Nodes[key]
		kind := p.Layout[key].Category
		switch kind {
		case "constant":
			return n.Config["value"], nil
		case "function", "variable":
			if v, ok := cache[key]; ok {
				return v, nil
			}
			args, d := inputs(key)
			if d != nil {
				return nil, d
			}
			v, err := p.eval(n, args, reads)
			trace := Values{"inputs": args}
			result.Functions[key] = trace
			if err != nil {
				trace["error"] = err.Error()
				return nil, &Diagnostic{Code: "read_failed", Message: err.Error(), NodeID: key, PortID: "value"}
			}
			if v != nil {
				ports := p.Layout[key].Ports
				idx := slices.IndexFunc(ports, func(pin Port) bool { return pin.Direction == "out" && pin.ID == "value" })
				if d := p.Catalog.Check(ports[idx].Type, v); d != nil {
					trace["error"] = d.Message
					d.NodeID = key
					d.PortID = "value"
					return nil, d
				}
				trace["value"] = v
			}
			cache[key] = v
			return v, nil
		default:
			v, err := reads.Output(key, source[1])
			if err != nil {
				return nil, &Diagnostic{Code: "output_read", NodeID: key, PortID: source[1], Message: err.Error()}
			}
			return v, nil
		}
	}
	resolve = func(source Endpoint) (any, *Diagnostic) {
		for _, extra := range p.Nodes[source[0]].Expand {
			if extra.ID == source[1] {
				v, d := resolveBase(Endpoint{source[0], extra.Port})
				return ReadPath(v, extra.Path), d
			}
		}
		return resolveBase(source)
	}
	inputs = func(key string) (Values, *Diagnostic) {
		out := Values{}
		n := p.Nodes[key]
		var chosen string
		// 选择节点只读取命中的一路，未走到的文件读取或其他计算不应影响当前路径。
		for _, pin := range p.Layout[key].Ports {
			if pin.Kind != "data" || pin.Direction != "in" {
				continue
			}
			switch n.Kind {
			case "select":
				if pin.ID != "condition" && ((pin.ID == "yes") != (out["condition"] == true) || out["condition"] == nil) {
					continue
				}
			case "pick":
				if pin.ID != "key" && pin.ID != chosen {
					continue
				}
			case "coalesce":
				if len(out) > 0 {
					return out, nil
				}
			}
			var v any
			var d *Diagnostic
			if src, wired := p.Sources[Endpoint{key, pin.ID}]; wired {
				v, d = resolve(src)
				if d != nil {
					return out, d
				}
				if key == id && v != nil {
					result.Wired[pin.ID] = true
				}
			}
			if v == nil {
				v = pin.Rule["default"]
				if v != nil && reads.Default != nil {
					var err error
					if v, err = reads.Default(pin.Type, v); err != nil {
						return out, &Diagnostic{Code: "default", NodeID: key, PortID: pin.ID, Message: err.Error()}
					}
				}
			}
			if v != nil {
				if d := p.Catalog.Check(pin.Type, v); d != nil {
					d.NodeID = key
					d.PortID = pin.ID
					return out, d
				}
				out[pin.ID] = v
				if n.Kind == "pick" && pin.ID == "key" {
					chosen = n.Choice(p.Catalog, v)
				}
			}
		}
		return out, nil
	}
	var diag *Diagnostic
	result.Values, diag = inputs(id)
	return result, diag
}

func (p *Plan) eval(n Node, in Values, reads Reads) (any, error) {
	required := func(keys ...string) error {
		for _, key := range keys {
			if in[key] == nil {
				return fmt.Errorf("缺少输入 %s", key)
			}
		}
		return nil
	}
	switch n.Kind {
	case "field":
		return ReadPath(in["value"], n.Path()), nil
	case "struct.make":
		return in, nil
	case "equals", "compare", "and", "or":
		if err := required("left", "right"); err != nil {
			return nil, err
		}
		l, r := in["left"], in["right"]
		switch n.Kind {
		case "equals":
			return reflect.DeepEqual(l, r), nil
		case "compare":
			return matches(n.Str("op"), l, r), nil
		case "and":
			return l == true && r == true, nil
		default:
			return l == true || r == true, nil
		}
	case "provided":
		return in["value"] != nil, nil
	case "empty":
		switch v := in["value"].(type) {
		case string:
			return v == "", nil
		case []any:
			return len(v) == 0, nil
		}
		return nil, fmt.Errorf("未提供待检查的文本或数组")
	case "select":
		if err := required("condition"); err != nil {
			return nil, err
		}
		if in["condition"] == true {
			return in["yes"], nil
		}
		return in["no"], nil
	case "pick":
		if err := required("key"); err != nil {
			return nil, err
		}
		return in[n.Choice(p.Catalog, in["key"])], nil
	case "coalesce":
		for _, v := range in {
			return v, nil
		}
		return nil, nil
	case "math", "between", "random":
		return numbers(n, in)
	case "not":
		if err := required("value"); err != nil {
			return nil, err
		}
		return in["value"] == false, nil
	case "convert":
		if err := required("value"); err != nil {
			return nil, err
		}
		s := Render(in["value"])
		switch n.Str("type") {
		case "text":
			return s, nil
		case "int", "decimal":
			v, err := strconv.ParseFloat(s, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("无法将 %q 转为数值", s)
			}
			if n.Str("type") == "int" {
				v = math.Trunc(v)
			}
			return v, nil
		case "bool":
			if s == "true" || s == "false" {
				return s == "true", nil
			}
			return nil, fmt.Errorf("无法转换为逻辑值")
		default:
			var v any
			if err := json.Unmarshal([]byte(s), &v); err != nil {
				return s, nil
			}
			return v, nil
		}
	case "text.format":
		return renderTemplate(n, in), nil
	default:
		if strings.HasPrefix(n.Kind, "array.") {
			return arrays(n, in)
		}
		if strings.HasPrefix(n.Kind, "text.") {
			return texts(n, in)
		}
		if strings.HasPrefix(n.Kind, "time.") {
			return times(n, in)
		}
		return reads.Read(n, in)
	}
}

func Render(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

func renderTemplate(n Node, in Values) string {
	var buf strings.Builder
	for _, part := range Decode[[]Values](n.Config["template"]) {
		if text, ok := part["text"].(string); ok {
			buf.WriteString(text)
		} else {
			buf.WriteString(Render(ReadPath(in[Text(part["input"])], Decode[[]string](part["path"]))))
		}
	}
	return buf.String()
}

func (p *Plan) Prompt(n Node, in Values) string {
	var prompt strings.Builder
	if v, ok := in["prompt"].(string); ok {
		prompt.WriteString(v)
	} else {
		prompt.WriteString(renderTemplate(n, in))
	}
	fields := n.Fields("outputs")
	if len(fields) == 0 {
		return prompt.String()
	}
	prompt.WriteString("\n\n请只返回一个 JSON 对象，不要使用代码围栏。必须提供以下全部键，按键名原样输出。\n")
	used := map[string]bool{}
	var describe func(string)
	describe = func(t string) {
		t = strings.TrimSuffix(t, "[]")
		d, ok := p.Catalog.Type(t)
		if !ok || used[t] {
			return
		}
		used[t] = true
		fmt.Fprintf(&prompt, "%s 定义 %s\n", t, Render(d))
		for _, f := range d.Fields {
			describe(f.Type)
		}
	}
	for _, f := range fields {
		fmt.Fprintf(&prompt, "%s (%s) %s %s\n", f.ID, f.Type, f.Name, f.Description)
		describe(f.Type)
	}
	return prompt.String()
}

func (p *Plan) Outputs(n Node, raw string) (Values, *Diagnostic) {
	out := Values{"raw": raw}
	fields := n.Fields("outputs")
	if len(fields) == 0 {
		return out, nil
	}
	var answer Values
	if err := json.Unmarshal([]byte(raw), &answer); err != nil || answer == nil {
		return out, &Diagnostic{Code: "output_format", NodeID: n.ID, Expected: "object", Message: "回复应为一个完整的 JSON 对象"}
	}
	for _, f := range fields {
		if d := p.Catalog.Check(f.Type, answer[f.ID], f.ID); d != nil {
			d.Code = "output_type"
			d.NodeID = n.ID
			d.PortID = f.ID
			d.Message = f.Name + " · " + d.Message
			return out, d
		}
	}
	for _, f := range fields {
		out[f.ID] = answer[f.ID]
	}
	return out, nil
}
