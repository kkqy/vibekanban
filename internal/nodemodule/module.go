// Package nodemodule 定义节点模块与蓝图引擎共享的值、引脚和执行接口。
package nodemodule

import (
	"cmp"
	"context"
	"fmt"
	"slices"
)

// Values 与蓝图引擎使用相同的值表示。数值用 float64，数组用 []any，对象用 Values。
type Values = map[string]any

type Module struct {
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

// Node 的动作执行 Execute，数据节点按需调用 Evaluate 并返回一个 value。
type Node struct {
	Kind     string                                           `json:"kind"`
	Name     string                                           `json:"name"`
	Icon     string                                           `json:"-"`
	Inputs   []Field                                          `json:"-"`
	Outputs  []Field                                          `json:"-"`
	Config   []Option                                         `json:"-"`
	Execute  func(context.Context, Execution) (Values, error) `json:"-"`
	Evaluate func(inputs, config Values) (any, error)         `json:"-"`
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

type Member struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Value any    `json:"value"`
}
