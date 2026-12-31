# Agent 调用管理实施计划

[目标与技术设计](agent-runs.md) · [设计总览](../design.md) · [现有验收清单](acceptance.md)

**M1–M5 已实现并完成定向验收。** 下面保留原任务编号和验收脚本，便于逐项复测。默认无人值守、原项目目录和失败出口继续适用于已有蓝图。交互和隔离工作区由蓝图作者显式选择。

### 使用入口

1. 打开「Agent 调用」，按项目、客户端或状态筛选。任务详情、运行监控和蓝图步骤均可定位调用。
2. 导入[开发中澄清需求示例](examples/clarify-development.json)，或在调用节点更多参数开启「允许 Agent 提问」。需要在进程运行中发消息或处理权限时，选择 Codex 并开启「Codex 实时交互」。
3. 已配置测试命令的 Git 仓库根项目可在「开发验收」模板勾选独立工作区。用户接受改动后合并到本地目标分支。启用前请停用相同触发条件的自动开发图。
4. 在调用节点选择额度处理方式。需要跨代理继续工作时，将「生成交接内容」的文字出口接到新的「调用 Agent」提示词，在待处理里核对发送内容。

## 一、交付顺序

| 批次 | 用户能做什么 | 任务 | 放行条件 |
| --- | --- | --- | --- |
| M1 看见调用 | 从任务或全局入口打开运行现场，查看对话、工具动作、历史及来源 | A1–A4 | 至少一个真实客户端能在进程结束前展示公开消息或工具动作。其他接入明确展示能取得的信息 |
| M2 处理问题 | 回答代理提问，结束单次调用，或停止整次执行 | B1–B5 | 两次连续提问、重启、并行分支和旧图回归通过。M1 和 M2 共同构成首个完整版本 |
| M3 主动干预 | 发现误解后补充要求，按客户端能力处理在途请求 | C1–C3 | 真实客户端演示成功后才在该接入开放对应能力 |
| M4 隔离与验收 | 多张卡独立开发，在任务内审阅、退回和接受改动 | D1–D3 | 两张卡的修改、测试与合并可独立验证 |
| M5 额度与交接 | 知道为什么停下，可等待恢复或交给另一代理 | E1–E3 | 耗尽、限流、普通失败可区分，交接内容可审阅，原始记录可追溯 |

M1 和 M2 构成观察、回答和续接的基础。M3 使用同一条时间线和待处理入口。M4 提供任务工作区，M5 可选择附上对应差异。

## 二、调用与提问

### M1 看见调用

- [x] **A1 定义调用服务和事件样例**。无前置。以 [Agent 模块](../../internal/modules/agents/nodes.go)为入口，把 [runner.go](../../internal/modules/agents/service/runner.go) 中代理轮次驱动移到模块内部的调用服务。保留准备配置、输出校验和会话存储逻辑。通过 [Action](../../internal/modhost/service.go)传入步骤标识和事件回调。准备一个可控的模拟客户端，分段返回消息、工具动作、最终结果，并能在最终结果前等待测试信号。验收时同一步自动修正仍只输出一次，独立 MCP 工具行为不变。
- [x] **A2 增量采集可见过程**。依赖 A1。从 [cli.go](../../internal/agent/cli.go) 和 [reply.go](../../internal/agent/reply.go) 入手，优先处理 Codex 和 OpenCode 现有逐行格式。按完整事件读取，记录消息、工具名、目标、开始与结果、轮次和用量。复用原最终回复提取规则。Claude Code、Gemini CLI 和脚本先兼容原结果格式，分别记录已验证的输出能力。验收时模拟客户端尚未退出即可读到首条消息，拆分写入的一行不会产生半条消息，最后一条回复不会重复展示。
- [x] **A3 存储和查询调用记录**。依赖 A1。在[模块表](../../internal/modules/agents/schema.sql)、[调用查询](../../internal/modules/agents/service/history.go)、[内部接口](../../api.go)、[宿主调用](../../internal/board/external.go)和[历史清理](../../internal/board/retention.go)接入设计中的记录、游标接口和通知。同步更新 [OpenAPI](openapi.yaml)。演示首次加载、断线补读、历史步骤、无任务的项目调用、一条执行关联多张任务。调用列表不返回完整消息，过滤后同一步只出现一行。
- [x] **A4 实现「Agent 调用」页面和关联入口**。依赖 A2、A3。注册模块页面，由 [agent-calls.js](../../web/modules/agent-calls.js)加载。连接[监控](../../web/monitor.js)、[节点检查器](../../web/blueprint/inspector.js)和[任务详情](../../web/detail.js)。支持全局列表、项目筛选、对话时间线、工具展开和原执行定位。整次停止复用原有操作。验收时可从三处进入同一调用，刷新不丢内容，翻看旧消息不会跳到底部。

