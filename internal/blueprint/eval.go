package blueprint

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/kkqy/vibekanban/internal/modules"
)

type Reads struct {
	Output  func(node, pin string) (any, error)
	Read    func(Node, Values) (any, error)
	Default func(string, any) (any, error)
}

type Evaluation struct {
	Values    Values            `json:"values"`
	Functions map[string]Values `json:"functions,omitempty"`
	Wired     map[string]bool   `json:"-"`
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
	result := Evaluation{Values: Values{}, Functions: map[string]Values{}, Wired: map[string]bool{}}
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
			if trace, ok := result.Functions[key]; ok {
				return trace["value"], nil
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
				if d := p.Catalog.Check(p.Layout[key].ValueType(), v); d != nil {
					trace["error"] = d.Message
					d.NodeID = key
					d.PortID = "value"
					return nil, d
				}
				trace["value"] = v
			}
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
		// 先读取决定后续取值的引脚，跳过本次不需要的连线和默认值。
		for _, pin := range p.Layout[key].Ports {
			if pin.Kind != "data" || pin.Direction != "in" {
				continue
			}
			switch n.Kind {
			case "and", "or":
				if pin.ID == "right" && (out["left"] == nil || n.shortCircuits(out["left"])) {
					continue
				}
			case "agent.call", "session.continue", "text.format":
				used, arg := p.templateArgs[Endpoint{key, pin.ID}]
				if arg && (!used || n.IsAgentCall() && out["prompt"] != nil) {
					continue
				}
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

func (n Node) shortCircuits(left any) bool {
	return n.Kind == "and" && left == false || n.Kind == "or" && left == true
}

func (p *Plan) eval(n Node, in Values, reads Reads) (any, error) {
	required := func() error {
		for _, pin := range p.Layout[n.ID].Ports {
			if pin.Required && in[pin.ID] == nil {
				return fmt.Errorf("缺少输入「%s」", pin.Name)
			}
		}
		return nil
	}
	if _, def := modules.Lookup(n.Kind); def != nil && def.Evaluate != nil {
		if err := required(); err != nil {
			return nil, err
		}
		return def.Evaluate(in, def.ConfigValues(n.Config))
	}
	switch n.Kind {
	case "field":
		return ReadPath(in["value"], n.Path()), nil
	case "struct.make":
		return in, nil
	case "and", "or":
		if n.shortCircuits(in["left"]) {
			return in["left"], nil
		}
		return in["right"], required()
	case "equals", "compare.ne", "compare.lt", "compare.le", "compare.gt", "compare.ge":
		if err := required(); err != nil {
			return nil, err
		}
		op := strings.TrimPrefix(n.Kind, "compare.")
		if n.Kind == "equals" {
			op = "eq"
		}
		return matches(op, in["left"], in["right"]), nil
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
		if err := required(); err != nil {
			return nil, err
		}
		if in["condition"] == true {
			return in["yes"], nil
		}
		return in["no"], nil
	case "pick":
		if err := required(); err != nil {
			return nil, err
		}
		return in[n.Choice(p.Catalog, in["key"])], nil
	case "coalesce":
		for _, v := range in {
			return v, nil
		}
		return nil, nil
	case "not":
		if err := required(); err != nil {
			return nil, err
		}
		return in["value"] == false, nil
	case "convert":
		if err := required(); err != nil {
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
		if n.Kind == "between" || n.Kind == "random" || strings.HasPrefix(n.Kind, "math.") {
			return numbers(n, in)
		}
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
	if v, ok := in["prompt"].(string); ok {
		return v
	}
	return renderTemplate(n, in)
}
