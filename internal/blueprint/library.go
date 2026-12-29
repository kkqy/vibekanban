package blueprint

import (
	"maps"
	"slices"
	"strings"
)

// Menu 只用于创建节点。组样式与执行类别分开，例如「任务管理」也包含读取会话的函数。
type Menu struct {
	Group  string `json:"group"`
	Style  string `json:"style"`
	Order  int    `json:"order"`
	Open   bool   `json:"open,omitempty"`
	Preset Values `json:"preset,omitempty"`
}

type nodeEntry struct {
	kind, name string
	preset     Values
}

// 声明顺序即菜单顺序。绑定当前项目、变量或拖线引脚的值由编辑器生成。
var nodeGroups = []struct {
	name, style string
	open        bool
	entries     []nodeEntry
}{
	{"事件入口", "event", true, []nodeEntry{
		{"event.operation", "操作事件", nil},
		{"event.task", "任务事件", nil},
		{"event.document", "文档事件", nil},
	}},
	{"任务管理", "action", true, []nodeEntry{
		{"task.create", "创建任务", nil},
		{"task.edit", "编辑任务", nil},
		{"task.archive", "归档任务", nil},
		{"task.restore", "恢复任务", nil},
		{"task.delete", "删除任务", nil},
		{"task.note", "追加任务记录", nil},
		{"task.session.get", "获取任务会话", nil},
		{"task.session.set", "设置任务会话", nil},
		{"task.session.remove", "移除任务会话", nil},
	}},
	{"文档管理", "action", false, []nodeEntry{
		{"document.list", "获取文档列表", nil},
		{"document.search", "搜索文档", nil},
		{"task.documents", "获取任务关联文档", nil},
		{"document.read", "读取文档", nil},
		{"document.create", "创建文档", nil},
		{"document.edit", "编辑文档", nil},
		{"document.append", "追加文档", nil},
		{"document.move", "移动文档", nil},
		{"document.delete", "删除文档", nil},
		{"task.document.link", "关联任务文档", nil},
		{"task.document.unlink", "解除任务文档关联", nil},
	}},
	{"交互和调试", "action", false, []nodeEntry{
		{"ui.show", "展示信息", Values{"format": "markdown"}},
		{"ui.diff", "展示差异", Values{"mode": "pair"}},
		{"ui.confirm", "请求确认", nil},
		{"ui.input", "请求输入", nil},
		{"ui.choose", "请求选择", Values{"itemType": "task", "multiple": false}},
		{"ui.buttons", "自定义按钮", Values{"buttons": []Values{{"id": "first", "name": "接受修改"}, {"id": "second", "name": "继续修改"}}}},
		{"debug.log", "输出调试信息", Values{"type": "text"}},
		{"debug.break", "断点", Values{"type": "text"}},
		{"debug.error", "主动报错", nil},
	}},
	{"控制流程", "action", false, []nodeEntry{
		{"branch", "判断", nil},
		{"switch", "多路分支", Values{"keyType": "enum:status"}},
		{"fork", "并发", Values{"outputs": []string{"a", "b"}}},
		{"join", "WaitGroup 汇合", Values{"count": 2}},
		{"foreach", "遍历数组", Values{"itemType": "task"}},
		{"for", "次数循环", nil},
		{"while", "条件循环", nil},
		{"break", "跳出循环", nil},
		{"continue", "继续循环", nil},
		{"delay", "延时", nil},
		{"wait", "等待条件", nil},
		{"once", "执行一次", nil},
		{"gate", "开关", nil},
		{"end", "主动结束", nil},
	}},
	{"代理和工具", "action", false, []nodeEntry{
		{"agent.call", "调用 Agent", Values{"args": []Field{}, "outputs": []Field{}, "template": []Values{}}},
		{"session.continue", "继续会话", Values{"args": []Field{}, "outputs": []Field{}, "template": []Values{}}},
		{"session.agent", "获取会话代理", nil},
		{"mcp.call", "调用 MCP 工具", nil},
		{"agent.default", "获取项目默认代理", nil},
		{"agent.profile", "读取代理配置", nil},
	}},
	{"触发操作", "action", false, []nodeEntry{
		{"operation.emit", "触发操作", nil},
	}},
	{"变量", "variable", true, []nodeEntry{
		{"variable.get", "读取变量", nil},
		{"variable.set", "写入变量", nil},
	}},
	{"项目和文件", "function", true, []nodeEntry{
		{"project.name", "获取项目名称", nil},
		{"project.path", "获取项目路径", nil},
		{"project.description", "获取项目说明", nil},
		{"board.list", "获取任务看板", nil},
		{"board.stats", "获取项目任务统计", nil},
		{"task.get", "读取任务", nil},
		{"task.history", "获取任务执行记录", nil},
		{"task.results", "获取任务成果", nil},
		{"run.info", "获取当前执行信息", nil},
		{"file.read", "读取文件", nil},
		{"file.list", "获取项目文件列表", nil},
		{"file.exists", "文件是否存在", nil},
		{"file.search", "搜索项目文件", Values{"by": "name"}},
	}},
	{"开发工具", "action", false, []nodeEntry{
		{"file.write", "写入文件", nil},
		{"file.append", "追加文件", nil},
		{"git.status", "获取 Git 状态", nil},
		{"git.diff", "获取 Git 差异", nil},
		{"git.log", "获取提交记录", nil},
		{"project.command", "执行项目命令", nil},
	}},
	{"常量", "constant", true, []nodeEntry{
		{"constant", "常量", nil},
	}},
	{"比较和选择", "function", false, []nodeEntry{
		{"compare", "比较", Values{"type": "text", "op": "eq"}},
		{"equals", "相等", Values{"type": "text"}},
		{"and", "并且", nil},
		{"or", "或者", nil},
		{"not", "取反", nil},
		{"provided", "是否提供", Values{"type": "text"}},
		{"select", "条件选择", Values{"type": "text"}},
		{"empty", "是否为空", Values{"type": "text"}},
		{"between", "范围判断", Values{"type": "decimal"}},
		{"pick", "多路选择", Values{"type": "text", "keyType": "enum:status"}},
		{"coalesce", "取首个有效值", Values{"type": "text", "count": 2}},
		{"convert", "转换类型", Values{"of": "int", "type": "text"}},
	}},
	{"文本", "function", false, []nodeEntry{
		{"text.format", "格式化文本", Values{"args": []Field{}, "template": []Values{}}},
		{"text.concat", "拼接文本", Values{"count": 2}},
		{"text.split", "拆分文本", nil},
		{"text.join", "合并文本数组", nil},
		{"text.contains", "包含文本", nil},
		{"text.replace", "替换文本", nil},
		{"text.slice", "截取文本", nil},
		{"text.length", "文本长度", nil},
		{"text.trim", "去除首尾空白", nil},
		{"text.match", "正则匹配", nil},
	}},
	{"数组", "function", false, []nodeEntry{
		{"array.make", "构造数组", Values{"itemType": "task", "count": 2}},
		{"array.append", "追加元素", Values{"itemType": "task"}},
		{"array.merge", "合并数组", Values{"itemType": "task", "count": 2}},
		{"array.remove", "移除元素", Values{"itemType": "task", "by": "value"}},
		{"array.contains", "数组包含", Values{"itemType": "task"}},
		{"array.find", "查找元素", Values{"itemType": "task", "result": "item"}},
		{"array.filter", "筛选数组", Values{"itemType": "task"}},
		{"array.unique", "数组去重", Values{"itemType": "task"}},
		{"array.sort", "数组排序", Values{"itemType": "task"}},
		{"array.slice", "数组切片", Values{"itemType": "task"}},
		{"array.project", "提取属性", Values{"itemType": "task"}},
		{"array.diff", "数组差集", Values{"itemType": "task"}},
		{"array.intersect", "数组交集", Values{"itemType": "task"}},
		{"array.count", "数组计数", Values{"itemType": "task"}},
		{"array.at", "取数组项", Values{"itemType": "task"}},
	}},
	{"数学和时间", "function", false, []nodeEntry{
		{"math", "算术运算", Values{"type": "decimal", "op": "add"}},
		{"random", "随机数", Values{"type": "int"}},
		{"time.now", "当前时间", nil},
		{"time.format", "格式化时间", nil},
		{"time.add", "时间加减", nil},
		{"time.diff", "时间差", nil},
	}},
	{"读取属性", "function", false, []nodeEntry{
		{"field", "读取属性", nil},
	}},
	{"构造结构体", "function", false, []nodeEntry{
		{"struct.make", "构造结构体", nil},
	}},
}

