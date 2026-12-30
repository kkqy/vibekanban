package blueprint

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/modules"
	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

type Port struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Direction string `json:"direction"`
	Kind      string `json:"kind"`
	Type      string `json:"type,omitempty"`
	Rule      Values `json:"rule,omitempty"`
	// 运行时必需的值也能由默认值提供，无需在编译时强制连线。
	Required bool `json:"required,omitempty"`
	Advanced bool `json:"advanced,omitempty"`
}

type Descriptor struct {
	Editor       string       `json:"editor,omitempty"`
	ModuleID     string       `json:"moduleId,omitempty"`
	Icon         string       `json:"icon,omitempty"`
	ConfigFields []nm.Option  `json:"configFields,omitempty"`
	Problem      string       `json:"problem,omitempty"`
	Kind         string       `json:"kind"`
	Category     string       `json:"category"`
	Name         string       `json:"name"`
	Ports        []Port       `json:"ports"`
	Config       ConfigSchema `json:"configSchema"`
	Menu         *Menu        `json:"menu,omitempty"`
}

// ExecPorts 按节点定义顺序返回指定方向的执行引脚。
func (d Descriptor) ExecPorts(direction string) iter.Seq[Port] {
	return func(yield func(Port) bool) {
		for _, pin := range d.Ports {
			if pin.Kind == "exec" && pin.Direction == direction && !yield(pin) {
				return
			}
		}
	}
}

// ValueType 读取函数、变量或 MCP 工具已编译的 value 输出类型。
func (d Descriptor) ValueType() string {
	idx := slices.IndexFunc(d.Ports, func(pin Port) bool { return pin.Direction == "out" && pin.ID == "value" })
	return d.Ports[idx].Type
}

// Layout 预览草稿引脚。与 Compile 一致，ID 重复时保留首个节点，配置错误时保留已生成的引脚。
func Layout(g Graph, c Catalog) map[string]Descriptor {
	layout := make(map[string]Descriptor, len(g.Nodes))
	for _, n := range g.Nodes {
		if _, seen := layout[n.ID]; n.ID == "" || seen {
			continue
		}
		layout[n.ID], _ = Describe(n, g, c)
	}
	return layout
}

// portBuilder 按声明顺序追加引脚。配置有误时直接返回已生成的部分，供草稿继续编辑。
type portBuilder struct {
	Descriptor
	node    Node
	failure string
}

func (p *portBuilder) exec(dir, id, name string) {
	p.Ports = append(p.Ports, Port{ID: id, Direction: dir, Name: name, Kind: "exec"})
}

func (p *portBuilder) output(id, name, typ string) {
	p.Ports = append(p.Ports, Port{ID: id, Direction: "out", Kind: "data", Name: name, Type: typ})
}

func (p *portBuilder) param(f Field) *Port {
	if custom, ok := p.node.Inputs[f.ID]; ok {
		f.Rule = custom
	}
	p.Ports = append(p.Ports, Port{ID: f.ID, Name: f.Name, Direction: "in", Kind: "data", Type: f.Type, Rule: f.Rule})
	return &p.Ports[len(p.Ports)-1]
}

func (p *portBuilder) input(id, name, typ string) *Port {
	return p.param(Field{ID: id, Name: name, Type: typ, Rule: Values{"optional": true}})
}

func (p *portBuilder) inputDefault(id, name, typ string, value any) *Port {
	return p.param(Field{ID: id, Name: name, Type: typ, Rule: Values{"default": value}})
}

func (p *portBuilder) value(typ string) { p.output("value", "值", typ) }

func (p *portBuilder) action() {
	p.Category = "action"
	p.exec("in", "in", "执行")
}

// 普通动作有成功和失败两个出口。失败出口始终排在节点自身引脚之后。
func (p *portBuilder) standardAction() {
	p.action()
	p.exec("out", "next", "成功")
	p.failure = "失败"
}

