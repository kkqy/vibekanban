package blueprint

import "slices"

// ConfigOption 只描述固定选项。引脚、目录和节点配置决定的动态选项由编辑器生成。
type ConfigOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type ConfigSchema map[string][]ConfigOption

// 描述符的选项只读。草稿共用空表，序列化仍保留空对象。
var noOptions = ConfigSchema{}

var (
	taskEvents = []ConfigOption{
		{"task.added", "任务添加"}, {"task.edited", "任务编辑"}, {"task.status", "任务状态变化"},
		{"task.archived", "任务归档"}, {"task.restored", "任务恢复"}, {"task.deleted", "任务删除"},
	}
	documentEvents = []ConfigOption{
		{"document.created", "文档创建"}, {"document.edited", "文档编辑"}, {"document.moved", "文档移动"},
		{"document.deleted", "文档删除"}, {"document.restored", "文档恢复"},
	}
	numberTypes = []ConfigOption{{"int", "整数"}, {"decimal", "小数"}}
	binaryOps   = []ConfigOption{
		{"add", "加法"}, {"sub", "减法"}, {"mul", "乘法"}, {"div", "除法"},
		{"mod", "取余"}, {"pow", "幂"}, {"min", "最小值"}, {"max", "最大值"},
	}
	unaryOps = []ConfigOption{
		{"abs", "绝对值"}, {"round", "四舍五入"}, {"floor", "向下取整"}, {"ceil", "向上取整"}, {"trunc", "截去小数"},
	}
	equalityOps    = []ConfigOption{{"eq", "等于"}, {"ne", "不等于"}}
	orderOps       = []ConfigOption{{"lt", "小于"}, {"le", "小于等于"}, {"gt", "大于"}, {"ge", "大于等于"}}
	textOps        = []ConfigOption{{"contains", "包含"}, {"starts", "开头是"}, {"ends", "结尾是"}}
	conditionLogic = []ConfigOption{{"all", "全部满足"}, {"any", "满足任意一个"}}
)

var Events = func() map[string]string {
	names := map[string]string{}
	for _, event := range slices.Concat(taskEvents, documentEvents) {
		names[event.Value] = event.Label
	}
	return names
}()

func hasOption(options []ConfigOption, value string) bool {
	return slices.ContainsFunc(options, func(o ConfigOption) bool { return o.Value == value })
}

func eventFilters(typ, suffix string) []ConfigOption {
	def, _ := Catalog{}.Type(typ)
	options := []ConfigOption{{"", "不限"}}
	for _, member := range def.Members {
		options = append(options, ConfigOption{Text(member.Value), member.Name + suffix})
	}
	return options
}

var nodeOptions = func() map[string]ConfigSchema {
	source := eventFilters("enum:source", "操作")
	status := eventFilters("enum:status", "")
	return map[string]ConfigSchema{
		"event.task":     {"event": taskEvents, "source": source, "beforeStatus": status, "status": status},
		"event.document": {"event": documentEvents, "source": source},
		"between":        {"type": numberTypes},
		"random":         {"type": numberTypes},
		"math":           {"type": numberTypes, "op": slices.Concat(binaryOps, unaryOps)},
		"compare":        {"op": slices.Concat(equalityOps, orderOps, textOps)},
		"branch":         {"logic": conditionLogic},
		"array.filter":   {"logic": conditionLogic},
		"array.find":     {"logic": conditionLogic, "result": {{"item", "第一个匹配项"}, {"index", "首个匹配下标，未找到时返回 -1"}}},
		"array.remove":   {"by": {{"value", "按值移除所有匹配项"}, {"index", "按下标移除一项"}}},
		"file.search":    {"by": {{"name", "文件名"}, {"content", "文件内容"}}},
		"ui.diff":        {"mode": {{"pair", "修改前和修改后"}, {"patch", "Git 差异文本"}}},
		"ui.show":        {"format": {{"markdown", "Markdown"}, {"plain", "纯文本"}}},
	}
}()
