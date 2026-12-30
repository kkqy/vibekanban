package board

import (
	"fmt"
	"slices"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type OperationSchema struct {
	Key     string       `json:"key"`
	Name    string       `json:"name"`
	Version int          `json:"version"`
	Params  []APIField   `json:"params"`
	Outputs []APIField   `json:"outputs"`
	Types   []bp.TypeDef `json:"types"`
}

type APIField struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required"`
	Default     any    `json:"default,omitzero"`
}

type CallInput struct {
	ExternalID string `json:"externalId,omitempty"`
	Args       object `json:"args"`
}

// 只把可序列化的业务数据加入接口。引用、代理配置和运行环境留在蓝图内。
func publicType(c bp.Catalog, typ string, output bool) bool {
	for strings.HasSuffix(typ, "[]") {
		typ = strings.TrimSuffix(typ, "[]")
	}
	switch typ {
	case "text", "int", "decimal", "bool":
		return true
	case "artifact":
		return output
	}
	d, ok := c.Type(typ)
	if !ok {
		return false
	}
	if d.Kind == "enum" || typ == "struct:boardStats" {
		return true
	}
	if (bp.Catalog{}).Known(typ) {
		return false
	}
	return !slices.ContainsFunc(d.Fields, func(f bp.Field) bool { return !publicType(c, f.Type, output) })
}

// 只收集操作引用的类型。文档示例与实际请求沿用同一组接口字段名。
func operationSchema(c bp.Catalog, op bp.Operation, key string) (OperationSchema, CallInput, error) {
	s := OperationSchema{Key: key, Name: op.Name, Version: 1, Params: []APIField{}, Outputs: []APIField{}, Types: []bp.TypeDef{}}
	example := CallInput{ExternalID: "example-001", Args: object{}}
	samples := map[string]any{"text": "示例", "int": 1, "decimal": 1.5, "bool": true, "artifact": "fileId"}
	var sample func(string) any
	sample = func(typ string) any {
		if v, ok := samples[typ]; ok {
			return v
		}
		if elem, ok := strings.CutSuffix(typ, "[]"); ok {
			return []any{sample(elem)}
		}
		d, _ := c.Type(typ)
		if d.Kind == "enum" {
			samples[typ] = d.Members[0].Value
		} else {
			obj := object{}
			d.Fields = slices.Clone(d.Fields)
			for i, f := range d.Fields {
				k := f.ExternalKey()
				d.Fields[i] = bp.Field{ID: k, Key: k, Name: f.Name, Description: f.Description, Type: f.Type, Required: true}
				obj[k] = sample(f.Type)
			}
			samples[typ] = obj
		}
		s.Types = append(s.Types, d)
		return samples[typ]
	}
	for _, f := range op.Params {
		if !publicType(c, f.Type, false) {
			if f.Required && f.Rule["default"] == nil {
				return s, example, fmt.Errorf("内部参数「%s」无法由外部应用提供，请设置默认值或在蓝图内配置", f.Name)
			}
			continue
		}
		k := f.ExternalKey()
		field := APIField{Key: k, Name: f.Name, Description: f.Description, Type: f.Type, Required: f.Required}
		example.Args[k] = sample(f.Type)
		if v, ok := f.Rule["default"]; ok {
			value, err := mapAPIValue(c, f.Type, v, false, nil)
			if err != nil {
				return s, example, err
			}
			field.Default, field.Required, example.Args[k] = value, false, value
		}
		s.Params = append(s.Params, field)
	}
	for _, f := range op.Outputs {
		sample(f.Type)
		s.Outputs = append(s.Outputs, APIField{Key: f.ExternalKey(), Name: f.Name, Description: f.Description, Type: f.Type, Required: true})
	}
	return s, example, nil
}

func operationArgs(c bp.Catalog, op bp.Operation, args object) (object, error) {
	fields := map[string]bp.Field{}
	for _, f := range op.Params {
		required := f.Required && f.Rule["default"] == nil
		if !publicType(c, f.Type, false) {
			if required {
				return nil, ErrOperationUnavailable
			}
			continue
		}
		key := f.ExternalKey()
		if _, ok := args[key]; !ok && required {
			return nil, fmt.Errorf("缺少参数 %s", key)
		}
		fields[key] = f
	}
	values := object{}
	for k, v := range args {
		f, ok := fields[k]
		if !ok {
			return nil, fmt.Errorf("未知的输入参数 %s", k)
		}
		value, err := mapAPIValue(c, f.Type, v, true, nil)
		if err != nil {
			return nil, fmt.Errorf("参数 %s %w", k, err)
		}
		values[f.ID] = value
	}
	return values, nil
}

// 入站时将接口字段转换为蓝图引脚 ID，出站时只返回定义过的字段。
func mapAPIValue(c bp.Catalog, typ string, value any, input bool, file func(string) error) (any, error) {
	if elem, ok := strings.CutSuffix(typ, "[]"); ok {
		items, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("期望数组")
		}
		out := make([]any, len(items))
		for i, v := range items {
			mapped, err := mapAPIValue(c, elem, v, input, file)
			if err != nil {
				return nil, fmt.Errorf("第 %d 项 %w", i+1, err)
			}
			out[i] = mapped
		}
		return out, nil
	}
	if typ == "artifact" && file != nil {
		ref, _ := value.(object)
		id := bp.Text(ref["id"])
		return id, file(id)
	}
	d, ok := c.Type(typ)
	if !ok || d.Kind != "struct" {
		// 在转换字段名时检查叶子值，错误路径沿用调用方填写的名称。
		if input {
			if issue := c.Check(typ, value); issue != nil {
				return nil, issue
			}
		}
		return value, nil
	}
	in, ok := value.(object)
	if !ok {
		return nil, fmt.Errorf("期望结构体 %s", d.Name)
	}
	out := object{}
	for _, f := range d.Fields {
		from, to := f.ID, f.ExternalKey()
		if input {
			from, to = to, from
		}
		v, ok := in[from]
		if !ok {
			return nil, fmt.Errorf("缺少字段 %s", from)
		}
		mapped, err := mapAPIValue(c, f.Type, v, input, file)
		if err != nil {
			return nil, fmt.Errorf("%s %w", from, err)
		}
		out[to] = mapped
	}
	if input && len(in) != len(out) {
		return nil, fmt.Errorf("%s 包含未声明的字段", d.Name)
	}
	return out, nil
}
