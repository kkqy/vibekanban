# VibeKanban 实施设计

本文把[产品需求](prd.md)落实到现有 Go 单体、SQLite 和内嵌 Web 界面。基线为仓库 `cf7090b` 的实现和 PRD 第 1 至 12 节。接口和运行实现以当前工作树为准，安装与使用见 [README](../README.md) 和[配置说明](configuration.md)。

**第一条交付链路**从手工新增一张未完成任务开始，默认开发蓝图调用项目代理，按结果移动卡片，在同一张卡上打开本次执行。把蓝图停用后再加卡，只有看板发生变化。参见[自动化测试](../internal/board/board_test.go)和[发行检查](../tools/smoke.mjs)。

## 阅读与分工

| 开工方向 | 直接使用的设计 | 可拿来联调或写测试的文件 |
| --- | --- | --- |
| 统一概念 | [领域词汇](../CONTEXT.md) · [产品验收](prd.md#12-验收示例) | [场景与工程验收](design/acceptance.md) · [本地联调记录](design/acceptance.md#本地联调记录) |
| 存储和升级 | [实体、事务、迁移与回退](design/data.md) | [SQLite 运行表](design/schema.sql) · [会话表](design/sessions.sql) |
| 蓝图编译和编辑 | [节点使用指南](design/nodes.md) · [类型、引脚、节点目录与组合](design/graph.md) | [默认开发](design/examples/default-development.json) · [切换审查模型](design/examples/review-agent.json) · [项目盘点](design/examples/inventory.json) · [并行审查](design/examples/parallel-review.json) · [任务讨论](design/examples/task-session.json) · [交付验收](design/examples/delivery.json) |
| 执行引擎 | [调度、汇合、交互、恢复与版本](design/runtime.md) | [执行验收](design/acceptance.md#交互执行与恢复) |
| 代理和工具 | [供应商、客户端、代理配置与扩展](design/agents.md) | [代理验收](design/acceptance.md#agent-调用与扩展) |
| HTTP 与 Web | [接口用法、页面和交互](design/web.md) | [OpenAPI 3.1 契约](design/openapi.yaml) |

## PRD 留白处的实施选择

下表将实现取舍集中列出，便于评审。涉及升级和重试的选择会直接影响使用体验。

| 事项 | 本设计采用的做法 | 依据与影响 |
| --- | --- | --- |
| 运行与存储 | 保留单进程，SQLite 步骤表兼作就绪队列，按执行保存检查点。HTTP 另设 `/api/v1`，SSE 通知后按需刷新 | 沿用单文件部署，工作区无需额外服务。一个数据目录同时运行一个实例 |
| 编辑器 | [X6 负责交互](design/web.md#画布实现)，图格式由产品定义。组合保留真实内部节点 ID | 保存、重开、回放不依赖画布内部状态。浏览器资源随程序发布 |
| 任务和调度 | 用户在执行期间仍可改卡。跨列变化和正文变化各发相应事件。Agent 取全局队列中最早可调度的一项 | 旧任务优先级留在历史。`VK_TIMEOUT` 改按一次外部调用计，长时间交互不会消耗调用时间 |
| 并发和版本 | 汇合输入使用独立队列，保留每次到达的步骤引用。重试时若原图已切版，用[不监听事件的历史副本](design/runtime.md#重试语义) | 每次汇合能取到对应批次的结果。旧流程可继续而不会改变当前图的生效版本 |
| 外部代理 | 看板统一管理供应商、客户端、代理配置和扩展，编排外部客户端，校验具名输出。模型请求、上下文和压缩归客户端 | 执行记录保留当时的供应商、方案和请求模型，不回放历史或虚构用量 |
| 旧库 | [逐状态迁移](design/data.md#迁移现有数据库)，旧排队、运行中任务回到未完成，待验收进入进行中，保留原工作区 | 旧记录缺少可复原的图和入口，升级不自动运行。新版有完整执行进度的队列正常恢复 |

## 从一张卡跟到一次执行

以「订单列表支持导出 CSV」为例。用户在项目 `p1` 新建未完成卡片，开发图 `dev` 当前生效 v1，项目默认代理来自「日常开发」。

| 顺序 | 谁负责 | 可观察结果 |
| --- | --- | --- |
| 1 | 看板命令 | 同一事务写入任务 42、添加事件 e1 和匹配入口的执行 r1。请求返回时卡片已经存在，界面可以打开 r1 |
| 2 | 解释器 | 入口读到 `source=user` 和 `after.status=todo`。判断成立，编辑任务 42 为 `doing`，产生状态变化事件 e2 |
| 3 | 调度与代理 | 取得全局调用名额后，读取项目当前代理。提示词只引用步骤 2 输出的任务标题、内容。调用期间可继续操作看板 |
| 4 | 蓝图动作 | 回复 `{"complete":true,"report":"已实现 CSV 导出"}` 走真出口，任务变为 `done`，记录完成时间，展示说明。明确返回假则移回 `todo` 并展示说明 |
| 5 | 历史与版本 | r1 记录节点输入输出及所用 v1。若运行中保存 v2、v3，后续触发继续用 v1。整张图空闲后直接生效 v3 |
| 异常 | 失败出口 | 启动失败或缺少 `complete` 时，调用节点保留错误和可得的原始回复，经失败线移回 `todo`。进程中断按[恢复规则](design/runtime.md#重启恢复)停在外部调用，不自动走补偿 |

盘点图创建的卡片也产生添加事件，开发图在步骤 2 走假出口结束。用户在卡片上执行「代码审查」只产生操作事件。只有蓝图上的写任务动作会进一步改变看板。这样可通过编辑蓝图改变策略，无须增改调度代码。

## 模块边界

```mermaid
flowchart LR
  UI["内嵌 Web"] -->|HTTP 命令与查询| HTTP["http.go"]
  HTTP --> Board["internal/board"]
  Board -->|装载、校验、求值、推进| Graph["internal/blueprint"]
  Board -->|短事务| DB[("board.db")]
  Board -->|事务外调用| Agent["internal/agent"]
  Agent --> External["外部 CLI、MCP"]
  Board -->|提交后通知| SSE["/api/stream"]
  SSE --> UI
```

| 现有位置 | 保留或复用 | 当前职责 |
| --- | --- | --- |
| [main.go](../main.go)、[http.go](../http.go) | 进程生命周期、配置、静态资源、鉴权、跨站写入限制、SSE | 按资源注册新路由，HTTP 只解码、调用用例和返回可定位的错误 |
| [store.go](../internal/board/store.go) | `Board` 作为用例入口，数据库连接、写入串行化、变更通知 | 启动依次迁移、恢复、调度。表中保存运行事实，内存只持有编译缓存、唤醒信号和取消句柄 |
| [tasks.go](../internal/board/tasks.go)、[execute.go](../internal/board/execute.go) | 任务读写入口、进程取消与全局并发额度 | 以任务变更、事件分发和执行推进取代按任务出队及固定分工。按 `runId` 停止，主、子代理均由图调用 |
| [workspace.go](../internal/board/workspace.go) | 旧工作树、文件和补丁查看 | 项目可以是普通目录，默认工作目录为项目自身。保留旧成果的读取路径 |
| [project_setup.go](../internal/board/project_setup.go) · [project-setup.js](../web/project-setup.js) | 新建、打开或克隆项目 | 浏览服务端目录，预览名称与路径，确认手填值冲突时的建议，准备目录后再登记项目 |
| [internal/blueprint](../internal/blueprint) | 纯 Go，输入是定义、类型目录和值 | 编译图、校验引脚、按需解释数据线、拼装提示词和校验具名输出。通过调用参数接收读取函数，不依赖 HTTP、SQL 或具体代理 |
| [internal/agent](../internal/agent) | 四种外部客户端、供应商接入、启动方案、导入器和工具连接 | 按原生方式启动进程并保留原始回复，支持独立调用 MCP 工具 |
| [web/](../web) | 原生模块、路由、表单与局部刷新 | 项目看板、图编辑器、执行画布、代理中心和待处理请求共用同一类型描述 |

[api.go](../api.go) 注册业务接口，由 `board` 负责认领和推进步骤。手工请求和蓝图指令共用同一写入用例，事务里回填真实结果后再推进。模板只引用普通节点，后端没有按模板名、中文名称或主子角色分流的分支。

### Go 调用边界

| 实施位置 | 关键入口 | 职责 |
| --- | --- | --- |
| [编译](../internal/blueprint/compile.go)和[引脚](../internal/blueprint/ports.go) | `Compile`、`Describe` | 保存时校验，运行时按版本缓存。建立事件入口、执行后继和数据来源索引 |
| [求值](../internal/blueprint/eval.go) | `ResolveInputs`、`Prompt`、`Outputs` | 对一次动作取参做缓存，保存函数取值轨迹，按类型解释回复 |
| [分发](../internal/board/events.go) | `dispatchEvent` | 与手工或自动写入共用事务。持久化触发快照，按生效版本创建执行和初始步骤 |
| [调度](../internal/board/scheduler.go)和[外部调用](../internal/board/external.go) | `claim`、`perform`、`local`、`external` | 认领后取参，执行本地动作，或在事务外启动代理与工具 |
| [推进](../internal/board/execute.go)和[重试](../internal/board/retry.go) | `advance`、`refresh`、`recoverRuns`、`Retry` | 在最新检查点上决定出口、汇合、遍历、整次状态及版本切换 |
| [嵌入资源](design/assets.go) | `Schema`、`Examples` | 直接嵌入同目录的建表脚本和图样例。新项目只安装开发和盘点两张图 |

## 实施批次

每批都产出一条可独立验证的路径。M1 到 M4 在开发构建和复制出的数据库上联调，发布切换放在 M5，避免半套引擎接管日常数据。

| 批次 | 依赖和改动 | 完成条件 |
| --- | --- | --- |
| M1 数据与手工看板 | 固定契约，落地表与迁移、项目管理、三列看板、独立归档、时间规则和历史读取。先让分发器在无监听时正常返回 | 新旧库都能启动，旧任务数量及原日志可核对。所有蓝图停用也能完整管理任务 |
| M2 第一条自动化 | 接 M1。实现图编译、事件匹配、版本指针、调用记录、调度、条件、任务动作、展示和代理接口。直接装载默认开发图 | 模拟代理分别返回真、假、格式错误和启动错误。通过上方链路及停用、重复入口、排队与切版测试 |
| M3 编排与协作 | 接 M2。增加项目类型与操作、变量、组合、分支、遍历、汇合、交互、停止重试和重启恢复。同步实现代理适配与扩展 | 运行盘点、切换模型、并行审查及拆分子任务。逐步重启后保留请求、变量、已到达信号和结果 |
| M4 可视化闭环 | 契约确定后可并行做表单、节点面板和画布。接 M2、M3 实现保存、实时状态、版本标识、历史回看和关联跳转 | 只用界面重新搭建五份样例，折叠、复制、改名、保存重开后仍可执行。验收矩阵中的场景都通过 |
| M5 升级和发行 | 接 M4。切换入口、移除旧调度写路径，更新说明、镜像构建和 CI，演练升级、回退 | 旧库只迁移一次，升级不调用代理。可执行文件、AppImage、Compose 都能离线加载画布并完成同一条模拟链路 |

## 发布与运维约束

- 保留独立 Go 二进制、Linux 两种架构 AppImage 和 GHCR 镜像。画布资源在构建前本地准备好，嵌入 `web`。用户无需 Node 构建环境或在线 CDN。
- [构建工作流](../.github/workflows/build.yml)继续校验 Go、浏览器脚本、Compose 和打包产物。检查范围涵盖蓝图子目录和本地打包依赖。保持 `GET /api/board` 的 `version` 供现有打包冒烟检查读取，另校验新版项目列表与画布资源。
- [Compose](../compose.yaml)保留 GHCR 地址、相对路径绑定和最小启动参数，其余选项继续注释并解释。默认挂载 `./data` 保存运行数据，挂载 `./projects` 保存项目，项目路径填写容器内可见路径。沿用单实例、单数据目录，无需增加外部队列、独立工作进程或新必填环境变量。
- `VK_CONCURRENCY` 只限制实际工作的 Agent，`VK_TIMEOUT` 计单次 Agent 或独立 MCP 调用，从开始调用到返回，不计排队、人机交互和汇合。`VK_DEFAULT_AGENT` 用于初始化项目默认配置。`VK_PROJECTS_DIR` 用于相对项目路径解析，普通目录同样可登记。
- 保持现有本机直连、远程凭据和跨站写入策略。页面、接口、实时流及成果下载沿用同一处理链。
