# 扩展蓝图节点与业务模块

模块把一组节点的名称、引脚、执行、配置、类型和帮助放在一起。它随 Go 程序编译，单文件、AppImage 和容器使用相同的注册表。系统设置中的开关控制所有项目。增加模块需要重新构建程序，已安装的模块可以在线配置和启停。

## 使用 Agent 模块

在「系统设置 → 模块管理 → Agent」可以进入「Agent 调用」「代理中心」和「供应商」，并按项目查看受影响的蓝图。客户端、供应商、MCP 和技能共用此开关。原有节点仍分布在「代理和工具」和「任务管理」中。

| 场景 | 节点 |
| --- | --- |
| 新对话、续接与交接 | 调用 Agent、继续会话、生成交接内容 |
| 选择已有配置 | 获取项目默认代理、读取代理配置、获取会话代理 |
| 任务中的命名会话 | 获取任务会话、设置任务会话、移除任务会话 |
| 直接调用工具 | 调用 MCP 工具 |

「调用 Agent」接受代理并开启新会话，「继续会话」使用原绑定。模型上下文由外部客户端管理。详见[代理接入](agents.md)。

## 使用 Git 模块

在「系统设置 → 模块管理」检查 Git 是否可用。蓝图编辑器的「Git」分组提供五个查询动作和五个[任务工作区节点](nodes.md#用项目测试和独立审查验收开发结果)。打开任务工作区、获取任务改动、请求人工验收、合并任务工作区、移除已合并工作区均沿用宿主步骤记录。

| 节点 | 数据用法 |
| --- | --- |
| 获取 Git 状态 | 将「无变更」接入判断，或取已暂存、未暂存、未跟踪的文件列表 |
| 查看工作区差异 | 默认比较工作区与暂存区，基准版本填 `HEAD` 可覆盖已暂存的修改 |
| 查看暂存区差异 | 只看已暂存内容，可指定基准版本 |
| 对比两个版本 | 提供起始和结束版本，输出可连接到「展示 Git 补丁」 |
| 获取提交记录 | 默认最近 10 条。配置排列顺序后，将「提交详情」接到「遍历数组」，对每一项读取作者、标题、日期和提交号 |

「获取提交记录」保留 `entries` 和 `text`，新增 `commits`，类型为 `struct:git.commit[]`。旧图未设置 `order` 时按原顺序查询，选择拓扑顺序时使用 `topo`。模块类型的定义只读，值可用于普通蓝图变量和数据连线。

## 使用文件系统、项目命令和项目文档

| 模块 | 蓝图能力 | 设置和数据 |
| --- | --- | --- |
| [文件系统](../../internal/modules/filesystem/nodes.go) | 读取、列举、判断存在、搜索名称和内容、写入、追加，共 7 个节点 | 从当前项目目录读写。停用后仍可通过「项目文件」手动编辑 |
| [项目命令](../../internal/modules/command/nodes.go) | 执行项目命令，按通过、未通过、执行失败三个出口分流 | 在「项目设置」按项目管理程序、参数、工作目录和时限。非零退出码走「未通过」，启动失败或超时走「执行失败」 |
| [项目文档](../../internal/modules/document/nodes.go) | 11 个文档管理节点、5 个文档变更事件、文档操作事件和触发文档操作，共 18 个节点 | 目录、正文、版本和任务关联保存在看板数据库。读取正文固定本次快照，编辑冲突走「版本冲突」 |

开关对所有项目生效。模块管理会同时检查运行版本和最新保存版本的节点，执行时按生效版本判断依赖。停用后保留配置和数据，已启动的执行继续，相关蓝图暂停接收新事件。恢复时不补发事件。项目命令和文档会随项目备份恢复，工作目录中的文件仍需另外备份。

## 添加普通节点模块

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

引擎负责事件入口、调度、等待和恢复。`Execute` 查询在求值阶段中断后可以重跑，请勿用它执行提交、推送等有副作用的操作。

## 添加业务模块

需要管理页面、数据存储、外部调用或会话时，参考 [Agent 定义](../../internal/modules/agents/nodes.go)和[模块服务](../../internal/modules/agents/service/service.go)。定义只包含共享元数据，服务为每个看板实例单独创建。

1. 在 `Module` 声明 `Pages` 和 `Schema`。页面按路径、名称和图标声明。省略 `Scope` 表示全局页面，`project` 表示项目侧栏页面，`project-settings` 表示项目设置入口。建表脚本使用 `CREATE TABLE IF NOT EXISTS`，在启动事务中执行，停用不删除表。写入通过看板的事务入口完成。
2. 在[看板初始化](../../internal/board/store.go)中绑定[服务回调](../../internal/modhost/service.go)。使用 `Read` 读取数据，`Write` 在步骤事务中写入，`Invoke` 在事务外调用客户端或工具。只登记用到的回调。服务接收看板上下文，关闭时通过 `Wait` 等待后台任务结束。
3. 选择节点的 `Runtime`。`read` 是按需求值的读取，`write` 是事务动作，`call` 使用代理调用名额和提示词模板，`tool` 用于 MCP 工具，`invoke` 用于写文件和执行命令等外部动作。`workspace` 由宿主按执行路径维护任务工作区，`handoff` 根据上游调用生成交接请求。两者在[宿主动作表](../../internal/board/external.go)登记。读取和外部动作共享项目快照。`SessionInput` 标识需要串行续接的会话引脚。`Dynamic` 生成动态引脚，`Validate` 校验节点配置。
4. 长任务在产生外部影响前调用 `Action.Begin` 持久化请求，使用 `Log` 上报进度。可设置 `Commit` 将会话等结果与步骤一同提交。服务重启后，已开始外部调用的步骤沿用[中断恢复规则](runtime.md)。
5. 需要自定义出口时在 `Node.Exits` 声明出口标识和名称。事务节点通过 `Mutation.Exit` 指定分支，可附带诊断。外部动作设置 `Action.Exit`。两者默认走 `next`。
6. `event` 节点声明来源及变更前后的快照引脚。模块与写入共用事务派发事件，宿主统一按来源、蓝图版本和监听入口调度。使用 `operation` 注册操作事件或触发操作，宿主根据项目的操作参数生成动态引脚。
7. 在模块的 `Register` 中[登记接口](../../internal/modules/agents/service/routes.go)。`GET /api/v1/modules/pages` 返回已启用页面。在[前端入口表](../../web/modules.js)按路径登记异步加载函数。节点使用通用表单时声明 `Config`，需要专门编辑器时通过 `Editor` 标记并在编辑器中接入。

停用只限制新工作。管理接口保留 GET 读取，写操作返回 HTTP 409。旧蓝图可继续查看和编辑，当时已经启动的执行仍可完成，包括其中尚未到达的会话节点。恢复后不补发停用期间的事件。

## 验证

运行 `go test ./internal/blueprint ./internal/modules/...` 检查定义、引脚、类型和模块自身的行为。运行 `go test -run 'TestModule|TestNodeHelpCoversLibrary' . ./internal/board` 检查文档覆盖、模块状态和调度。通用表单和节点库用例在 [modules.test.mjs](../../tools/web/modules.test.mjs)。

用同一张蓝图验证模块停用和恢复。模块管理列出生效版和最新保存版的引用。新事件只看生效版，停用期间的事件不会补发。已开始的执行可以继续，历史记录仍可查看。