var nodeNames = func() map[string]string {
	names := map[string]string{}
	for _, group := range nodeGroups {
		for _, node := range group.entries {
			names[node.kind] = node.name
		}
	}
	return names
}()

func Library() []Descriptor {
	// 为依赖蓝图或项目的节点提供完整的示例引脚。示例不会写入菜单预设。
	graph := Graph{Variables: []Variable{{ID: "result", Name: "结果", Type: "text"}}}
	catalog := Catalog{Operations: []Operation{{
		ID: "discuss", Name: "讨论需求", Target: "task",
		Params: []Field{{ID: "question", Name: "问题", Type: "text", Rule: Values{"default": ""}}},
	}}}
	list := make([]Descriptor, 0, len(nodeNames))
	for _, group := range nodeGroups {
		for _, node := range group.entries {
			config := Values{
				"type": "text", "itemType": "task",
				"count": 2, "keyType": "enum:status",
			}
			maps.Copy(config, node.preset)
			switch node.kind {
			case "event.task":
				config["event"] = "task.edited"
			case "event.document":
				config["event"] = "document.edited"
			case "event.operation", "operation.emit":
				config["operationId"] = "discuss"
			case "variable.get", "variable.set":
				config["variableId"] = "result"
			case "ui.input":
				config["fields"] = []Field{{ID: "reply", Name: "回答", Type: "text"}}
			case "field", "array.sort", "array.project":
				config["of"], config["path"] = "task", []string{"title"}
			case "array.find", "array.filter":
				config["path"] = []string{"status"}
			case "struct.make":
				config["type"] = "agent"
			}
			d, _ := Describe(Node{Kind: node.kind, Config: config}, graph, catalog)
			d.Name = node.name
			if options := nodeOptions[node.kind]; options != nil {
				d.Config = options
			}
			d.Menu = &Menu{Group: group.name, Style: group.style, Order: len(list), Open: group.open, Preset: node.preset}
			list = append(list, d)
		}
	}
	// 接口保持按种类排列，编辑器另按菜单顺序展示。
	slices.SortFunc(list, func(a, b Descriptor) int { return strings.Compare(a.Kind, b.Kind) })
	return list
}