**M1 手工演示**。创建一张卡，启动有两次工具动作的代理。代理仍在运行时打开详情，展开第一次动作，刷新后等待第二次动作。结束后核对时间线、节点最终回复、原生会话引用和监控用量。再用仅返回单个 JSON 的脚本运行一次，页面须说明过程信息的限制。记录客户端名称、实际版本、启动方式和可观察事件，不能用模拟结果代替真实接入结论。

### M2 处理问题

- [x] **B1 增加可选提问协议**。依赖 A1。在[节点定义](../../internal/modules/agents/nodes.go)、[帮助](../../internal/modules/agents/help.json)、[节点编辑器](../../web/blueprint/call-config.js)、[回复协议](../../internal/modules/agents/service/reply.go)同步增加 `allowQuestions`，默认关闭。选择开启时调整提示词、输出 Schema 和解析，支持[中间结果](agent-runs.md#进程退出后回答并续接)。同一套样例覆盖无具名输出、有具名输出、缺少原生会话、明确受阻和格式错误。旧图无需改线或重存。
- [x] **B2 让原步骤进入等待**。依赖 A3、B1。在 [scheduler.go](../../internal/board/scheduler.go) 与 [sessions.go](../../internal/modules/agents/service/sessions.go)接入等待意图。提交首轮会话绑定、剩余执行时间、累计用量、问题和请求后释放名额。结合[名额策略](../../internal/modules/agents/runner_slots.go)更新调度扫描，让同一会话的其他调用等在当前问答之后。验收时并发上限为 1，甲等待用户时，乙可使用不同会话完成工作，甲的其他续接仍排队。
- [x] **B3 回答后从原步骤继续**。依赖 B2。在 [requests.go](../../internal/board/requests.go)增加 `agent_question` 答复分支，提交答案后原步骤重新就绪。调度识别续接信息，沿用原输入、会话、模型、目录与输出约束。修改 [execute.go](../../internal/board/execute.go) 相关恢复和结束处理。验收时同一步连续提问两次，两个请求 ID 不同，原答案可回看。第三轮返回最终业务结果后只推进一次，不重新执行上游。
- [x] **B4 结束单次调用**。依赖 B2、B3。为正在运行的步骤提供单次结束操作，与 [Board.Stop](../../internal/board/execute.go) 分开。等待回答时关闭请求并返回失败诊断，调用中取消当前进程并等待退出，保留已发生的调用统计。验收时结束甲不会直接取消乙，失败出口照常执行。选择停止整次执行时两者都结束，后继均不启动。
- [x] **B5 接入人机交互并更新使用说明**。依赖 A4、B3、B4。调用详情、待处理、卡片和执行详情使用同一请求 ID。显示待回答、已提交待调度、继续运行和结束原因。验证手机宽度下可看到完整问题和提交操作。补充可导入的「开发中澄清需求」蓝图、[产品约定](../prd.md)、[节点指南](nodes.md)、[代理协议](agents.md)、[恢复规则](runtime.md)与接口契约。可直接导入[示例图](examples/clarify-development.json)复测。

### 调用与续接验收脚本

使用专用测试项目和模拟客户端。设置全局并发为 1。蓝图顺序为「项目操作 → 记录一次开始 → 调用 Agent → 记录业务结果」，另设失败出口。对话的前两轮分别询问导出范围、文件格式，第三轮返回一个具名输出。V1–V4 连续执行，V5–V9 使用独立场景。验证同会话排队时，预先用「设置任务会话」关联一个已知会话，由甲、丙分别通过「继续会话」使用。另用「调用 Agent」验证新建会话后的首次提问。

| 编号 | 操作 | 必须观察到的结果 |
| --- | --- | --- |
| V1 | 第一轮写出公开消息后保持进程运行，刷新页面 | 未退出即可看到消息，刷新后同一条消息只出现一次 |
| V2 | 第一轮返回问题并退出。启动不同会话的乙，以及同会话的丙 | 甲仍是同一步，待处理恰好一条。乙可完成，丙等待。甲的下游计数为 0 |
| V3 | 在待回答时重启服务，从待处理回答第一问 | 原问题仍可回答，按原会话和已选配置续接，第一轮没有重跑 |
| V4 | 第二问出现后回看第一问，从卡片回答第二问 | 两次问答均可见。第三轮返回后上游、成功后继各执行一次，丙可继续 |
| V5 | 用同一流程分别在已提交未启动、进程运行中重启 | 前者仍排队，后者显示已中断，运行中的外部操作不会自动重放 |
| V6 | 在问题前触发一次格式修正，再等候超过节点配置时限 | 只有实际运行耗时计入时限。修正 1 次、回答续接 2 次，连同首次共 4 次调用，词元按实报累计 |
| V7 | 并发分支分别尝试结束单次调用和停止整次执行 | 单次结束按失败路径处理，整次停止不推进后继。已停止的问题从待处理中消失 |
| V8 | 关闭提问、返回受阻、缺少会话、停用模块后处理已有问题 | 旧图受阻语义保留。无会话不产生悬空问题。已有执行可处理完毕，停用期间不接收新事件 |
| V9 | 查看旧步骤，清理到期历史，再查活跃调用 | 旧记录可读，未采集的过程不补造。到期调用关联记录随步骤删除，活跃问答仍可继续 |

### 验收记录

| 范围 | 已核对的结果 | 复测入口 |
| --- | --- | --- |
| V1、V9 | 在进程退出前读取消息。游标续读不重复。没有任务、同一执行关联两张卡、缺少新表记录的旧步骤均可查询。清理到期步骤同时移除事件 | [客户端事件](../../internal/agent/events_test.go)、[调用历史](../../internal/board/agent_calls_test.go)、[历史清理](../../internal/board/retention_test.go) |
| V2–V5、V8 | 并发上限为 1 时，等待用户的进程释放名额，同会话保持顺序。等待、回答后排队、自动修正时分别重启，只有尚未发出的工作继续。停用后仍可处理已有请求 | [调用和会话](../../internal/board/agent_calls_test.go)、[重启与断连](../../internal/board/agent_recovery_test.go)、[模块停用](../../internal/board/agent_module_test.go) |
| V6 | 受控脚本将时限设为 1 秒，第一问等待 1.3 秒后再答。一次格式修正、两次答复，最终累计 4 轮、60 个词元，客户端耗时 102 毫秒。下游只推进一次 | `TestAgentQuestionRounds`、`TestStoppedCorrectionKeepsUsageWithoutAdvancing` |
| V7 | 单次结束走原失败出口，独立分支继续。整次停止不会再执行后继。原生进程意外断连标记中断，失效审批关闭 | `TestAgentCallStopBranches`、`TestAgentNativeDisconnectInterruptsStep` |
| M3 | 本机 Codex 0.169.0 与隔离的本地模拟供应商通过 8 个场景，覆盖单向启动和具名配置、即时补充、原生问题、命令批准与拒绝、文件拒绝、取消、会话续接及用量。实时模式不支持原生 `--profile` | [实机测试](../../internal/agent/codex_live_test.go) |
| M4 | 使用 Git 2.98.0 和可控代理实测两张卡修改同一路径、行级退回、增量复验、分支切换、需求变更、跨执行合并、冲突解决后重新验收。分支配置默认压缩合并时仍核实已接受提交进入目标分支 | [工作区回归](../../internal/board/task_workspace_test.go) |
| M5 | 额度耗尽、临时限流和普通错误分开处理。到期按原会话继续，恢复后的新额度替代旧告警。模拟 Codex → Claude Code 只发送确认文字，新会话可返回来源 | `TestAgentLimitResume`、`TestAgentLimitDecision`、`TestAgentHandoff` |
| 浏览器 | 在隔离数据目录和受控客户端下，走通调用详情、即时补充、拒绝命令、390 像素宽度下回答、编辑交接、模板勾选工作区、行级退回、复验合并。刷新时保留时间线位置和差异比较范围 | [页面测试](../../tools/web/agent-calls.test.mjs) |

本轮没有使用真实云账号或消耗在线额度。网络授权和 OpenCode 的事件解析使用协议样例。Claude Code、Gemini CLI 以单轮结果和会话协议测试为准，未开放实时审批。开发验收里的独立审查会话按提示词要求只读，实际文件访问能力取决于客户端。

### 本轮复核结果

- 对受影响的执行引擎、模块、蓝图和看板接口运行了 91 项 Go 定向测试，全部通过。单独复测了独立 MCP 调用与客户端中继。本机 Codex 协议测试 8 个场景全部通过。
- 8 个前端测试文件的 52 项用例全部通过。长对话中展开第五条命令，向运行中的代理补充要求，再拒绝一次审批，页面保持阅读位置和展开状态。编辑交接内容时打开来源，原标签页仍保留草稿。
- 新版接口样例按 [OpenAPI](openapi.yaml) 逐项校验。一次运行中的样本校验包含 55 项，交互结束后复核 60 项，均通过。两次取样含相同历史记录。文档本地链接、契约引用、受影响包的 `go vet` 和定向竞态检测均通过。

### 定向验证

```sh
mkdir -p .tmp
export TMPDIR="$PWD/.tmp" GOTMPDIR="$PWD/.tmp"
go test . -run 'Test(NodeHelp|AgentModule|ModuleCatalog|TaskRequests|VerificationBackup)'
go test ./internal/agent -run 'Test(AgentCall|ClientReport|CLISession|CLIEmpty|FailedClient|RelayCLI)'
go test ./internal/modules/agents/service -run 'TestAgent'
go test ./internal/blueprint -run 'Test(Templates|SessionPins|InputRequirements|ModuleDefinitions|ModuleConfig)'
go test ./internal/board -run 'Test(Agent|TaskWorkspace|VerifiedDevelopment|NamedSessions|SessionSurvives|CorrectionFailure|StoppedCorrection|MonitorSeparates|Restart|Retention|StandaloneMCP|ModuleServiceBindings)'
go test -race ./internal/board -run 'Test(Agent(Question|Call|Native|Limit|Handoff|Supplement)|TaskWorkspace)'
node --test tools/web/{agent-calls,board,cards,modules,monitor,node-help,nodes,replay}.test.mjs
```

已安装 Codex 且能够监听本机回环地址时，可单独执行 `VK_CODEX_PROBE=1 go test ./internal/agent -run '^TestCodexLocalProtocol$' -count=1 -v`。

**升级与回退**。M1 增加模块表，使用旧库副本确认历史步骤仍可读。M2 首先在新建示例图开启提问。需要停用时先关闭新入口，再回答或结束已有请求。旧程序不理解 Agent 等待状态，涉及版本回退时按项目[升级说明](../configuration.md#升级和回退)恢复升级前备份，不能带着新请求直接换回旧程序。

## 三、实时交互、工作区和交接

### M3 主动补充与原生请求

- [x] **C1 验证一个真实客户端的交互能力**。依赖 M1。以 Codex 0.169.0 为实测对象，记录版本、实际协议和启动配置，分别验证公开消息、主动补充、提问答复、工具授权和取消。在临时测试项目演示每种已支持操作，记录证据和不支持原因。保留原单向接入。
- [x] **C2 用户主动纠偏**。依赖 M2、C1。对已取得可续接会话的客户端，提供「结束当前轮并补充要求」。测试代理已经写入部分文件时，下一轮能核实现状，用户补充只发送一次，原节点仍等待最终结果。对能即时收信的接入另行开放「立即发送」，显示真实送达结果。
- [x] **C3 原生提问和工具审批**。依赖 C1、B5。仅为验证通过的启动方案开放。记录请求标识、目标和具体操作，答复回到原进程。演示批准、拒绝、取消和服务重启。活进程占用名额、时限与现有免审批选项的关系必须在该方案中明确。未验证接入不展示审批按钮。

### M4 任务工作区和人工验收

- [x] **D1 可选的任务工作区**。依赖 M2。参考[旧工作树读取](../../internal/board/workspace.go)，新增创建、关联、读取工作区能力，保存基准提交。修改代理续接目录校验、项目命令、文件、Git 和产物的根目录选择。验证两张卡修改同一路径且测试互不影响，普通目录项目保留当前用法。
- [x] **D2 任务改动与反馈**。依赖 D1。从任务详情展示相对基准的提交、文件差异、未跟踪文件、测试与审查结果。允许汇总行级意见交回原开发会话。验证一次退回后可以只查看新一轮变化。
- [x] **D3 接受和合并**。依赖 D2。把人工验收接到[开发验收模板](../../internal/board/verification.go)的可选工作区分支，提供合并、冲突处理和工作区清理操作。验证合并成功后才按蓝图标记完成，冲突或退回时保留工作区。沿用三列看板。

### M5 用量、恢复和交接

- [x] **E1 展示额度与中断原因**。依赖 A4。代理中心展示来源、观测时间、可用额度和重置时间，调用详情展示实际错误分类。验证无数据时显示未提供，短时限流不等同于套餐耗尽，已用词元不能推算余额。
- [x] **E2 恢复策略**。依赖 E1、M2。允许蓝图按明确错误选择等待重置、请求用户决定或结束。复用现有定时等待，等待期间不占代理名额。明确固定的账号或供应商保持原选择。验证重启后按原选择继续，普通失败不会触发换号。
- [x] **E3 交给另一代理**。依赖 A4、B3，附带工作区差异时依赖 D1。蓝图生成可预览的交接内容，选择需求、可见消息、已完成工作、待办和测试记录。交给新代理时新建会话并链接来源。验证 Codex 和 Claude Code 之间可以通过交接文本继续任务，原会话仍可回看。

## 四、后续候选与取舍

| 候选 | 何时值得启动 | 首个可验收结果 |
| --- | --- | --- |
| 角色与权限 | C1 验证可用的执行权限选项后 | 审查代理可以阅读代码，真实写入被客户端拒绝。仅靠指令约束时明确说明 |
| 任务依赖 | D1 支持独立任务后 | 两张前置卡均通过验收，才由蓝图启动依赖它们的第三张卡 |
| 外部需求接入 | 确定首个需求来源后 | 通过[开放接口](../open-api.md)将一条 Issue 转为任务并查询处理结果 |
| 关联终端会话 | 可验证客户端原生会话标识和目录后 | 选取已有会话关联任务，明确哪些历史消息可见，并从蓝图成功续接 |
| 移动端验收 | D2 完成后 | 手机可查看文件差异、提出意见和批准验收。回答问题已列入 B5 |

暂不安排另建聊天系统、通用 IDE、原生手机应用或第二套团队调度器。多代理协作先使用蓝图已有的并发、汇合、会话和结构化输出。

## 五、参考依据

当前项目以[模块边界](modules.md)、[执行与恢复](runtime.md)和[客户端接入](agents.md)为准。Antumi 参考以下固定版本，便于复核设计来源。

- [任务改动](https://github.com/flyhero/antumi/blob/bbc052fe38d0b4268d792267436174bd30e3e1b6/packages/core/src/task-changes.ts)和[提交审阅前的检查](https://github.com/flyhero/antumi/blob/bbc052fe38d0b4268d792267436174bd30e3e1b6/packages/core/src/task-service.ts#L1088-L1116)对应 D1–D3。
- [额度状态](https://github.com/flyhero/antumi/blob/bbc052fe38d0b4268d792267436174bd30e3e1b6/packages/core/src/quota-alerts.ts)、[额度恢复](https://github.com/flyhero/antumi/blob/bbc052fe38d0b4268d792267436174bd30e3e1b6/packages/core/src/usage-limit-resume.ts)和[对话交接](https://github.com/flyhero/antumi/blob/bbc052fe38d0b4268d792267436174bd30e3e1b6/packages/core/src/conversation-handoff.ts)对应 E1–E3。