func Describe(n Node, g Graph, c Catalog) (Descriptor, error) {
	p := portBuilder{
		node: n, Kind: n.Kind, Name: nodeNames[n.Kind], Category: "function",
		Ports: []Port{}, Config: noOptions,
	}
	if m, def := modules.Lookup(n.Kind); def != nil {
		p.Name, p.Icon, p.ModuleID, p.ConfigFields = def.Name, cmp.Or(def.Icon, m.Icon), m.ID, def.Config
		p.Editor = def.Editor
		switch {
		case def.Runtime == "operation":
			if err := p.event(c); err != nil {
				return p.Descriptor, err
			}
		case def.Runtime == "event":
			if err := p.snapshot(); err != nil {
				return p.Descriptor, err
			}
		case len(def.Exits) > 0:
			p.action()
			for _, exit := range def.Exits {
				if exit.ID == "fail" {
					p.failure = exit.Name
				} else {
					p.exec("out", exit.ID, exit.Name)
				}
			}
		case def.Execute != nil || def.Runtime != "" && def.Runtime != "read":
			p.standardAction()
		}
		inputs, outputs := def.Inputs, def.Outputs
		var err error
		if def.Dynamic != nil {
			var args, results []Field
			args, results, err = def.Dynamic(n.Config, c.runtimeReference)
			inputs, outputs = slices.Concat(inputs, args), slices.Concat(outputs, results)
		}
		for _, f := range inputs {
			if f.Rule == nil {
				f.Rule = Values{"optional": true}
			}
			pin := p.param(f)
			pin.Required, pin.Advanced = f.Required, f.Advanced
		}
		for _, f := range outputs {
			p.output(f.ID, f.Name, f.Type)
		}
		if err != nil {
			return p.Descriptor, err
		}
	} else {
		if p.Name == "" {
			return p.Descriptor, fmt.Errorf("未知节点 %s", n.Kind)
		}
		if err := p.define(g, c); err != nil {
			return p.Descriptor, err
		}
	}
	if p.failure != "" {
		p.exec("out", "fail", p.failure)
		p.output("error", "错误信息", "text")
	}
	// 保留原始复合输出，展开的字段各有稳定引脚，仍复用同一次求值。
	base := p.Ports
	for _, extra := range n.Expand {
		i := slices.IndexFunc(base, func(p Port) bool { return p.ID == extra.Port && p.Direction == "out" && p.Kind == "data" })
		if i < 0 || len(extra.Path) == 0 {
			return p.Descriptor, fmt.Errorf("请检查展开的属性来源")
		}
		t := base[i].Type
		var keys []string
		for _, key := range extra.Path {
			def, _ := c.Type(t)
			j := slices.IndexFunc(def.Fields, func(f Field) bool { return f.ID == key })
			if j < 0 {
				return p.Descriptor, fmt.Errorf("找不到展开的属性 %s", key)
			}
			keys = append(keys, def.Fields[j].Name)
			t = def.Fields[j].Type
		}
		name := strings.Join(keys, ".")
		if extra.Port != "value" {
			name = base[i].Name + "." + name
		}
		p.output(extra.ID, name, t)
	}
	if n.Label != "" && !strings.HasPrefix(n.Kind, "event.operation.") {
		p.Name = n.Label
	}
	return p.Descriptor, nil
}

func (p *portBuilder) define(g Graph, c Catalog) error {
	switch family, _, _ := strings.Cut(p.Kind, "."); family {
	case "event", "operation":
		return p.event(c)
	case "call", "artifact":
		return p.call(c)
	case "board", "task":
		p.board()
	case "project", "run":
		p.project()
	case "ui", "debug":
		return p.interaction()
	case "variable", "constant", "field", "struct", "convert":
		return p.object(g, c)
	case "array":
		return p.array(c)
	case "text":
		return p.text()
	case "time":
		p.time()
	case "math", "between", "random":
		return p.number()
	default:
		return p.control(c)
	}
	return nil
}
