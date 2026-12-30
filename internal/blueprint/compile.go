package blueprint

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/modules"
)

type Plan struct {
	Graph   Graph
	Catalog Catalog
	Nodes   map[string]Node
	Layout  map[string]Descriptor
	Modules []string
	Entries map[string][]string
	Next    map[Endpoint]Endpoint
	Sources map[Endpoint]Endpoint
	// 只收录模板具名参数，值表示模板是否引用了它。
	templateArgs map[Endpoint]bool
}

func Compile(g Graph, c Catalog) (*Plan, []Diagnostic) {
	p := &Plan{
		Graph: g, Catalog: c, Nodes: map[string]Node{}, Layout: map[string]Descriptor{},
		Entries: map[string][]string{}, Next: map[Endpoint]Endpoint{}, Sources: map[Endpoint]Endpoint{},
		templateArgs: map[Endpoint]bool{},
	}
	issues := []Diagnostic{}
	issue := func(id, pin, msg string) {
		issues = append(issues, Diagnostic{Code: "invalid_graph", NodeID: id, PortID: pin, Message: msg})
	}
	if g.Format != 1 {
		issue("", "", "蓝图格式应为 1")
	}
	vars := map[string]bool{}
	for _, v := range g.Variables {
		if v.ID == "" || vars[v.ID] || v.Name == "" || !c.Known(v.Type) {
			issue("", v.ID, "请检查变量标识、名称和类型")
		}
		if !slices.Contains([]string{"", "blueprint", "run", "branch"}, v.Scope) {
			issue("", v.ID, "未知变量作用域")
		}
		vars[v.ID] = true
		if ref := c.runtimeReference(v.Type); ref != "" {
			if strings.HasSuffix(v.Type, "[]") {
				items, ok := v.Initial.([]any)
				if !ok || len(items) > 0 {
					issue("", v.ID, "包含"+ref+"的数组只能初始化为空数组")
				}
			} else if v.Initial != nil {
				issue("", v.ID, "包含"+ref+"的变量只能在运行时赋值")
			}
			continue
		}
		if d := c.Check(v.Type, v.Initial, v.Name); d != nil {
			issues = append(issues, *d)
		}
	}
	in, out := map[Endpoint]Port{}, map[Endpoint]Port{}
	for _, n := range g.Nodes {
		if n.ID == "" || p.Nodes[n.ID].ID != "" {
			issue(n.ID, "", "节点标识为空或重复")
			continue
		}
		p.Nodes[n.ID] = n
		d, err := Describe(n, g, c)
		p.Layout[n.ID] = d
		if err != nil {
			issue(n.ID, "", err.Error())
			continue
		}
		m, def := modules.Lookup(n.Kind)
		if def != nil {
			if !slices.Contains(p.Modules, m.ID) {
				p.Modules = append(p.Modules, m.ID)
			}
			if def.Validate != nil {
				if err := def.Validate(n.Config); err != nil {
					issue(n.ID, "", err.Error())
				}
			}
		}
		for _, field := range d.ConfigFields {
			if v, ok := n.Config[field.Key]; ok {
				if value, ok := v.(string); !ok {
					issue(n.ID, "", "「"+field.Name+"」应为文本")
				} else if err := field.Validate(value); err != nil {
					issue(n.ID, "", err.Error())
				}
			}
		}
		if d.Category == "event" {
			key := strings.TrimPrefix(n.Kind, "event.")
			if strings.HasPrefix(key, "operation.") {
				key = "operation:" + n.Str("operationId")
			}
			p.Entries[key] = append(p.Entries[key], n.ID)
		}
		switch n.Kind {
		case "call.progress":
			if percent, ok := n.Inputs["percent"]["default"].(float64); ok && (percent < 0 || percent > 100) {
				issue(n.ID, "percent", "进度应为 0 到 100 的整数")
			}
		case "constant":
			if ref := c.runtimeReference(n.Str("type")); ref != "" {
				issue(n.ID, "value", ref+"只能在运行时提供，不能创建常量")
				continue
			}
			if err := c.Check(n.Str("type"), n.Config["value"]); err != nil {
				issue(n.ID, "value", err.Error())
			}
		case "ui.input":
			fields := n.Fields("fields")
			for _, f := range fields {
				if ref := c.runtimeReference(f.Type); ref != "" {
					issue(n.ID, f.ID, ref+"不能手工输入，可通过「请求单选」或「请求多选」选择已有"+ref)
				}
			}
			if len(fields) == 0 {
				issue(n.ID, "", "至少需要一个输入字段")
			}
			if err := c.CheckFields(fields, true); err != nil {
				issue(n.ID, "", err.Error())
			}
		case "ui.choose.multiple":
			if lo, hi := n.ChoiceLimits(); lo < 0 || hi < lo {
				issue(n.ID, "items", "请检查最少和最多选择数量")
			}
		case "project.command":
			if n.Str("commandId") == "" {
				issue(n.ID, "", "请选择项目命令")
			}
		}
		if n.Kind == "text.format" || def != nil && def.Runtime == "call" {
			args := n.Fields("args")
			if err := c.CheckFields(args, true); err != nil {
				issue(n.ID, "", err.Error())
			}
			if err := c.CheckFields(n.Fields("outputs"), false); err != nil {
				issue(n.ID, "", err.Error())
			}
			for _, f := range args {
				p.templateArgs[Endpoint{n.ID, f.ID}] = false
			}
			for _, part := range Decode[[]Values](n.Config["template"]) {
				if _, ok := part["text"].(string); ok {
					continue
				}
				name := Text(part["input"])
				idx := slices.IndexFunc(args, func(f Field) bool { return f.ID == name })
				if idx < 0 {
					issue(n.ID, "prompt", "模板引用了未声明的输入 "+name)
					continue
				}
				p.templateArgs[Endpoint{n.ID, name}] = true
				if _, err := c.FieldType(args[idx].Type, Decode[[]string](part["path"]), false); err != nil {
					issue(n.ID, "prompt", err.Error())
				}
			}
		}
		for _, pin := range d.Ports {
			pins := in
			if pin.Direction == "out" {
				pins = out
			}
			key := Endpoint{n.ID, pin.ID}
			if pin.ID == "" || pins[key].ID != "" {
				issue(n.ID, pin.ID, "引脚标识为空或重复")
			}
			pins[key] = pin
			if pin.Kind == "data" {
				if !c.Known(pin.Type) {
					issue(n.ID, pin.ID, "未定义的类型 "+pin.Type)
				}
				if pin.Direction == "in" {
					if err := c.CheckRule(pin.Type, pin.Rule); err != nil {
						issue(n.ID, pin.ID, err.Error())
					}
				}
			}
		}
		for key := range n.Inputs {
			if in[Endpoint{n.ID, key}].Kind != "data" {
				issue(n.ID, key, "找不到对应的数据输入")
			}
		}
	}
	for _, e := range g.Edges {
		a, b := out[e.From], in[e.To]
		if a.ID == "" || b.ID == "" || a.Kind != e.Kind || b.Kind != e.Kind {
			issue(e.To[0], e.To[1], "请检查连线端点和方向")
			continue
		}
		if e.Kind == "exec" {
			if _, used := p.Next[e.From]; used {
				issue(e.From[0], e.From[1], "一个执行出口只能连到一个后继，请使用并发节点")
			}
			p.Next[e.From] = e.To
		} else {
			if a.Type != b.Type {
				issues = append(issues, Diagnostic{Code: "type_mismatch", NodeID: e.To[0], PortID: e.To[1], Expected: b.Type, Message: fmt.Sprintf("%s 不能连接到 %s", a.Type, b.Type)})
			}
			if _, used := p.Sources[e.To]; used {
				issue(e.To[0], e.To[1], "一个数据输入只能有一个来源")
			}
			p.Sources[e.To] = e.From
		}
	}
	// 数据线只对同步函数递归求值。跨越动作的循环按执行线驱动。
	states := map[string]int{}
	var stack []string
	var visit func(string)
	visit = func(id string) {
		if p.Layout[id].Category != "function" || states[id] == 2 {
			return
		}
		if states[id] == 1 {
			path := append(slices.Clone(stack[slices.Index(stack, id):]), id)
			issue(id, "", "同步函数循环引用 "+strings.Join(path, " → "))
			return
		}
		states[id] = 1
		stack = append(stack, id)
		for _, pin := range p.Layout[id].Ports {
			if pin.Direction == "in" {
				visit(p.Sources[Endpoint{id, pin.ID}][0])
			}
		}
		stack = stack[:len(stack)-1]
		states[id] = 2
	}
	for _, n := range g.Nodes {
		visit(n.ID)
	}
	for _, group := range g.Groups {
		for _, id := range group.Members {
			if p.Nodes[id].ID == "" {
				issue(id, "", "分组引用了不存在的节点")
			}
		}
	}
	for _, group := range g.Composites {
		for _, port := range group.Ports {
			pins := in
			if port.Direction == "out" {
				pins = out
			}
			for _, target := range port.Targets {
				pin := pins[target]
				if pin.Kind != port.Kind || !slices.Contains(group.Members, target[0]) {
					issue(target[0], target[1], "组合引脚失去内部目标")
				}
				if len(port.Targets) > 1 && (port.Kind != "data" || port.Direction != "in" || pins[port.Targets[0]].Type != pin.Type) {
					issue(target[0], target[1], "只能合并同类型数据输入")
				}
			}
		}
	}
	return p, issues
}

func (p *Plan) Label(id string) string { return cmp.Or(p.Layout[id].Name, id) }
