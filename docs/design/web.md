# HTTP 契约和 Web 交互

[设计总览](../design.md) · [OpenAPI 契约](openapi.yaml) · [画布数据格式](graph.md) · [执行生命周期](runtime.md)

## 接口边界

管理资源使用 `/api/v1` 前缀。请求和响应以 [OpenAPI 3.1 文件](openapi.yaml)为准，按[规范](https://spec.openapis.org/oas/v3.1.0.html)描述参数和结构。常规查询或更新返回 200，创建资源返回 201，异步触发和重试返回 202。到达 HTTP 成功状态只表示命令已经提交，执行结论从运行记录读取。

[外部应用](../open-api.md)使用 `/api/open/v1` 和独立的 Bearer 密钥。调用状态按 `callId` 查询。下载使用响应中对应文件的 `downloadUrl`，与查询调用使用相同的应用身份。管理端与开放端的下载地址各自使用对应的身份验证。

| 流程 | 请求顺序 | 客户端处理 |
| --- | --- | --- |
| 登录与退出 | `POST /auth/login`、`GET /auth/session`、`POST /auth/logout` | 登录、退出返回 204。浏览器自动发送会话 Cookie。仅远程用户显示退出入口 |
| 外部应用 | `GET /apps`、`POST /apps`、`PUT /apps/{appId}`、`POST /apps/{appId}/rotate` | 仅在创建或重置时展示密钥 |
| 开放设置与试调 | `GET /operations/{operationId}/access`、`PUT /operations/{operationId}/access`、`POST /operations/{operationId}/test-call` | 管理员选择入口和应用，按当前接口示例发起真实调用 |
| 结果与产物 | `GET /projects/{projectId}/calls`、`GET /calls/{callId}`、`GET /projects/{projectId}/artifacts` | 在「执行记录」查看进度、关联执行和任务，下载已发布的文件 |
| 模块管理 | `GET /modules`、`GET /modules/pages`、`PUT /modules/{moduleId}` | [模块面板](../../web/modules.js)与节点配置共用字段定义。页面按作用范围进入全局导航、项目侧栏或[项目设置](../../web/modules/command.js)。可从引用列表进入蓝图，模块不可用时原节点和连线仍可查看 |
| 系统设置 | `GET /settings` 和 `PUT /settings` | 独立于项目。完整保存运行设置，后台通知不覆盖未提交的表单 |
| 存储与清理 | `GET /storage?days=…` → `POST /storage/cleanup` | 传 0 仅统计，省略按系统设置。按正整数天数预览，确认后提交相同的 `days`，展示实际删除量 |
| 项目备份与恢复 | `GET /projects/{projectId}/backup`、`POST /projects/restore` | 下载 JSON。恢复时先显示文件中的项目和数量，提交 `backup, name, path`，缺失的代理配置由用户选择后通过 `profileBindings` 传入。成功后切换到新项目 |
| 密钥 | `GET /settings/keys`，`PUT` 或 `DELETE /settings/keys/{name}` | 只显示名称、是否已保存和是否有同名环境变量。值只在写入请求中出现 |
| 版本管理 | `POST /providers/{providerId}/versions`，`POST /providers/{providerId}/install` 或 `POST /providers/{providerId}/install/cancel` | 启动和取消操作返回 202。安装期间客户端页单独读取 `GET /providers` 更新进度和日志，结束后各页同步客户端状态 |
| 项目和看板 | `GET /projects` → `GET /projects/{projectId}/board`，按需读 `/catalog` | 按返回顺序分列，标题区显示项目说明或路径及固定操作。卡片上的进度和请求数单独展示 |
| 项目文件 | `GET /projects/{projectId}/files`、`GET / PUT /projects/{projectId}/file`、`GET /projects/{projectId}/media` | `path` 相对于项目目录。按需展开文件树，文本用 `text` 保存，媒体通过独立资源地址加载 |
| Go 格式化 | `POST /format/go` | 请求和响应均使用 `text`。只处理传入的源码或语句，不访问项目目录 |
| 网页预览 | `POST /projects/{projectId}/web-preview` | 提交根目录、已有主机名和完整草稿，使用返回的 `host` 打开网站。预览不写入项目文件 |
| 任务 | `POST /projects/{projectId}/tasks`，`GET / PATCH / DELETE /tasks/{taskId}` | 写入响应含 `events[]` 及非删除时的最新任务。无匹配入口时仍显示卡片，归档用 `archived`，移动用 `status, beforeId`。默认详情的 `results[]` 包含每条成果的输出和步骤链接，`sessions[]` 列出按名称关联的会话。除成果页外，抽屉用 `?summary=true` 获取 `resultCount` 并省去 `results[]`，其余字段不变 |
| 定义 | `GET /projects/{projectId}/catalog`，`POST /projects/{projectId}/types` 或 `/operations`，按定义 ID 更新 | `listenerCount` 统计匹配的生效入口。新增操作后立即刷新节点面板，定义本身不触发 |
| 项目文档 | `GET / POST /projects/{projectId}/documents`、`GET / PATCH /projects/{projectId}/documents/{id}`，目录对应 `document-folders` | 列表只读元数据，详情含正文和任务关联。编辑或恢复历史传 `baseVersion`，409 时保留草稿并提示对比 |
| 版本与导出 | 文档下的 `GET versions`、`GET versions/{version}`、`GET download` 和项目下的 `GET documents/export` | 对比时才取对应版本的正文。单篇用 Markdown，全部用 ZIP。导入由浏览器读取本机 Markdown 并逐篇创建 |
| 触发 | `POST /operations/{operationId}/trigger` → `GET /events/{eventId}` | 项目操作只传参数，任务和文档操作分别带 `taskId`、`documentId`。每次触发用独立事件页，按入口列出结果，点击进入该次执行 |
| 编辑 | `GET /nodes`、`GET /types`、项目目录、`GET /blueprints/{blueprintId}`，提交到 `POST /projects/{projectId}/validate` 和 `POST /blueprints/{blueprintId}/versions` | 不传版本取最新保存版。保存时提交 `graph, baseVersion`，成功后读回 `activeVersion, savedVersion, busy, activeRuns` |
| 编辑器运行状态 | `GET /blueprints/{blueprintId}/active-steps?version=…` | 编辑中的版本正在运行时，按步骤编号升序一次取齐活动步骤的编号、执行、节点、阶段及可选的请求编号和唤醒时间。版本预览不查实时状态，单次执行画布使用该次执行的步骤 |
| 版本历史 | `GET /blueprints/{blueprintId}/versions` → `GET /blueprints/{blueprintId}?version=…` | 按版本号倒序，选择查看版本与对比基准。恢复沿用新增版本接口 |
| 开发验收模板 | `POST /projects/{projectId}/verification-blueprint` | 提交名称、测试命令 ID、可选审查代理配置 ID 和修复次数，进入停用的[验收蓝图](nodes.md#用项目测试和独立审查验收开发结果) |
| 变量 | `GET /blueprints/{blueprintId}/variables`，按变量 ID `PATCH`，或 `POST …/reset` | 返回改完的完整值。只更新实时面板，保留未保存的图 |
| 执行画布 | `GET /runs/{runId}?summary=true` → `GET /blueprints/{blueprintId}?version=…` | 按 `run.version` 读取当时的蓝图，用 `canvasSteps` 标记节点状态。停止、重试作用于该 `runId` |
| 执行步骤 | `GET /runs/{runId}/steps` → `GET /runs/{runId}/steps/{stepId}` | 展开时间线时读取一页。选择具体到达后读取输入、输出和日志。`#run/{runId}/{stepId}` 可直接定位历史步骤 |
| 停止整条事件链 | `POST /events/{eventId}/stop` | 执行画布确认停止范围后提交，按 `stopped` 提示停止次数。单次停止仍用执行 ID |
| 运行监控 | `GET /monitor` | 用 `projectId, state, offset` 按项目、状态和位置查询，每页 50 个步骤。省略项目时查看全部项目 |
| 交互 | `GET /requests?summary=true` → `GET /requests/{requestId}` → `POST /requests/{requestId}/answer` | 页面刷新只取待办摘要。打开回答窗口才按 ID 获取原始候选项、表单、按钮或断点值。关闭抽屉只离开页面，点击取消才发送决定 |
| 供应商 | `GET / POST /suppliers`、`GET / PUT / DELETE /suppliers/{supplierId}` | 独立维护地址、密钥和协议。可一次录入新密钥，编辑时只显示引用名。保存后读取 `missingKey`、`refreshError` 和可用模型 `catalog` |
| 模型目录 | `POST /suppliers/{supplierId}/models/refresh`、`PUT /suppliers/{supplierId}/models` | 刷新请求只提交供应商 ID。编辑模型时提交 `defaultModel` 和手工参数 `models`，保留自动目录。按标识或显示名称筛选模型 |
| 应用供应商 | `POST /suppliers/{supplierId}/apply` | 按派生的 `clients` 限定可选客户端和代理配置。批量设置客户端默认值与配置引用，选填指定模型 |
| 客户端 | `GET /providers`、`PUT /providers/{providerId}/supplier`、`PUT /providers/{providerId}/launches` | `protocols` 表示客户端原生支持的协议。分别更换默认供应商和启动方案，也可恢复原生设置 |
| 代理配置 | `GET / POST /profiles`、`PUT /profiles/{profileId}` | 选择客户端后限定可用供应商、启动方案和模型建议，跟随默认时提示当前实际选择。项目默认使用 `PATCH /projects/{projectId}` 更新 |
| MCP 和 Skills | `GET / POST /extensions`、`GET / PUT / DELETE /extensions/{extensionId}`、`PUT /extensions/activation` | 列表只读摘要，打开编辑器才读详情。单条与批量开关提交客户端和所选 ID。按项目查询独立工具签名仍用 `POST /extensions/{extensionId}/tools` |

「供应商」使用 `#suppliers` 和 `#suppliers/{supplierId}`，原 `#agents/suppliers` 链接跳转到新页面。「代理中心」使用 `#agents`、`#agents/clients`、`#extensions` 和 `#extensions/skills` 四个页签。两处均可在创建项目前使用。按名称和客户端筛选，扩展全选仅选当前结果。新建及更改配置均由后端通知已打开的页面。

「多协议网关」和「CLIProxyAPI」可预填四种协议，后者还预填 `http://127.0.0.1:8317`。用户只勾选供应商本身支持的协议。表单根据选择预览原生直连或按次转接。保存后以服务端的 `clients` 为准，`protocol` 表示供应商实际协议，仅在转接时显示从 `clientProtocol` 到 `protocol` 的方向。编辑时只提交例外设置 `overrides`，不提交派生的 `clientProtocol`。OpenCode 可在已选协议中切换，其他客户端缺少原生协议时转接到主要协议。

`POST /projects/{projectId}/ports` 接收 `{"graph":…}`，逐个生成草稿节点的引脚，可以附加历史 `catalog` 快照以还原该次执行的定义。草稿未完成时仍返回可生成的引脚。检查和保存时再完整编译，报告节点与连线问题。

`GET /nodes` 中的 `menu.preset` 只用于创建节点。`configSchema` 按配置字段列出有序的固定选项，每项包含 `value` 和 `label`。卡片、手册与[配置面板](../../web/blueprint/node-config.js)共用相应选项，项目操作、变量、类型联动和[调用参数](../../web/blueprint/call-config.js)仍由专用控件处理。加载历史图时保留原配置。

菜单项按节点种类生成。操作按项目、任务和文档目标分别生成入口与触发项。拖入变量后可选择读写整值或读写某一属性，每次只放置一个节点。把数组输出拖到空白处时，候选项可同时包含「请求单选」和「请求多选」，由作者选择需要的返回类型。

执行详情默认仍返回全部 `steps` 和分支。指定 `summary=true` 时，`canvasSteps` 包含每个节点最后一次到达、每个动作及其错误来源最近的错误、所有未完成的步骤。按步骤编号去重，`branches` 只列活动分支。`stepCount` 和 `errorCount` 统计整次执行。`unhandledStepIds` 只列仍未处理的失败步骤。只剩汇合等待且有该类失败时，执行画布提供分支重试。

[执行时间线](../../web/blueprint/replay.js)和节点的到达记录各自分页。默认读最新 50 步，按编号升序显示。用首项的 `before` 或末项的 `after` 翻页，`after=0` 跳到最早，`around` 定位到指定步骤。编号可能不连续，以 `hasBefore` 和 `hasAfter` 判断能否翻页。`errors=true` 查看所有带错误的步骤，含已处理的错误。`nodeId` 同时匹配到达节点和出错的上游节点，组合使用执行当时的成员。实时更新时，正在查看旧步骤的用户留在原位置，点击「最新」可重新跟随。

`GET /runs` 支持 `projectId, blueprintId, taskId, eventId, status, from, to` 组合查询，时间按创建时间左闭右开。`GET /events` 用于按操作分组。按创建时间和 ID 倒序，`limit` 默认 50，返回的 `nextCursor` 原样传到下一页 `cursor`，省略表示到末尾。一个事件的不同入口及其重试在同一组内显示。通过 `parentRunId, parentStepId, childEventIds` 双向查看蓝图间的触发关系。`rootId, depth` 表示根事件和当前深度。

「执行记录 → 运行监控」按步骤统计当前执行中、排队、等待，以及最近 24 小时受阻、失败的步骤。等待原会话释放的续接计入排队。已由失败出口处理的错误仍可查，已中断步骤计入失败。列表优先展示未结束步骤，可跳到具体执行位置。

在选定的项目范围内，按客户端汇总最近 24 小时结束且有调用报告的步骤。显示调用次数、累计耗时、已上报的词元总数和覆盖情况。自动修正逐轮计数，例如三轮中两轮有用量，覆盖情况为 2/3。没有上报时显示未提供。切换步骤状态不改变这份统计。

### 客户端模型设置

代理配置、蓝图中的自定义代理、启动方案和供应商「按客户端调整」共用[模型字段](../../web/model-options.js)。主模型沿用代理与启动方案的 `model`、供应商客户端例外的 `models[0]`。专属选项保存在各层可选的 `modelOptions`，留空表示继承。切换客户端时分别保留表单草稿，保存时只提交所选客户端的字段。

| 客户端 | 专属设置 |
| --- | --- |
| Codex | 推理强度从 `minimal` 到 `ultra`，选项标明原生标识和继承来源。实际可用档位由模型决定 |
| Claude Code | Haiku、Sonnet、Opus、子代理、备用模型，可分别填写 |
| Gemini CLI | 代码库调查模型可手填或从目录选取。「跟随主模型」写入 `inherit`，清空则沿用上层设置。仅接入供应商时生效，原生模式由 Gemini CLI 管理 |
| OpenCode | 轻量模型，1.x 用于轻量任务，2.x 用于生成会话标题。原生使用 `provider/model`，供应商使用模型 ID |

每个选项依次取代理值、启动方案、供应商客户端例外中的首个非空值，均未指定时使用自动设置。蓝图「调用 Agent」的模型引脚只覆盖主模型。动态引用仍在执行时解析。续接会话沿用会话快照。步骤详情从 `requested.effectiveModel` 和 `requested.effectiveModelOptions` 读取当时传给进程的设置，含自动匹配的 Codex 推理强度和 Claude 系列模型，另列客户端报告的模型。

客户端管理页说明所有外部代理执行本机命令和修改文件均无需确认，可访问的范围由后台进程或容器的权限决定。

### 项目创建

使用 `GET /project-directories?path=…` 浏览服务端目录，返回当前目录、上级目录和直接子目录的绝对路径。省略路径时从默认项目位置或最近的已有上级目录开始。

| 创建方式 | `POST /projects/preview` 与 `POST /projects` 请求示例 |
| --- | --- |
| 新建空白项目 | `{"mode":"blank","name":"订单中心","initGit":true}` |
| 打开已有项目 | `{"mode":"existing","path":"team/orders"}` |
| 克隆 Git 仓库 | `{"mode":"clone","repository":"git@example.com:team/orders.git","branch":"dev"}` |

预览只检查本地记录和文件系统。省略目标路径时，使用 `parent` 或系统设置中的默认项目目录作为上级目录。自动编号时 `adjusted` 为真。出现 `conflict` 时保留手填值，用户可接受建议的 `name` 和 `path`，或在有 `existingId` 时直接切换。界面提交预览中确认的名称和路径，若提交时被占用，返回 409 并刷新建议。旧版的 `name, path` 仍登记已有目录，`managed: true` 对应空白项目。成功响应包含项目绝对路径。

项目设置可限制本项目的代理并发，填 0 跟随系统，填 1 逐个执行。已有目录的别名也会匹配已登记的项目。项目有未结束的执行时不能更换目录。更换后，任务详情的旧会话显示「目录已变更，无法续接」。

任务表单固定使用打开时的项目。编辑只提交相对初始表单有变化的字段，未修改则不发送请求，避免保存正文时覆盖已由蓝图更新的状态。

「系统设置 → 存储与备份 → 项目备份与恢复」可将备份恢复到未关联项目的已有目录。目录留空时创建空目录。恢复后检查项目命令、代理和扩展，再启用蓝图。「存储与清理」的手动清理作用于全部项目，不改变自动清理设置。范围见[项目备份与历史清理](data.md#项目备份与历史清理)。

### 联调请求

下列例子使用已存在的示例 ID。客户端只提交用户操作，事件来源、前后值、执行 ID 和生效版本由服务端决定。无参项目操作用 `{"args":{}}`，任务操作额外传 `taskId`，文档操作额外传 `documentId`。表单选择的代理传完整代理值，保留可选的供应商、启动方案及扩展继承设置，选择的任务传 `{"resolve":"task","taskId":42}`，服务端在提交时按 ID 物化为任务快照。结构体按字段 ID、枚举按成员值、数组按顺序递归编码。交互选择单独传原候选下标，保证候选值始终来自发问时的快照。

| 目标 | 请求体示例 | 成功结果 |
| --- | --- | --- |
| `POST /projects/p1/tasks` | `{"title":"订单列表支持导出 CSV","content":"按当前筛选条件导出"}` | `task.id=42`，`task.status=todo`，`events=[{"eventId":"e1","runIds":["r1"]}]` |
| `PATCH /tasks/42` | `{"status":"done"}` | 返回 `completedAt` 和状态事件，重复提交同值时 `events=[]` |
| `POST /operations/inventory/trigger` | `{"args":{"path":"docs/prd.md"}}` | 省略的代理使用参数默认，响应如 `{"eventId":"e2","runIds":["r2"]}` |
| `POST /operations/review/trigger` | `{"taskId":42,"args":{"includeTests":false}}` | 事件保留任务快照和显式假，任务本身不变 |
| `PATCH /blueprints/dev/variables/reviewer` | `{"path":["skillIds"],"value":[]}` | 只清空技能，返回完整代理值。整值赋值用 `"path":[]` |
| `POST /requests/q2/answer` | `{"action":"submit","indices":[0,2]}` | 从冻结的候选中返回第一和第三项，沿正常出口继续 |
| `POST /requests/q3/answer` | `{"action":"submit","values":{"includeTests":false}}` | 具名布尔结果保持为假。取消时只发 `{"action":"cancel"}` |
| `POST /runs/r1/retry` | `{"mode":"resume"}` | 从失败处产生新执行。`restart` 从头执行，`branch` 在尚未退出的汇合中重试失败分支 |

### 错误与实时更新

请求解码错误用 400，资源缺失用 404，请求已回答、执行已结束等状态冲突用 409，图、类型或参数不符合定义用 422。`validate` 路径本身对可解析的图返回 200 和 `valid, diagnostics`，保存无效图才返回 422。运行中的业务失败记在步骤上，无需把原触发请求改为失败。

```json
{
  "error": "有一处连线需要修改",
  "code": "invalid_graph",
  "diagnostics": [
    {"code":"type_mismatch","nodeId":"work","portId":"agent","expected":"agent","message":"代理输入需要代理值，当前连接的是文本。"}
  ]
}
```

保留 [`GET /api/stream`](../../http.go) 的 `data: update` 通知、20 秒保活和退出事件。Web 使用 `GET /api/stream?scoped=true`。建连、重连、项目列表或元数据变更、全局配置更新及安装结束时仍发送 `update`，页面重新读取所需资源。局部变化使用普通 SSE 消息，`data` 为 JSON。以下各项可同时出现。

| 字段 | 更新范围 |
| --- | --- |
| `activeAgents` | 每条局部消息都带当前运行中的代理数，页面直接更新计数 |
| `projects` | 有变更的项目 ID 列表。所有页面同步待办摘要。当前项目在列表内时，项目页面还会重新读取项目数据和当前打开的详情、历史或画布状态 |
| `steps` | 有新日志的步骤 ID 列表。仅执行画布选中的步骤匹配时读取步骤详情 |
| `installation` | 为真时仅客户端页更新安装进度 |

[服务端](../../internal/board/store.go)按连接分别累积变更范围。页面在 220 毫秒内合并本地写入与 SSE 通知，保留所有受影响的项目和步骤以及最新代理数。任务与答复、蓝图与项目定义、实时变量和执行控制按项目刷新。跨项目复制和全局配置写入刷新完整页面。读取期间收到的通知留到下一轮。

启动时并行建连和排队加载首屏。若首条 `update` 在首屏读取前到达，立即执行这次加载，原排队项取消。建连较慢时，首屏照常在 220 毫秒后开始读取。此后到达的首次同步或重连通知都按全局变更处理。

手动刷新和切页立即读取完整页面，覆盖尚未开始的刷新。新建蓝图、触发操作或重试后，由跳转加载目标页。原址重试只刷新对应项目。关闭同一项目的任务抽屉也只做项目刷新。

弹窗只管理提交、报错和关闭。预览、未提交的选择和本地草稿编辑不触发页面刷新。草稿按需解析节点引脚，后台同步沿用当前编辑器，保留未保存修改、撤销栈和打开的表单。

### 兼容和访问

- 本机直连免登录。远程凭据不完整时返回 403。远程未登录时，`GET /` 仅提供登录页，登录成功后重新加载同一地址并保留片段。受保护的接口、实时流和下载未登录时返回 401 和 `login_required`，密码或用户名不符返回 401 和 `invalid_credentials`。两类错误均使用 JSON，不触发浏览器认证弹窗。
- 每次远程登录生成随机会话标识，服务端在内存里保存。`vk_session` 使用 `Path=/`、`HttpOnly` 和 `SameSite=Lax`，HTTPS 直连或 `X-Forwarded-Proto: https` 时增加 `Secure`。不设置固定有效期。登录与退出沿用跨站写入限制。
- 退出时撤销当前会话、清除 Cookie，向该会话已有实时流发送 `logout` 事件并关闭连接。服务重启后旧 Cookie 失效。客户端收到退出事件或接口返回 401 时回到登录页，不自动重发写操作。看板登录与代理会话相互独立。
- 普通断线由浏览器自动重连。代理返回 502 等情况会让[实时流停止重试](https://html.spec.whatwg.org/multipage/server-sent-events.html)。此时页面每隔 3 秒查询一次登录状态，服务恢复后再根据结果恢复连接或返回登录页。
- `GET /api/board` 保留启动信息和 `version`。其中的 `agents` 与 `GET /api/v1/providers` 共用 [`providerViews`](../../api.go)，均包含启动方案、默认供应商、协议和安装进度。页面直接使用 `agents`，每轮只查询一次客户端列表。[构建工作流](../../.github/workflows/build.yml)核对版本，[冒烟检查](../../tools/smoke.mjs)核对两处列表。
- 看板读取项目资源，旧 `POST /api/tasks/{id}/{action}` 等调度写路径随新界面一起退出。迁入卡片的历史由新任务详情中的 `legacy` 提供。
- 保留 `POST /api/import`、`POST /api/mcp/test?id=…` 和 `DELETE /api/extensions?id=…` 的现有协议。迁入卡片的旧 `/api/tasks/{id}/files`、`/file?path=…` 和 `/patch` 从旧工作区读取。新执行的成果页展示其信息节点、回复及具名输出，不把共享项目目录下全部文件认作某张卡的成果。

## 页面与组件

沿用 [web/](../../web) 的原生模块和 hash 路由。`board.js` 和 `detail.js` 管卡片及成果，`forms.js` 复用类型控件。`blueprint` 目录放画布适配器、节点菜单和属性面板，执行页共用只读画布。

[`navigation.js`](../../web/navigation.js) 将项目功能与全局管理分开。`#projects` 可按项目名和目录搜索。`#settings` 中的外观由 [`appearance.js`](../../web/appearance.js) 管理，五套界面、六套蓝图和六种编辑器配色分别读取 `vk-style`、`vk-blueprint-style` 和 `vk-editor-theme`，切换不发起设置写入。每套界面独立保存明暗偏好和任务视图，侧栏工作台沿用原有偏好。

[`files.js`](../../web/files.js) 只在显示文本编辑区时加载 [`file-editor.js`](../../web/file-editor.js)。CodeMirror 6 和按需加载的语言模块由 [`tools/web/codemirror.mjs`](../../tools/web/codemirror.mjs) 打包到 `web/vendor/editor`，随 Go 程序发布。每个项目按路径保留文档状态和滚动位置，切换时销毁当前视图。草稿沿用编辑器的文本结构，预览时转换为字符串，保存时按文件原有的换行格式写回。自动换行使用当前浏览器的 `vk-editor-wrap` 偏好。

[`file-format.js`](../../web/file-format.js) 将整份文档或选区的格式化结果写成一次独立的编辑操作。浏览器首次需要 Prettier 时启动模块工作线程，按需从 `web/vendor/prettier` 加载插件。Go 通过当前看板服务的 `go/format` 处理。两种方式都无需外部格式化服务。浏览器用 `vk-editor-format-on-save` 记住保存时自动格式化的选择。

[`app.js`](../../web/app.js) 按当前路由取数。

- 整页同步时读取启动信息、项目列表、代理配置、供应商和待处理请求摘要。导航显示所选项目的待处理数，「全部项目」列出各项目的待处理数。内置类型 `GET /types` 首次加载后复用，供看板操作、回答请求和画布表单使用。
- 供应商页读取完整列表以支持跨供应商搜索模型。其他页面使用 `GET /suppliers?summary=true`，编辑代理、启动方案或蓝图主模型时按 ID 读取对应供应商的模型参数和候选项。来源尚未确定时仍可手填。
- 项目数据按下表并行读取。切换看板视图或显示归档时直接重画已有卡片。系统设置另读运行配置、密钥状态和存储统计。首次进入任务详情、项目文件、项目文档或画布时加载相应模块，任务和执行画布共用[输出渲染](../../web/output.js)。
- 首次打开画布时才请求 `GET /nodes`，以后复用。只读画布使用版本快照中的目录。没有共享变量、预览历史版本或回放已结束的执行时不查询实时变量。
- 首次打开「帮助」时按需读取 `GET /nodes/help`，后续在当前标签页中复用文档。每次打开时补入当前可用的操作、变量、属性和节点名称，在浏览器内检索。从节点属性进入时，使用当前画布的引脚和类型显示详情。查阅和关闭手册不会切换路由或修改草稿。

| 页面 | 类型与操作目录 | 蓝图列表 | 含归档的看板 |
| --- | --- | --- | --- |
| 看板、任务详情、蓝图编辑、按事件列出历史 | 读取 | 读取 | 读取 |
| 操作管理、文档正文 | 读取 | 略过 | 读取 |
| 类型管理 | 读取 | 略过 | 略过 |
| 蓝图列表、版本预览 | 略过 | 读取 | 略过 |
| 按执行列出历史 | 略过 | 读取 | 仅样式 E |
| 单次执行、事件详情 | 略过 | 读取 | 读取 |
| 待处理 | 略过 | 略过 | 读取 |
| 文档列表、项目文件、全部项目及全局管理页 | 略过 | 略过 | 略过 |

| 页面 | 核心动作 | 空态与进行中 |
| --- | --- | --- |
| 项目和看板 | 切换项目、新建、编辑路径与说明、选默认代理。分列、清单或双栏浏览，拖动排序、归档筛选、恢复、删除 | 没有项目时引导登记目录。全部蓝图停用时可继续加卡。卡片在标题下各列执行进度、待回答数 |
| 项目文件 | 左侧目录树，右侧编辑文本、查看媒体或预览网页。HTML 支持预览、分栏、源码。根目录按项目保存在当前浏览器 | 目录行和文件页签标记未保存的内容。远程预览未配置时保留源码编辑入口 |
| 项目文档 | 目录、收藏、回收站、标题和正文检索，编辑、预览和分栏，版本对比，关联任务，文档操作 | 当前标签页保留草稿。操作和导出读已保存版本，历史中可用的来源执行提供跳转 |
| 操作管理 | 选择项目、任务或文档范围，增减参数、改名、复制到项目、固定按钮、恢复内置定义 | 无参数直接触发。有参数先填表。无监听显示「未关联有效蓝图」和「去编辑」，不显示已启动 |
| 蓝图列表 | 启用、停用、改名、新建、进入编辑或运行 | 每行显示活跃执行数与版本情况。入口引用菜单随当前项目变化 |
| 编辑画布 | 按需打开节点库、变量与节点属性，桌面端面板可浮动或停靠。可从引脚拖出搜索，拖入变量选择读取、赋值或具体属性 | 无效连线指向具体端点。草稿保留在当前标签页内存中，保存后根据返回的指针更新标识 |
| 任务详情、待处理 | 说明、关联会话、历史执行、成果、待回答。通过会话短标识对应成果与原对话 | 无关联时隐藏会话列表。单选用单选框，多选显示可选数量与当前数。关闭后待处理数保持不变 |
| 执行记录和画布 | 按事件分组，项目、任务、蓝图、日期、状态筛选。查看版本、分支、单次到达、输入输出、日志、耗时、上下游及重试链 | 高亮工作和等待位置。多次到达用分支和步骤号切换。等待汇合列出各输入计数，失败可定位到具体属性。代理缺少必要条件时，节点和时间线显示「受阻」。步骤详情展示原因和自动修正次数 |
| 供应商 | 选择兼容协议、获取模型、调整参数、批量应用 | 展示各客户端的连接方式、转接方向、默认模型、已固定的代理配置及密钥状态。获取失败仍能编辑配置 |
| 代理中心 | 管理客户端及跨项目复用的代理配置，按客户端切换供应商和启动方案 | 跟随或固定可独立选择。程序检测、密钥状态单独标明。旧 API 配置显示「需更换代理」，可保留原标识编辑 |
| MCP 服务和 Skills | 在代理中心新建、导入、编辑、搜索及批量启停，测试 MCP 连接、预览和下载技能 | 列表显示各客户端启用状态。代理配置可关闭继承，调用时显式列表优先 |

### 文档中心

- `#documents` 打开当前项目的目录和最近更新列表。单篇链接 `#documents/{id}?projectId=…` 指定所属项目，旧链接沿用当前项目。`sessionStorage` 保存当前标签页的选择，`localStorage` 提供新标签页的默认项目。任务详情随 `documents[]` 返回关联文档的元数据。
- [目录和检索](../../web/modules/documents.js)按项目保留展开位置和草稿。编辑器与[项目文件](../../web/file-editor.js)共用 Markdown 编辑能力。项目文档默认折行，偏好独立保存。切换应用内页面不丢草稿，刷新前需保存。
- [保存和对比](../../web/modules/documents-editor.js)按打开时的标题、正文和版本判断冲突。本地无修改时加载最新版本，有修改时提示对比。合并表单对标题和正文分别处理，只有一方修改的字段沿用其修改，双方都修改时保留本地草稿供用户对照。再次提交使用对比时的服务端版本。
- [选择文档](../../web/modules/document-options.js)按完整路径展示，同路径重名时附短编号。操作参数、变量、引脚和交互表单共用选择器。复制操作时按源文档标识逐一选择目标，支持数组及结构体。

### 画布实现

采用 [AntV X6](https://github.com/antvis/X6) 的 SVG / HTML 图层和[端口模型](https://x6.antv.antgroup.com/en/api/model/node)。只用于节点渲染、平移、缩放、框选和连线交互，业务数据仍序列化为 `Graph`。开发期固定依赖版本，将预构建浏览器资源、样式和许可说明放入 `web/vendor`，使本地 `go build` 及 Docker 构建都能复用。画布仅在进入编辑或执行页时加载。

[编辑画布](../blueprint.png)和[执行画布](../run.png)共用所选蓝图风格，默认是原版深色点阵背景。网页全屏收起主导航，版本标识始终可见。标题、值和状态由 HTML 呈现，SVG 端口与拖线菜单共用同一份卡片尺寸和引脚位置。显示时将横坐标放大 1.5 倍，为旧蓝图的节点留出间距，移动和放置节点时做逆变换。

1. 画布端口按节点内的方向和引脚 ID 映射，如 `in:task`、`out:task`。执行箭头集中在节点头部，入口和出口分别计数。单个箭头不标注，多个箭头逐行显示各自名称，标题高度随之调整。单出口节点完成后保留完成态配色，省略「已完成」文字。数据引脚在头部下方分列显示，数组用方形，其他数据用圆形。已连接的引脚填充为实心。未连线、未设置默认值的普通输入用加号开启默认值编辑，需要值的引脚用强调边框区分。悬停、检查器和手册会说明输入要求。会话需要连线，继承或使用快照等情况显示具体取值规则。已有值按实际内容显示，包括文本「可省略」。已连线的输入只显示名称和类型，悬停在名称上可查看来源，点击名称可定位上游节点。断开后恢复原有输入规则。
2. [节点库](../../web/blueprint/palette.js)按类型、变量分组，展开后才渲染子菜单。输入关键词可直接选中具体节点。节点库和手册共用[搜索规则](../../web/node-search.js)和关键词，手册额外检索正文。新建「获取项目信息」默认展开名称、路径和说明。从引脚拖至空白处，用相反方向、端口种类、类型筛出候选，点击后在落点放置并接线。相同枚举与结构体检查定义 ID。普通执行输出已有连线时提示通过并发节点分路。
3. 一次拖放、粘贴、组合、展开字段或端口合并各记一个撤销操作。「更多参数」只改变视图。收起时仍展示有连线或默认值的高级输入。拖线菜单保留所有匹配的高级引脚，放置节点时按接线后显示的引脚计算落点。撤销只针对图文档。手工改实时变量会立即提交，改输入默认值留在编辑内容。进入组合后通过面包屑回到外层。
4. 运行画布禁用编辑。节点显示正在工作、排队、待回答、待汇合、失败或已中断的文字。折叠组合显示内部活动数量，点击可定位到内部真实节点。
5. 操作表单、请求输入、节点默认值和实时变量使用同一渲染器。文本和数值用输入框，逻辑用开关，枚举、代理、任务和文档等单选字段最多六项时直接点选，更多选项保留下拉框，结构体递归，数组可增删并整体提交。可选字段另有「提供此值」，以区分不提供和假、0、空文本、空列表。
6. 代理引脚用紫色，会话引脚用橙色。「调用 Agent」和「继续会话」在标题下分别说明新建或续接对话。会话输入只能连线，手动触发操作时省略此类参数。会话共享变量可以查看和重置。

### 版本对比与保存冲突

从编辑器打开「版本历史」，在只读画布按保存时的类型和操作定义查看引脚与配置。版本对比按标识匹配节点、变量、分组与组合，按类型和两端引脚匹配连线。「恢复为新版本」用当前项目的类型和操作重新校验旧图，在最新保存版之后追加版本。原有版本和本地草稿保留。

保存缺少有效 `baseVersion` 返回 400。其他窗口已保存新版时，编辑器保留当前草稿并提示「对比新版」。提交过期版本返回 409，也会打开对比。可返回继续编辑、确认丢弃草稿后载入新版，或将整份草稿保存为新版。系统不自动合并两份图。

同一张蓝图同时监听和触发同一操作时，编辑器列出操作名，提示检查结束条件。提示不阻止保存。[事件链上限](runtime.md#事件链与执行上限)由运行时检查。

### 持续版本标识

由 `viewedVersion, activeVersion, savedVersion, busy` 计算。保存在页面固定位置，切换后立即更新。正在编辑的本地草稿额外显示「未保存」。

| 位置 | v1 活跃、已保存 v3 | 空闲切换后 |
| --- | --- | --- |
| 蓝图列表 | 运行中 v1 · 已保存 v3 · 空闲后自动生效 | 已生效 v3 |
| 编辑画布 | 正在编辑 v3 · 当前运行 v1 · 新触发仍使用 v1 | 正在编辑 v3 · 已生效 v3 |
| 执行画布 | 正在查看运行版 v1 · 已保存 v3 · 全部节点退出后自动切换 | 历史执行 v1 · 当前生效 v3 |

用户查看历史 v1 时，即使新版已生效也保留 v1 布局。当前版本提示不覆盖历史节点。
