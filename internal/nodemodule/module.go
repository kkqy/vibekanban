// Package nodemodule 定义节点模块与蓝图引擎共享的值、引脚和执行接口。
package nodemodule

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// Values 与蓝图引擎使用相同的值表示。数值用 float64，数组用 []any，对象用 Values。
type Values = map[string]any

type Exit struct {
	ID, Name string
}

type Page struct {
	Scope string `json:"scope,omitempty"`
	Path  string `json:"path"`
	Name  string `json:"name"`
	Icon  string `json:"icon"`
}

type Module struct {
	// Schema 在看板启动事务中执行，需支持重复执行。停用不删除数据。
	Schema                               string
	Pages                                []Page
	ID, Name, Version, Description, Icon string
	Types                                []TypeDef
	Nodes                                []Node
	Help                                 []byte
	Settings                             []Option
	Check                                func(settings map[string]string) error
}

type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Option 描述固定配置，Choices 为空时显示文本框。运行时数据通过引脚传递。
type Option struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Default     string   `json:"default,omitempty"`
	Choices     []Choice `json:"choices,omitempty"`
}

func (o Option) Validate(v string) error {
	if len(o.Choices) > 0 && !slices.ContainsFunc(o.Choices, func(c Choice) bool { return c.Value == v }) {
		return fmt.Errorf("请检查「%s」的选项", o.Name)
	}
	return nil
}

// Node 可提供可重复执行的查询 Execute、纯计算 Evaluate，或通过 Runtime 交给宿主执行。
type Node struct {
	// 动作默认提供成功和失败出口。自定义出口用 next 和 fail 保持常规分支语义。
	Exits   []Exit   `json:"-"`
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Icon    string   `json:"-"`
	Group   string   `json:"-"`
	Style   string   `json:"-"`
	Preset  Values   `json:"-"`
	Editor  string   `json:"-"`
	Inputs  []Field  `json:"-"`
	Outputs []Field  `json:"-"`
	Config  []Option `json:"-"`

	// Dynamic 根据配置补充固定引脚之后的数据输入和输出。
	Dynamic  func(config Values, runtimeReference func(string) string) (inputs, outputs []Field, err error) `json:"-"`
	Validate func(config Values) error                                                                      `json:"-"`

	Runtime      string                                           `json:"-"`
	SessionInput string                                           `json:"-"`
	Execute      func(context.Context, Execution) (Values, error) `json:"-"`
	Evaluate     func(inputs, config Values) (any, error)         `json:"-"`
}

// ConfigValues 只补齐未指定的选项，旧图无需改写配置。
func (n Node) ConfigValues(config Values) Values {
	values := make(Values, len(n.Config))
	for _, field := range n.Config {
		v, ok := config[field.Key]
		if !ok {
			v = field.Default
		}
		values[field.Key] = v
	}
	return values
}

type Execution struct {
	ProjectDir, RunID, Kind string
	StepID                  int64
	Inputs, Config          Values
	Settings                map[string]string
}

type Field struct {
	Advanced    bool   `json:"-"`
	ID          string `json:"id"`
	Key         string `json:"key,omitempty"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitzero"`
	Rule        Values `json:"rule,omitempty"`
}

// ExternalKey 用于调用方的输入和结果，蓝图内的连线仍使用字段 ID。
func (f Field) ExternalKey() string { return cmp.Or(f.Key, f.ID) }

type TypeDef struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Base    string   `json:"base,omitempty"`
	Fields  []Field  `json:"fields,omitempty"`
	Members []Member `json:"members,omitempty"`
}

// Visible 供设置页和编辑器使用，历史图仍可读取已下架的枚举值。
func (d TypeDef) Visible() TypeDef {
	if len(d.Members) > 0 {
		d.Members = slices.DeleteFunc(slices.Clone(d.Members), func(m Member) bool { return m.Hidden })
	}
	return d
}

type Member struct {
	Hidden bool   `json:"-"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Value  any    `json:"value"`
}

func Text(v any) string { s, _ := v.(string); return s }

// 图配置和运行值使用同一种 JSON 表示，只在需要具名字段时解码。
func Decode[T any](v any) T {
	var out T
	if v == nil {
		return out
	}
	b, err := json.Marshal(v)
	if err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}
