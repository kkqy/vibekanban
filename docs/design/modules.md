# 扩展蓝图节点

模块把一组节点的名称、引脚、执行、配置、类型和帮助放在一起。它随 Go 程序编译，单文件、AppImage 和容器使用相同的注册表。系统设置中的开关控制所有项目。增加模块需要重新构建程序，已安装的模块可以在线配置和启停。

## 使用 Git 模块

在「系统设置 → 模块管理」检查 Git 是否可用。蓝图编辑器的「Git」分组提供五个只读动作。

| 节点 | 数据用法 |
| --- | --- |
| 获取 Git 状态 | 将「无变更」接入判断，或取已暂存、未暂存、未跟踪的文件列表 |
| 查看工作区差异 | 默认比较工作区与暂存区，基准版本填 `HEAD` 可覆盖已暂存的修改 |
| 查看暂存区差异 | 只看已暂存内容，可指定基准版本 |
| 对比两个版本 | 提供起始和结束版本，输出可连接到「展示 Git 补丁」 |
| 获取提交记录 | 默认最近 10 条。配置排列顺序后，将「提交详情」接到「遍历数组」，对每一项读取作者、标题、日期和提交号 |

「获取提交记录」保留 `entries` 和 `text`，新增 `commits`，类型为 `struct:git.commit[]`。旧图未设置 `order` 时按原顺序查询，选择拓扑顺序时使用 `topo`。模块类型的定义只读，值可用于普通蓝图变量和数据连线。

## 添加模块

参考 [Git 模块](../../internal/modules/git/git.go) 和 [接口定义](../../internal/nodemodule/module.go)。新建 `internal/modules/<模块名>`，将该包的 `Module()` 加入[注册表](../../internal/modules/modules.go)的 `builtins`。使用独立的模块标识作为节点和自定义类型的前缀，保持已发布的节点、字段和引脚标识稳定。节点库、属性编辑、类型列表、帮助和调度共用这些定义。

下面是一个只在本地解释 HTTP 状态码的数据节点示例，无需网络连接。示例未注册到发行版。

```go
package httpinfo

import (
	_ "embed"
	"net/http"

	nm "github.com/kkqy/vibekanban/internal/nodemodule"
)

//go:embed help.json
var help []byte

func Module() nm.Module {
	return nm.Module{
		ID: "http", Name: "HTTP", Version: "1.0.0", Icon: "blocks",
		Description: "解释 HTTP 状态码。", Help: help,
		Nodes: []nm.Node{{
			Kind: "http.statusText", Name: "读取状态说明",
			Inputs: []nm.Field{{
				ID: "code", Name: "状态码", Type: "int", Required: true,
				Rule: nm.Values{"default": float64(200)},
			}},
			Outputs: []nm.Field{{ID: "value", Name: "说明", Type: "text"}},
			Evaluate: func(inputs, config nm.Values) (any, error) {
				return http.StatusText(int(inputs["code"].(float64))), nil
			},
		}},
	}
}
```

在同目录添加 `help.json`。引脚、分类和节点名称由系统生成，正文按 `kind` 关联。

```json
{
  "http.statusText": {
    "summary": "根据 HTTP 状态码读取英文说明。",
    "usage": ["输入整数状态码，未知状态码返回空文本。"],
    "example": "将 404 接到状态码，说明输出 Not Found。",
    "keywords": ["HTTP", "状态码"],
    "related": ["ui.show"]
  }
}
```

## 接口约定

- `Evaluate` 是同步数据节点，只有一个 `value` 输出。同一动作取参期间复用求值结果。只进行纯计算。
- `Execute` 是可重复的只读查询。引擎添加执行入口、成功和失败出口以及错误信息。查询使用传入的 `context.Context` 响应取消和超时。运行目录、执行和步骤标识由引擎提供。模块返回数据或错误，引擎负责类型检查、记录和推进。
- 输入和输出使用蓝图的值表示，数值为 `float64`，数组为 `[]any`，对象为 `nm.Values`。运行时数据声明为引脚。`Required` 表示取值后仍为空时报告错误，`Rule` 可提供默认值。
- `Node.Config` 描述随蓝图版本保存的固定选项。`Module.Settings` 描述实例设置，执行动作时读取。两者支持文本和单选，缺省使用 `Default`。设置会显示在管理页面，只适合普通配置。`Check` 用于快速检查本机依赖。
- `Types` 提供只读结构体和枚举。`Icon` 取自[图标库](../../web/icons.js)，单个节点可以覆盖模块图标。

引擎负责事件入口、调度、并发、等待和恢复。查询在求值阶段中断后可以重跑，因此这个接口暂不承载提交、推送等有副作用的操作。

## 验证

运行 `go test ./internal/blueprint ./internal/modules/...` 检查定义、引脚、类型和模块自身的行为。运行 `go test -run 'TestModule|TestNodeHelpCoversLibrary' . ./internal/board` 检查文档覆盖、模块状态和调度。通用表单和节点库用例在 [modules.test.mjs](../../tools/web/modules.test.mjs)。

用同一张蓝图验证模块停用和恢复。模块管理列出生效版和最新保存版的引用。新事件只看生效版，停用期间的事件不会补发。已开始的执行可以继续，历史记录仍可查看。
