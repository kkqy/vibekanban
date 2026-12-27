package blueprint

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

type Port struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Direction string `json:"direction"`
	Kind      string `json:"kind"`
	Type      string `json:"type,omitempty"`
	Rule      Values `json:"rule,omitempty"`
}

type Descriptor struct {
	Kind     string `json:"kind"`
	Category string `json:"category"`
	Name     string `json:"name"`
	Ports    []Port `json:"ports"`
	Config   Values `json:"configSchema"`
}

var Events = map[string]string{
	"task.added": "任务添加", "task.edited": "任务编辑", "task.status": "任务状态变化",
	"task.archived": "任务归档", "task.restored": "任务恢复", "task.deleted": "任务删除",
}
var Names = map[string]string{
	"event.task": "任务事件", "event.operation": "操作事件",
	"constant": "常量", "variable.get": "读取变量", "variable.set": "写入变量",
	"project.name": "获取项目名称", "project.path": "获取项目路径", "project.description": "获取项目说明",
	"agent.default": "获取项目默认代理", "agent.profile": "读取代理配置",
	"file.read": "读取文件", "board.list": "获取任务看板", "task.get": "读取任务",
	"field": "读取属性", "struct.make": "构造结构体", "equals": "相等", "and": "并且", "or": "或者", "not": "取反", "math": "算术运算", "convert": "转换类型",
	"array.filter": "筛选数组", "array.at": "取数组项", "array.count": "数组计数",
	"task.create": "创建任务", "task.edit": "编辑任务", "task.archive": "归档任务", "task.restore": "恢复任务", "task.delete": "删除任务",
	"operation.emit": "触发项目操作", "branch": "判断", "fork": "并发", "join": "WaitGroup 汇合", "foreach": "遍历数组",
	"agent.call": "调用 Agent", "mcp.call": "调用 MCP 工具", "ui.show": "展示信息", "ui.input": "请求输入", "ui.choose": "请求选择",
}

func Library() []Descriptor {
	list := []Descriptor{}
	for kind := range Names {
		n := Node{Kind: kind, Config: Values{
			"type": "text", "of": "task", "path": []string{"title"}, "itemType": "task", "count": float64(2), "outputs": []string{"a", "b"},
		}}
		if kind == "math" {
			n.Config["type"] = "decimal"
		}
		d, _ := Describe(n, Graph{}, Catalog{})
		if d.Name == "" {
			d.Name = Names[kind]
		}
		list = append(list, d)
	}
	slices.SortFunc(list, func(a, b Descriptor) int { return strings.Compare(a.Kind, b.Kind) })
	return list
}

