# Agent、MCP 和 Skills 接入

[设计总览](../design.md) · [图定义](graph.md) · [重启恢复](runtime.md#重启恢复) · [现有导入来源](../configuration.md#扩展)

## 供应商、客户端与代理配置

看板负责选择外部客户端、准备本次输入、调度进程并记录执行结果。客户端负责登录、请求模型、工具使用、上下文保留和压缩。看板不实现模型对话循环，不直连模型 API。

- [供应商](../../internal/agent/supplier.go)保存 `id, name, keyEnv, clients`。`clients` 用客户端 ID 索引 `protocol, baseUrl, models, auth`。只存密钥名称。`GET /api/v1/suppliers` 增加 `missingKey` 状态，`PUT /api/v1/providers/{providerId}/supplier` 指定默认供应商。`provider` 沿用已有字段名，表示启动哪个客户端，`supplierId` 才表示访问哪家服务。
- [启动方案](../../internal/agent/launch.go)用 `id, name, executable, config, model` 描述一种启动方式。程序路径留空时优先使用看板安装的版本，找不到时按 `PATH` 查找。原生配置仅保存名称或路径，当前选择由客户端各自的 `activeId` 表示，空值恢复默认。
- [方案存取](../../internal/board/launches.go)按客户端保存完整列表。`PUT /api/v1/providers/{providerId}/launches` 一次提交列表和当前选择。所有项目共享，代理配置可以固定使用其中一种。已开始的进程保留原参数。检测只检查程序是否可执行、配置路径是否存在且类型匹配。配置名称、登录、模型和工具可用性由客户端实际执行时确认。
- [代理配置](../../internal/board/projects.go)维护用于工作的命名配置。保存新的配置及切换项目默认时只接受外部代理。旧配置保留 ID 和历史，替换其中的代理类型后原引用继续生效。旧固定值要由用户明确更换，执行时不会自动转给其他客户端。

## 代理值与优先级

「调用 Agent」用 `agent:agent` 开始新对话。「继续会话」用 `session:session` 续接已有对话。两个输入类型独立，均无隐式转换。代理值描述如何发起调用，登录和原生对话由客户端维护。可复制下列值作为代理常量，修改变量不影响原配置。

```json
{
  "provider": "codex",
  "model": "",
  "instructions": "先列出影响范围，再给出审查结论。",
  "mcpIds": ["mcp:docs"],
  "skillIds": ["skill:review"]
}
```

| 取参项 | 决定顺序 | 在详情里保留 |
| --- | --- | --- |
| `agent` | 先取连线值，再取引脚默认。新节点跟随项目，可指定命名配置 | 来源、当时的名称与完整代理值 |
| `supplierId`、`launchId` | 两者独立选择。省略或空字符串跟随该客户端当前默认值，`native` 固定原生配置或自动查找程序，其他 ID 固定引用对应记录 | 供应商 ID、名称、协议与地址，启动方案内容和实际程序路径 |
| `model` | 非空节点模型 → 代理值非空模型 → 启动方案默认模型 → 供应商的首个模型 → 客户端默认模型。代理变量写入 `""` 会清空其配置模型 | 节点指定、最终请求、实际报告模型分开。未报告不推断 |
| `instructions` | 取本次代理值提供的指令 | 当次输入 |
| `mcpIds`、`skillIds` | 两项分别处理。未提供时按代理配置合并，`mcpOnly`、`skillOnly` 为真时忽略相应客户端默认。显式列表整体替换，`[]` 只清空对应一项 | 继承或覆盖、当时选中的名称、ID 和来源 |
| `prompt` | 连线提供完整文本时直接使用，否则展开 `config.template` | 本次请求的提示词与实际引用字段 |
| `directory` | 省略时在项目根目录执行，指定子目录时按项目相对路径解析 | 本次工作目录 |
| `timeout` | 单次调用的秒数。0 或省略沿用全局调用时限 | 实际调用时限 |
| `session` | 只用于「继续会话」。按项目读取首轮绑定，本轮只接受提示词、具名输入输出和超时设置 | 内部会话引用与实际使用的配置 |

每次新对话都重新取参。续接保留首轮确定的客户端、可执行程序、启动方案、供应商、请求模型、工作目录和扩展 ID。启动时读取配置文件、当前密钥和选定的扩展条目。常量跟随图版本，变量读取取实时值，赋值动作的输出取该步骤完整快照。详见[切换模型样例](examples/review-agent.json)。

## 执行接口和调用记录

[运行引擎](../../internal/board/external.go)负责准备请求和校验具名输出。[Runner](../../internal/board/store.go) 接收 [agent.Request](../../internal/agent/agent.go)，根据 [命令行适配器](../../internal/agent/cli.go) 启动进程。命令异常退出时同时保留可得的标准输出与错误信息。

| 边界 | 输入 | 返回和副作用 |
| --- | --- | --- |
| `GET /api/v1/providers` | 客户端安装状态和已保存的方案 | 程序路径、可用性、方案及当前默认模型、扩展、会话和输出能力 |
| `Run` | 可取消上下文、供应商接口与密钥名称、启动方案、代理与模型、工作目录、提示词、选定扩展、原生会话标识、进度回调 | `agent.Result` 包含本轮回复和客户端返回的会话标识。每次启动独立进程 |
| `Server.Tools` | 服务 ID、工作目录 | 工具名、说明、参数定义及可用输出定义 |
| `Server.Call` | 可取消上下文、服务、工具名、参数 | 工具原始内容、可识别的结构化结果或调用错误 |

执行前在 `steps.call_json.requested` 记录来源、代理值、有效模型和扩展选择。`source` 取 `project / profile / literal / wire / session`，分别对应跟随项目、指定配置、固定值、数据线或已有会话。连线时 `sourceNode` 记录实际取值的节点名称。`prompt` 记录加入代理指令和输出要求、尚未附加技能正文及 MCP 说明的本次提示词。`agent` 保存首轮引脚原值或续接时的代理配置，`supplier` 保存本次接入快照，`launch` 保存命名启动方案快照，`executable` 记录检测到的程序。`mcpMode, skillMode` 标明继承、覆盖或沿用会话选择，`extensions` 保存最终提供的条目摘要。

`outputs_json` 存本轮回复、会话引用及通过校验的动态输出。客户端成功回应但具名输出校验失败时，仍保留可用的会话引用，便于从失败分支补问。进度写 `run_logs`。启动方案只记录配置路径或名称。旧记录的 `reported` 仍可读，未报告的模型和用量不作推测。

### 客户端安装与密钥

[安装任务](../../internal/board/install.go)由服务进程管理。每个客户端最多有一项待完成的操作，所有客户端共用一个安装名额，不占代理并发名额。任务状态及最近 80 行日志保留在内存，经事件流通知页面更新。进程退出会取消安装，重启时按清单重新检查缺失的程序。

[安装器](../../internal/agent/install.go)按固定包名和正式版本号执行 npm。优先复用已准备好的独立环境或系统环境。[运行环境](../../internal/agent/node.go)按平台选择官方包，校验后仅解压 Node.js 和 npm。安装在独立目录完成，检查入口及版本命令后再将目录切换为 `cli/<客户端>`。卸载保留系统程序和共享运行环境。

[运行设置](../../internal/board/settings.go)在数据目录下保存 `settings.json` 和独立的 `credentials.json`。配置写入成功后替换内存快照，调度器重新检查队列。密钥按本次调用解析，客户端原生密钥仅传给对应客户端，供应商和 MCP 按名称引用。后台值不写入看板进程环境、代理配置或会话绑定。

### 客户端原生配置

| 接入 | 启动方案、供应商与扩展 |
| --- | --- |
| Codex | `codex exec --profile` 选择已有命名配置。指定供应商时用 `-c` 传入 [Responses 接口和密钥环境变量名](https://developers.openai.com/codex/config-advanced/)。MCP 通过本次命令参数及环境注入，不支持旧版 SSE |
| Claude Code | `claude -p --settings` 指定设置文件。选择供应商时按[宿主管理选项](https://code.claude.com/docs/en/env-vars)设置 `CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST`、`ANTHROPIC_BASE_URL` 及 API Key 或 Bearer 变量。本次服务用 `--mcp-config` 单独提供 |
| Gemini CLI | 用 `GEMINI_CLI_HOME` 指定用户目录。指定供应商或附加 MCP 时，在 `VK_DATA_DIR/sessions/<会话引用>` 合并指定的 `.gemini/settings.json` 和本次设置。调用结束删除临时设置，保留会话文件。供应商地址用 [`GOOGLE_GEMINI_BASE_URL`](https://geminicli.com/docs/reference/configuration/)，有密钥时选 `gemini-api-key`，无密钥网关使用 `gateway` 和外部认证。保留项目自身的认证约束 |
| OpenCode | 用 `OPENCODE_CONFIG` 指定配置文件。通过 `OPENCODE_CONFIG_CONTENT` 合并本次[供应商](https://opencode.ai/docs/providers/)和 MCP。2.x 用 `--standalone`、`providers` 和 `mcp.servers`，旧版使用 `provider` 和 `mcp`。为模型名加本次供应商前缀 |

### 提示词与会话

`config.args` 使用带类型的具名输入，`template` 是文本段和引用段的有序数组。`{"input":"card","path":["title"]}` 只插入标题，`{"input":"card"}` 插入完整任务。文本原样插入，数字、逻辑、结构体和数组用 JSON 表达。缺省可选字段用空片段表示，输入记录仍保留未提供语义。每轮按需加入输出约束。代理指令、技能正文和 MCP 说明仅在首轮写入提示词，MCP 服务配置每轮提供。其余任务、变量、历史和未引用字段不自动拼入。

[会话绑定](../../internal/board/sessions.go)将蓝图引用映射到原生会话。首轮成功且客户端返回标识时，`agent.call` 输出 `session`。只返回纯文本的启动脚本仍可单次调用。续接成功时 `session.continue` 传出同一个引用。缺少会话、客户端拒绝恢复或返回不同标识时走失败分支。旧图中的文本 `sessionId` 不会转换为会话，传入非空值时提示改用新节点。

| 客户端 | [回复解析](../../internal/agent/reply.go) | 续接命令参数 |
| --- | --- | --- |
| Codex | 从 JSON 事件读取 `thread_id` 和末条代理消息 | `exec … resume <id> -` |
| Claude Code | 从 JSON 读取 `session_id` 和 `result` | `--resume <id>` |
| Gemini CLI | 从 JSON 读取 `session_id` 和 `response` | `--resume <id>` |
| OpenCode | 从 JSON 事件读取 `sessionID` 和文本片段 | `run --session <id>`，2.x 先用 `session export` 检查原对话仍存在，丢弃导出内容，避免客户端自动新建 |

「获取会话代理」输出首轮确定的代理值，可接入「调用 Agent」另开对话。会话历史、上下文保留和压缩均由客户端管理，看板不会回放步骤记录。跨次执行的连线示例见[任务讨论](nodes.md#在同一张任务上继续讨论)，目录要求见[配置说明](../configuration.md#选择代理和模型)。

## 具名输出

1. 未声明输出时，保留 `raw:text`，可以直接接入展示节点。声明输出时，按稳定 ID、字段含义及类型构建要求，要求模型返回一个 JSON 对象。显示名可以改，回复中的键和图端点仍用 ID。
2. 先保留原始文本，再解析完整对象，逐项验证必需字段存在、基本类型、枚举成员、结构体字段和数组元素。只发布已声明字段。缺少任一项时整组具名输出不可用，原始回复和错误仍可用。
3. 业务值 `false` 或「不通过」走 `next`。无法启动、超时、格式错误、缺字段、类型不符走 `fail`。未接失败出口按[执行状态规则](runtime.md#执行状态与停止)处理。蓝图可显式接补问或人工选择。

例如「后续工作」第二项没有标题时，`error_json` 提供可定位路径，原始回复留在 `outputs_json.raw`。

```json
{
  "code": "output_type",
  "nodeId": "review",
  "portId": "followUps",
  "path": ["followUps", 1, "title"],
  "expected": "text",
  "message": "后续工作第 2 项缺少标题，期望文本。"
}
```

## 扩展和独立工具

- 复用 [import.go](../../internal/agent/import.go) 和 `POST /api/import`。扫描本机、上传或粘贴先预览 `items, problems`，勾选后用 `source + 换行 + id` 作为 `selected` 项提交原请求。导入覆盖统一列表的相应条目，保留已启用的客户端并更新来源，不修改原代理配置。技能保存正文和可用资源目录。只有正文时按实际可用内容呈现。
- [扩展管理](../../internal/board/extensions.go)允许新建、编辑、移除、按客户端单项或批量启停。列表只返回摘要。编辑详情用 `••••••` 替代 MCP 环境变量和请求头的明文值，沿用占位符时按原键取回旧值。技能编辑和导出保留名称、说明和正文。
- 选择 MCP 或技能时，按 ID 从库解析，保留 [agent.go](../../internal/agent/agent.go) 的技能正文与资源路径注入。`[]` 表示应用本次不附加该类扩展，客户端自行读取的原生配置另行说明。库条目已移除时指出缺失项。
- 独立 `mcp.call` 的 `config` 保存 `serverId, tool, inputSchema, outputSchema`，输出声明可缺省。可通过 `inputTypes` 按参数名绑定项目类型，通过 `outputType` 指定结果类型。编辑时读取服务工具目录，按参数属性生成引脚，沿用默认和可选规则。字符串、数值、逻辑、同型数组按对应类型映射，枚举与固定对象绑定明确的类型定义。无法表达的参数用标注为 JSON 的文本输入，调用前解析。工具必填项取参后仍缺少时，指明字段并走失败出口。
- 调用复用 [mcp.go](../../internal/agent/mcp.go) 的连接逻辑，按实际参数调用一次。可映射的结果在 `value` 输出对应类型，否则 `value:text` 为 JSON 文本，`raw` 保留原始结果。工具报告失败走失败出口。独立调用没有 Agent 步骤，不消耗 Agent 并发额度，重启按外部调用处理。

## 并行审查联调

[并行审查样例](examples/parallel-review.json)从任务操作取任务快照和检查要求，主代理输出检查要点。`fork` 拆为测试与审查，两路分别使用项目默认代理和审查变量。成功出口接 `merge.in0` 和 `merge.in1`。汇总节点通过 `plan.session` 继续主代理原对话，显式接入要点、测试结果、审查结论和必要的错误信息，展示总结后可接 `ui.choose → foreach → task.create`。本例将测试与审查节点的失败出口也接到各自的汇合输入，并把错误文本传给汇总。关闭「运行测试」时判断节点直接接入 `merge.in0`，汇总收到 `tested=false`，测试结果未提供。

| 模拟返回或决定 | 可核对的步骤 |
| --- | --- |
| `plan` 返回 `{"points":["筛选条件","文件编码"]}` | `test` 与 `audit` 各得到两项要点 |
| `test` 返回 `{"passed":false,"failures":["空结果"]}`，`audit` 返回 `{"verdict":"reject","issues":["未导出表头"]}` | 都走正常出口，两路各记一次。先后次序不影响汇总取值 |
| `summary` 返回 `report` 和三条 `followUps`，提交 `[0,2]` | `show` 显示结果，`select` 返回两份建议，`create` 共执行两次 |
| `select` 提交空列表或取消 | 前者经过空遍历，后者走 `cancel` 展示取消说明，两者均不建卡 |

把代理并发上限设为 1 时，两路调用依次完成，不会由等待汇合的主代理占住名额。设为 2 时，两路可以重叠运行。它们默认在同一项目目录工作，写文件顺序由蓝图安排，不保证相互隔离。
