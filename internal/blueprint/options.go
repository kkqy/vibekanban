package blueprint

import (
	"slices"

	"github.com/kkqy/vibekanban/internal/modules"
)

// ConfigOption 只描述固定选项。引脚、目录和节点配置决定的动态选项由编辑器生成。
type ConfigOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type ConfigSchema map[string][]ConfigOption

// 描述符的选项只读。草稿共用空表，序列化仍保留空对象。
var noOptions = ConfigSchema{}

var (
	numberTypes = []ConfigOption{{"int", "整数"}, {"decimal", "小数"}}
	orderTypes  = slices.Concat([]ConfigOption{{"text", "文本"}}, numberTypes)
	equalityOps = []ConfigOption{{"eq", "等于"}, {"ne", "不等于"}}
	orderOps    = []ConfigOption{{"lt", "小于"}, {"le", "小于等于"}, {"gt", "大于"}, {"ge", "大于等于"}}
	textOps     = []ConfigOption{{"contains", "包含"}, {"starts", "开头是"}, {"ends", "结尾是"}}
)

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
	options := map[string]ConfigSchema{
		"ui.show": {"format": {{"markdown", "Markdown"}, {"plain", "纯文本"}}},
	}
	comparisonOps := slices.Concat(equalityOps, orderOps, textOps)
	for _, kind := range []string{"array.filter", "array.find", "array.findIndex"} {
		options[kind] = ConfigSchema{"op": comparisonOps}
	}
	for _, kind := range []string{"between", "random", "math.add", "math.sub", "math.mul", "math.div", "math.mod", "math.pow", "math.min", "math.max", "math.abs"} {
		options[kind] = ConfigSchema{"type": numberTypes}
	}
	for _, op := range orderOps {
		options["compare."+op.Value] = ConfigSchema{"type": orderTypes}
	}
	source := eventFilters("enum:source", "操作")
	status := eventFilters("enum:status", "")
	for kind := range nodeNames {
		target, before, after := eventSnapshots(kind)
		if target == "" {
			continue
		}
		filters := ConfigSchema{"source": source}
		if target == "task" {
			if before != "" {
				filters["beforeStatus"] = status
			}
			if after != "" {
				filters["status"] = status
			}
		}
		options[kind] = filters
	}
	for _, m := range modules.All() {
		for _, n := range m.Nodes {
			if n.Runtime == "event" {
				options[n.Kind] = ConfigSchema{"source": source}
			}
		}
	}
	return options
}()