func Describe(n Node, g Graph, c Catalog) (Descriptor, error) {
	d := Descriptor{Kind: n.Kind, Name: Names[n.Kind], Category: "function", Ports: []Port{}, Config: Values{}}
	exec := func(dir, id, name string) {
		d.Ports = append(d.Ports, Port{ID: id, Direction: dir, Name: name, Kind: "exec"})
	}
	output := func(id, name, typ string) {
		d.Ports = append(d.Ports, Port{ID: id, Direction: "out", Kind: "data", Name: name, Type: typ})
	}
	input := func(id, name, typ string, def ...any) {
		r := Values{"optional": true}
		if len(def) > 0 {
			r = Values{"default": def[0]}
		}
		if custom, ok := n.Inputs[id]; ok {
			r = custom
		}
		d.Ports = append(d.Ports, Port{ID: id, Name: name, Direction: "in", Kind: "data", Type: typ, Rule: r})
	}
	param := func(f Field) {
		input(f.ID, f.Name, f.Type)
		if _, custom := n.Inputs[f.ID]; !custom {
			d.Ports[len(d.Ports)-1].Rule = f.Rule
		}
	}
	action := func() {
		d.Category = "action"
		exec("in", "in", "执行")
	}
	success := func() { exec("out", "next", "成功") }
	value := func(typ string) { output("value", "值", typ) }
	typ := n.Str("type")
	item := n.Str("itemType")
	switch n.Kind {
	case "event.task":
		d.Category = "event"
		exec("out", "next", "继续")
		if Events[n.Str("event")] == "" {
			return d, fmt.Errorf("请选择任务事件")
		}
		d.Name = Events[n.Str("event")]
		output("source", "来源", "enum:source")
		output("before", "变更前", "task")
		output("after", "变更后", "task")
	case "event.operation", "operation.emit":
		emit := n.Kind == "operation.emit"
		if emit {
			action()
			success()
		} else {
			d.Category = "event"
			exec("out", "next", "继续")
		}
		op, ok := c.Operation(n.Str("operationId"))
		if !ok || emit && op.Target != "project" {
			return d, fmt.Errorf("请选择当前项目的操作")
		}
		d.Name = op.Name
		if emit {
			d.Name = "触发 · " + op.Name
			output("eventId", "事件标识", "text")
		}
		if op.Target == "task" {
			output("task", "目标任务", "task")
		}
		for _, f := range op.Params {
			if emit {
				param(f)
			} else {
				output(f.ID, f.Name, f.Type)
			}
		}
	case "constant":
		d.Category = "constant"
		value(typ)
	case "variable.get", "variable.set":
		write := n.Kind == "variable.set"
		if write {
			action()
			success()
		} else {
			d.Category = "variable"
		}
		v, ok := g.Variable(n.Str("variableId"))
		if !ok {
			return d, fmt.Errorf("请选择本图变量")
		}
		d.Name = "读取" + v.Name
		if write {
			typ, err := c.FieldType(v.Type, n.Path(), true)
			if err != nil {
				return d, err
			}
			d.Name = "设置" + v.Name
			part := v.Type
			for _, key := range n.Path() {
				def, _ := c.Type(part)
				for _, f := range def.Fields {
					if f.ID == key {
						d.Name += "." + f.Name
						part = f.Type
						break
					}
				}
			}
			input("value", "新值", typ)
		}
		value(v.Type)
	case "project.name", "project.path", "project.description":
		value("text")
	case "agent.default", "agent.profile":
		value("agent")
	case "file.read":
		input("path", "相对路径", "text")
		value("text")
	case "board.list":
		input("includeArchived", "包含归档", "bool", false)
		value("task[]")
	case "task.get":
		input("id", "任务编号", "int")
		value("task")
	case "field":
		of := n.Str("of")
		input("value", "对象", of)
		t, err := c.FieldType(of, n.Path(), false)
		if err != nil || len(n.Path()) == 0 {
			return d, fmt.Errorf("请选择读取的属性")
		}
		value(t)
	case "struct.make":
		def, ok := c.Type(typ)
		if !ok || def.Kind != "struct" {
			return d, fmt.Errorf("请选择结构体")
		}
		for _, f := range def.Fields {
			input(f.ID, f.Name, f.Type)
		}
		value(typ)
	case "equals", "and", "or", "math":
		if n.Kind == "and" || n.Kind == "or" {
			typ = "bool"
		}
		input("left", "左值", typ)
		input("right", "右值", typ)
		if n.Kind == "math" {
			value(typ)
		} else {
			value("bool")
		}
	case "not":
		input("value", "输入", "bool")
		value("bool")
	case "convert":
		input("value", "输入", n.Str("of"))
		value(typ)
	case "array.at", "array.count", "array.filter":
		input("items", "数组", item+"[]")
		switch n.Kind {
		case "array.at":
			input("index", "下标", "int", float64(0))
			value(item)
		case "array.count":
			value("int")
		case "array.filter":
			t, err := c.FieldType(item, n.Path(), false)
			if err != nil {
				return d, err
			}
			input("value", "等于", t)
			value(item + "[]")
		}
	case "task.create", "task.edit", "task.archive", "task.restore", "task.delete":
		action()
		success()
		if n.Kind != "task.create" {
			input("task", "目标任务", "task")
		}
		if n.Kind == "task.create" || n.Kind == "task.edit" {
			input("title", "标题", "text")
			if n.Kind == "task.create" {
				input("content", "内容", "text", "")
				input("status", "状态", "enum:status", "todo")
			} else {
				input("content", "内容", "text")
				input("status", "状态", "enum:status")
			}
		}
		output("task", "任务", "task")
	case "branch":
		action()
		input("condition", "条件", "bool")
		exec("out", "yes", "真")
		exec("out", "no", "假")
	case "fork":
		action()
		labels := Decode[[]string](n.Config["outputs"])
		if len(labels) < 2 {
			return d, fmt.Errorf("并发至少需要两条分支")
		}
		for i, id := range labels {
			exec("out", id, fmt.Sprintf("分支 %d", i+1))
		}
	case "join":
		d.Category = "action"
		count := Decode[int](n.Config["count"])
		if count < 1 {
			return d, fmt.Errorf("请输入汇合路数")
		}
		for i := range count {
			exec("in", fmt.Sprintf("in%d", i), fmt.Sprintf("输入 %d", i+1))
		}
		exec("out", "next", "继续")
	case "foreach":
		action()
		input("items", "数组", item+"[]")
		exec("out", "body", "逐项执行")
		exec("out", "done", "遍历完成")
		output("item", "当前项", item)
		output("index", "下标", "int")

	case "agent.call":
		action()
		success()
		input("agent", "代理", "agent", Values{"resolve": "projectAgent"})
		input("model", "模型", "text")
		input("prompt", "提示词", "text")
		input("sessionId", "会话标识", "text")
		input("mcpIds", "MCP 服务", "text[]")
		input("skillIds", "技能", "text[]")
		for _, f := range n.Fields("args") {
			param(f)
		}
		for _, f := range n.Fields("outputs") {
			output(f.ID, f.Name, f.Type)
		}
		output("raw", "原始回复", "text")
		output("sessionId", "会话标识", "text")
	case "mcp.call":
		action()
		success()
		in, _ := n.Config["inputSchema"].(Values)
		properties, _ := in["properties"].(Values)
		bindings := Decode[map[string]string](n.Config["inputTypes"])
		keys := make([]string, 0, len(properties))
		for k := range properties {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, key := range keys {
			prop, _ := properties[key].(Values)
			name := cmp.Or(Text(prop["title"]), key)
			typ := cmp.Or(bindings[key], ToolType(prop))
			if typ == "text" && prop["type"] != "string" {
				name += " · JSON"
			}
			input(key, name, typ)
		}
		out, _ := n.Config["outputSchema"].(Values)
		value(cmp.Or(n.Str("outputType"), ToolType(out)))
		output("raw", "原始结果", "text")
	case "ui.show":
		action()
		success()
		input("text", "内容", "text", "")
	case "ui.input", "ui.choose":
		action()
		success()
		exec("out", "cancel", "取消")
		input("prompt", "提示语", "text", "")
		if n.Kind == "ui.input" {
			for _, f := range n.Fields("fields") {
				output(f.ID, f.Name, f.Type)
			}
		} else {
			input("items", "候选项", item+"[]")
			if n.Config["multiple"] == true {
				item += "[]"
			}
			output("selected", "所选内容", item)
		}
	default:
		return d, fmt.Errorf("未知节点 %s", n.Kind)
	}
	if d.Category == "action" && n.Kind != "join" && n.Kind != "fork" {
		exec("out", "fail", "失败")
		output("error", "错误信息", "text")
	}
	if n.Label != "" && n.Kind != "event.operation" {
		d.Name = n.Label
	}
	return d, nil
}

func ToolType(schema Values) string {
	switch schema["type"] {
	case "integer":
		return "int"
	case "number":
		return "decimal"
	case "boolean":
		return "bool"
	case "array":
		elem, _ := schema["items"].(Values)
		if elem["type"] == "string" || ToolType(elem) != "text" {
			return ToolType(elem) + "[]"
		}
	}
	return "text"
}
