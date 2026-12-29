package blueprint

import (
	"cmp"
	"fmt"
	"maps"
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
	Menu     *Menu  `json:"menu,omitempty"`
}

// ValueType 读取函数、变量或 MCP 工具已编译的 value 输出类型。
func (d Descriptor) ValueType() string {
	idx := slices.IndexFunc(d.Ports, func(pin Port) bool { return pin.Direction == "out" && pin.ID == "value" })
	return d.Ports[idx].Type
}

var Events = map[string]string{
	"task.added": "任务添加", "task.edited": "任务编辑", "task.status": "任务状态变化",
	"task.archived": "任务归档", "task.restored": "任务恢复", "task.deleted": "任务删除",
	"document.created": "文档创建", "document.edited": "文档编辑", "document.moved": "文档移动",
	"document.deleted": "文档删除", "document.restored": "文档恢复",
}

func Describe(n Node, g Graph, c Catalog) (Descriptor, error) {
	d := Descriptor{Kind: n.Kind, Name: nodeNames[n.Kind], Category: "function", Ports: []Port{}, Config: Values{}}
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
	conditions := Decode[[]Condition](n.Config["conditions"])
	conditionPins := func() error {
		for i, test := range conditions {
			origin := item
			if n.Kind == "branch" {
				origin = test.Type
				input(test.ID+".left", fmt.Sprintf("条件 %d 左值", i+1), origin)
			}
			t, e := c.FieldType(origin, test.Path, false)
			if e != nil {
				return e
			}
			if test.ID == "" || !validComparison(t, test.Op) {
				return fmt.Errorf("请检查第 %d 个条件的字段及比较方式", i+1)
			}
			input(test.ID+".right", fmt.Sprintf("条件 %d 比较值", i+1), t)
		}
		return nil
	}
	switch n.Kind {
	case "event.task", "event.document":
		d.Category = "event"
		exec("out", "next", "继续")
		target := strings.TrimPrefix(n.Kind, "event.")
		event := n.Str("event")
		if Events[event] == "" || !strings.HasPrefix(event, target+".") {
			return d, fmt.Errorf("请选择%s", d.Name)
		}
		d.Name = Events[event]
		if src := n.Str("source"); src != "" && c.Check("enum:source", src) != nil {
			return d, fmt.Errorf("请检查事件来源")
		}
		if target == "task" {
			for _, field := range []string{"status", "beforeStatus"} {
				if filter := n.Str(field); filter != "" && c.Check("enum:status", filter) != nil {
					return d, fmt.Errorf("请检查任务事件过滤条件")
				}
			}
		}
		output("source", "来源", "enum:source")
		output("before", "变更前", target)
		output("after", "变更后", target)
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
		if !ok {
			return d, fmt.Errorf("请选择当前项目的操作")
		}
		d.Name = op.Name
		if emit {
			d.Name = "触发「" + op.Name + "」"
			output("eventId", "事件标识", "text")
		}
		if op.Target == "task" || op.Target == "document" {
			target, _ := c.Type(op.Target)
			if emit {
				input(op.Target, "目标"+target.Name, op.Target)
			} else {
				output(op.Target, "目标"+target.Name, op.Target)
			}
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
	case "session.agent":
		input("session", "会话", "session")
		value("agent")
	case "task.session.get", "task.session.set", "task.session.remove":
		if n.Kind != "task.session.get" {
			action()
			success()
		}
		input("task", "目标任务", "task")
		input("name", "会话名称", "text")
		switch n.Kind {
		case "task.session.get":
			output("value", "会话", "session")
		case "task.session.set":
			input("session", "会话", "session")
			output("session", "会话", "session")
		}
	case "task.history", "task.results":
		input("task", "目标任务", "task")
		if n.Kind == "task.history" {
			value("struct:taskRun[]")
		} else {
			value("struct:taskResult[]")
		}
	case "task.note":
		action()
		success()
		input("task", "目标任务", "task")
		input("text", "记录内容", "text")
		input("files", "关联文件", "text[]")
		output("text", "记录内容", "text")
		output("files", "关联文件", "text[]")
	case "board.stats":
		input("includeArchived", "包含归档", "bool", false)
		value("struct:boardStats")
	case "run.info":
		value("struct:runInfo")
	case "file.list", "file.search":
		input("directory", "目录", "text", ".")
		input("pattern", "文件名模式", "text", "*")
		input("recursive", "包含子目录", "bool", true)
		if n.Kind == "file.search" {
			input("query", "搜索文本", "text")
			input("caseSensitive", "区分大小写", "bool", true)
		}
		value("text[]")
	case "file.exists":
		input("path", "相对路径", "text")
		value("bool")
	case "file.write", "file.append":
		action()
		success()
		input("path", "相对路径", "text")
		input("text", "内容", "text")
		output("path", "文件路径", "text")
		output("bytes", "写入字节数", "int")
	case "git.status":
		action()
		success()
		output("branch", "当前分支", "text")
		output("clean", "无变更", "bool")
		output("files", "变更文件", "text[]")
		output("staged", "已暂存", "text[]")
		output("unstaged", "未暂存", "text[]")
		output("untracked", "未跟踪", "text[]")
	case "git.diff":
		action()
		success()
		input("from", "起始版本", "text")
		input("to", "结束版本", "text")
		input("staged", "仅暂存区", "bool", false)
		input("path", "文件路径", "text")
		output("diff", "差异", "text")
	case "git.log":
		action()
		success()
		input("count", "提交数量", "int", float64(10))
		input("path", "文件路径", "text")
		output("entries", "提交记录", "text[]")
		output("text", "提交摘要", "text")
	case "project.command":
		action()
		exec("out", "next", "通过")
		exec("out", "notPassed", "未通过")
		output("code", "退出码", "int")
		output("stdout", "标准输出", "text")
		output("stderr", "错误输出", "text")
	case "file.read":
		input("path", "相对路径", "text")
		value("text")
	case "board.list":
		input("includeArchived", "包含归档", "bool", false)
		value("task[]")
	case "document.list", "document.search", "task.documents":
		switch n.Kind {
		case "document.list":
			input("folderId", "目录标识", "text")
		case "document.search":
			input("query", "搜索文本", "text")
		case "task.documents":
			input("task", "目标任务", "task")
		}
		value("document[]")
	case "document.read", "document.create", "document.edit", "document.append", "document.move", "document.delete", "task.document.link", "task.document.unlink":
		action()
		success()
		if n.Kind != "document.create" {
			input("document", "目标文档", "document")
		}
		output("document", "文档", "document")
		switch n.Kind {
		case "document.read":
			output("content", "正文", "text")
			output("version", "版本", "int")
		case "document.create":
			input("title", "标题", "text")
			input("content", "正文", "text", "")
			input("folderId", "目录标识", "text", "")
		case "document.edit":
			input("baseVersion", "原版本", "int")
			input("title", "新标题", "text")
			input("content", "新正文", "text")
			exec("out", "conflict", "版本冲突")
		case "document.append":
			input("content", "追加内容", "text")
		case "document.move":
			input("folderId", "目标目录标识", "text")
			input("beforeId", "排在此文档之前", "text")
		case "task.document.link", "task.document.unlink":
			input("task", "目标任务", "task")
		}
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
		if !ok || def.Kind != "struct" || typ == "document" {
			return d, fmt.Errorf("请选择结构体")
		}
		for _, f := range def.Fields {
			input(f.ID, f.Name, f.Type)
		}
		value(typ)

	case "equals", "compare", "and", "or":
		if n.Kind == "and" || n.Kind == "or" {
			typ = "bool"
		}
		if n.Kind == "compare" && !validComparison(typ, n.Str("op")) {
			return d, fmt.Errorf("该类型不支持所选比较方式")
		}
		input("left", "左值", typ)
		input("right", "右值", typ)
		value("bool")
	case "not":
		input("value", "输入", "bool")
		value("bool")
	case "provided", "empty":
		if n.Kind == "empty" && typ != "text" && !strings.HasSuffix(typ, "[]") {
			return d, fmt.Errorf("请选择文本或数组")
		}
		input("value", "输入", typ)
		value("bool")
	case "between", "random":
		if !slices.Contains([]string{"int", "decimal"}, typ) {
			return d, fmt.Errorf("请选择数值类型")
		}
		if n.Kind == "between" {
			input("value", "输入", typ)
			value("bool")
		} else {
			value(typ)
		}
		input("min", "下限", typ, float64(0))
		input("max", "上限", typ, float64(100))
	case "select":
		input("condition", "条件", "bool")
		input("yes", "为真时", typ)
		input("no", "为假时", typ)
		value(typ)
	case "pick", "switch":
		actionNode := n.Kind == "switch"
		if actionNode {
			action()
		}
		input("key", "匹配值", n.Str("keyType"))
		cases, err := n.Cases(c)
		if err != nil {
			return d, err
		}
		for _, m := range cases {
			if actionNode {
				exec("out", "case."+m.ID, m.Name)
			} else {
				input("case."+m.ID, m.Name, typ)
			}
		}
		if actionNode {
			exec("out", "other", "其他")
		} else {
			input("other", "其他", typ)
			value(typ)
		}
	case "coalesce", "array.make", "array.merge", "text.concat":
		count := Decode[int](n.Config["count"])
		if count < 1 {
			return d, fmt.Errorf("至少需要一个输入")
		}
		inType := typ
		switch n.Kind {
		case "array.make":
			inType, typ = item, item+"[]"
		case "array.merge":
			inType, typ = item+"[]", item+"[]"
		case "text.concat":
			inType, typ = "text", "text"
			input("separator", "分隔符", "text", "")
		}
		for i := range count {
			input(fmt.Sprintf("item%d", i), fmt.Sprintf("输入 %d", i+1), inType)
		}
		value(typ)
	case "math":
		if !slices.Contains([]string{"int", "decimal"}, typ) {
			return d, fmt.Errorf("请选择数值类型")
		}
		input("left", "左值", typ)
		switch n.Str("op") {
		case "abs", "round", "floor", "ceil", "trunc":
			d.Ports[0].Name = "数值"
		case "add", "sub", "mul", "div", "mod", "pow", "min", "max":
			input("right", "右值", typ)
		default:
			return d, fmt.Errorf("请检查算术运算类型")
		}
		value(typ)
	case "convert":
		if c.HasSession(typ) || c.HasSession(n.Str("of")) {
			return d, fmt.Errorf("会话只能通过连线传递，请使用「获取会话代理」读取代理")
		}
		input("value", "输入", n.Str("of"))
		value(typ)
	case "text.format":
		for _, f := range n.Fields("args") {
			param(f)
		}
		value("text")
	case "text.join":
		input("items", "文本数组", "text[]")
		input("separator", "分隔符", "text", "\n")
		value("text")
	case "text.trim", "text.split", "text.contains", "text.replace", "text.slice", "text.length", "text.match":
		input("text", "文本", "text")
		switch n.Kind {
		case "text.trim":
			value("text")
		case "text.split":
			input("separator", "分隔符", "text", "\n")
			value("text[]")
		case "text.contains":
			input("part", "查找内容", "text")
			value("bool")
		case "text.replace":
			input("old", "查找内容", "text")
			input("new", "替换为", "text", "")
			value("text")
		case "text.slice":
			input("start", "起始下标", "int", float64(0))
			input("length", "长度", "int")
			value("text")
		case "text.length":
			value("int")
		case "text.match":
			input("pattern", "正则表达式", "text")
			value("text[]")
		}
	case "time.now":
		value("text")
	case "time.format", "time.add", "time.diff":
		input("time", "时间", "text")
		switch n.Kind {
		case "time.format":
			input("layout", "时间格式", "text", "2006-01-02 15:04:05")
			value("text")
		case "time.add":
			input("seconds", "增减秒数", "decimal")
			value("text")
		case "time.diff":
			input("end", "结束时间", "text")
			value("decimal")
		}
	case "array.at", "array.count", "array.filter", "array.append", "array.remove", "array.contains", "array.find", "array.unique", "array.sort", "array.slice", "array.project", "array.diff", "array.intersect":
		input("items", "数组", item+"[]")
		t, err := c.FieldType(item, n.Path(), false)
		if err != nil {
			return d, err
		}
		result := item + "[]"
		switch n.Kind {
		case "array.count":
			result = "int"
		case "array.at":
			input("index", "下标", "int", float64(0))
			result = item
		case "array.filter", "array.find":
			if len(conditions) > 0 {
				if err := conditionPins(); err != nil {
					return d, err
				}
			} else {
				input("value", "等于", t)
			}
			if n.Kind == "array.find" {
				result = item
				if n.Str("result") == "index" {
					result = "int"
				}
			}
		case "array.append":
			input("value", "元素", item)
		case "array.remove":
			if n.Str("by") == "index" {
				input("index", "下标", "int", float64(0))
			} else {
				input("value", "移除值", t)
			}
		case "array.contains":
			input("value", "查找值", t)
			result = "bool"
		case "array.sort":
			def, _ := c.Type(t)
			if !slices.Contains([]string{"text", "int", "decimal", "bool"}, t) && def.Kind != "enum" {
				return d, fmt.Errorf("请选择可排序的字段")
			}
		case "array.slice":
			input("start", "起始下标", "int", float64(0))
			input("length", "长度", "int")
		case "array.project":
			if len(n.Path()) == 0 {
				return d, fmt.Errorf("请选择要提取的属性")
			}
			result = t + "[]"
		case "array.diff", "array.intersect":
			input("other", "对照数组", item+"[]")
		}
		value(result)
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
		if len(conditions) == 0 {
			input("condition", "条件", "bool")
		} else if err := conditionPins(); err != nil {
			return d, err
		}
		exec("out", "yes", "真")
		exec("out", "no", "假")
	case "fork":
		action()
		labels := Decode[[]string](n.Config["outputs"])
		if len(labels) < 2 {
			return d, fmt.Errorf("并发至少需要两条分支")
		}
		names := Decode[map[string]string](n.Config["names"])
		for i, id := range labels {
			exec("out", id, cmp.Or(names[id], fmt.Sprintf("分支 %d", i+1)))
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
	case "while", "for":
		action()
		if n.Kind == "while" {
			input("condition", "继续条件", "bool")
		} else {
			input("start", "起始值", "int", float64(0))
			input("end", "结束值（含）", "int")
			input("step", "步长", "int", float64(1))
		}
		exec("out", "body", "循环体")
		exec("out", "done", "循环结束")
		output("index", "当前序号", "int")
	case "break", "continue":
		action()
	case "delay", "wait":
		action()
		success()
		if n.Kind == "wait" {
			input("condition", "条件", "bool")
			input("interval", "检查间隔（秒）", "decimal", float64(1))
		} else {
			input("seconds", "延时（秒）", "decimal", float64(1))
		}
	case "once":
		action()
		exec("in", "reset", "重置")
		exec("out", "next", "首次执行")
		exec("out", "skipped", "已执行")
		exec("out", "reset", "已重置")
	case "gate":
		action()
		exec("in", "open", "打开")
		exec("in", "close", "关闭")
		exec("in", "toggle", "切换")
		exec("out", "next", "放行")
		exec("out", "closed", "未放行")
		exec("out", "changed", "已设置")
		output("open", "已打开", "bool")
	case "end":
		action()
		input("reason", "结束原因", "text", "")
	case "foreach":
		action()
		input("items", "数组", item+"[]")
		exec("out", "body", "逐项执行")
		exec("out", "done", "遍历完成")
		output("item", "当前项", item)
		output("index", "下标", "int")

	case "agent.call", "session.continue":
		action()
		success()
		if n.Kind == "agent.call" {
			input("agent", "代理", "agent", Values{"resolve": "projectAgent"})
			input("model", "模型", "text")
		} else {
			input("session", "会话", "session")
		}
		input("prompt", "提示词", "text")
		if n.Kind == "agent.call" {
			input("mcpIds", "MCP 服务", "text[]")
			input("skillIds", "技能", "text[]")
			input("directory", "工作目录", "text")
			// 旧版本的文本引脚从未产生会话。只保留已被旧图引用的端点，历史版本仍可编译。
			legacy := Endpoint{n.ID, "sessionId"}
			_, oldInput := n.Inputs["sessionId"]
			oldOutput := false
			for _, edge := range g.Edges {
				oldInput = oldInput || edge.To == legacy
				oldOutput = oldOutput || edge.From == legacy
			}
			for _, group := range g.Composites {
				for _, port := range group.Ports {
					if slices.Contains(port.Targets, legacy) {
						oldInput = oldInput || port.Direction == "in"
						oldOutput = oldOutput || port.Direction == "out"
					}
				}
			}
			if oldInput {
				input("sessionId", "旧会话标识", "text")
			}
			if oldOutput {
				output("sessionId", "旧会话标识", "text")
			}
		}
		input("timeout", "超时秒数", "int")
		for _, f := range n.Fields("args") {
			param(f)
		}
		output("session", "会话", "session")
		for _, f := range n.Fields("outputs") {
			if c.HasSession(f.Type) {
				return d, fmt.Errorf("请使用节点的会话输出，回复字段不能生成会话")
			}
			output(f.ID, f.Name, f.Type)
		}
		output("raw", "原始回复", "text")
	case "mcp.call":
		action()
		success()
		in, _ := n.Config["inputSchema"].(Values)
		properties, _ := in["properties"].(Values)
		bindings := Decode[map[string]string](n.Config["inputTypes"])
		for _, key := range slices.Sorted(maps.Keys(properties)) {
			prop, _ := properties[key].(Values)
			name := cmp.Or(Text(prop["title"]), key)
			typ := cmp.Or(bindings[key], toolType(prop))
			if typ == "text" && prop["type"] != "string" {
				name += "（JSON）"
			}
			input(key, name, typ)
		}
		out, _ := n.Config["outputSchema"].(Values)
		outputType := cmp.Or(n.Str("outputType"), toolType(out))
		if c.HasSession(outputType) {
			return d, fmt.Errorf("工具返回值不能生成会话")
		}
		value(outputType)
		output("raw", "原始结果", "text")
	case "ui.confirm", "ui.buttons", "debug.break":
		action()
		input("prompt", "提示语", "text", "")
		if n.Kind == "debug.break" {
			exec("out", "next", "继续")
			input("value", "观察值", typ)
		} else {
			if n.Kind == "ui.confirm" {
				exec("out", "confirm", "确认")
				exec("out", "reject", "拒绝")
				output("confirmed", "已确认", "bool")
			} else {
				buttons := Decode[[]Member](n.Config["buttons"])
				if len(buttons) == 0 {
					return d, fmt.Errorf("请添加按钮")
				}
				for _, btn := range buttons {
					if btn.ID == "" || strings.TrimSpace(btn.Name) == "" {
						return d, fmt.Errorf("请填写按钮名称")
					}
					exec("out", "button."+btn.ID, btn.Name)
				}
				output("selected", "所选按钮", "text")
			}
			exec("out", "cancel", "取消")
		}
	case "ui.diff":
		action()
		success()
		input("title", "标题", "text", "变更对比")
		if n.Str("mode") == "patch" {
			input("diff", "差异", "text")
		} else {
			input("before", "修改前", "text", "")
			input("after", "修改后", "text", "")
		}
	case "debug.log":
		action()
		success()
		input("label", "标题", "text", "")
		input("value", "数据", typ)
		output("value", "数据", typ)
	case "debug.error":
		action()
		input("message", "错误信息", "text", "主动报错")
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
	if d.Category == "action" && !slices.Contains([]string{"join", "fork", "once", "gate", "end", "debug.error", "ui.confirm", "ui.buttons", "debug.break", "break", "continue"}, n.Kind) {
		label := "失败"
		if n.Kind == "project.command" {
			label = "执行失败"
		}
		exec("out", "fail", label)
		output("error", "错误信息", "text")
	}
	// 保留原始复合输出，展开的字段各有稳定引脚，仍复用同一次求值。
	base := d.Ports
	for _, extra := range n.Expand {
		i := slices.IndexFunc(base, func(p Port) bool { return p.ID == extra.Port && p.Direction == "out" && p.Kind == "data" })
		if i < 0 || len(extra.Path) == 0 {
			return d, fmt.Errorf("请检查展开的属性来源")
		}
		t := base[i].Type
		var keys []string
		for _, key := range extra.Path {
			def, _ := c.Type(t)
			j := slices.IndexFunc(def.Fields, func(f Field) bool { return f.ID == key })
			if j < 0 {
				return d, fmt.Errorf("找不到展开的属性 %s", key)
			}
			keys = append(keys, def.Fields[j].Name)
			t = def.Fields[j].Type
		}
		name := strings.Join(keys, ".")
		if extra.Port != "value" {
			name = base[i].Name + "." + name
		}
		output(extra.ID, name, t)
	}
	if n.Label != "" && n.Kind != "event.operation" {
		d.Name = n.Label
	}
	return d, nil
}

func toolType(schema Values) string {
	switch schema["type"] {
	case "integer":
		return "int"
	case "number":
		return "decimal"
	case "boolean":
		return "bool"
	case "array":
		elem, _ := schema["items"].(Values)
		typ := toolType(elem)
		if elem["type"] == "string" || typ != "text" {
			return typ + "[]"
		}
	}
	return "text"
}
