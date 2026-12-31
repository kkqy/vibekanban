# Agent、MCP 和 Skills 接入

[设计总览](../design.md) · [图定义](graph.md) · [重启恢复](runtime.md#重启恢复) · [现有导入来源](../configuration.md#扩展)

## 模块职责

独立调用页面、过程事件、人工回答和原生交互见[Agent 调用管理设计](agent-runs.md)和[实施计划](agent-runs-plan.md)。

在「系统设置 → 模块管理」启停 Agent 模块。停用后，生效版使用 Agent 模块的蓝图暂停接收新事件。已开始的执行和其他蓝图可以继续运行。恢复后可沿用原有代理配置和会话。

- [模块定义](../../internal/modules/agents/nodes.go)提供「代理和工具」和「任务管理」中的九个节点、代理类型、客户端枚举、管理页面及[节点帮助](../../internal/modules/agents/help.json)。会话沿用只传标识的运行时引用。节点标识和已有引脚保持不变。
- [代理服务](../../internal/modules/agents/service/service.go)管理配置、供应商、客户端、MCP 服务和技能。它通过[管理接口](../../internal/modules/agents/service/routes.go)提供读写操作，复用看板的数据库、提交和通知机制。
- [看板调度器](../../internal/board/scheduler.go)决定何时运行步骤，[名额策略](../../internal/modules/agents/runner_slots.go)检查全局和项目并发上限，同一会话按顺序续接。[看板](../../internal/board/external.go)记录调用阶段和进度，停止时取消执行上下文。代理模块负责准备和调用客户端、校验回复、绑定会话。

## 供应商、客户端与代理配置

看板负责选择外部客户端、准备本次输入、调度进程并记录执行结果。配置时可以查询模型目录。登录、推理请求、工具使用、上下文保留和压缩由客户端负责。

- [供应商](../../internal/agent/supplier.go)保存统一地址、协议、密钥引用、默认模型、客户端例外和模型目录。`clients` 根据协议和例外生成，按客户端 ID 返回 `protocol, baseUrl, models, auth, modelOptions`。未保存统一地址的旧记录继续按原 `clients` 读取。`provider` 表示启动哪个客户端，`supplierId` 表示访问哪家服务。
- [启动方案](../../internal/agent/launch.go)用 `id, name, executable, config, model, modelOptions` 描述一种启动方式。程序路径留空时优先使用看板安装的版本，找不到时按 `PATH` 查找。原生配置仅保存名称或路径，当前选择由客户端各自的 `activeId` 表示，空值恢复默认。
- [方案存取](../../internal/modules/agents/service/launches.go)按客户端保存完整列表。`PUT /api/v1/providers/{providerId}/launches` 一次提交列表和当前选择。所有项目共享，代理配置可以固定使用其中一种。已开始的进程保留原参数。检测只检查程序是否可执行、配置路径是否存在且类型匹配。配置名称、登录、模型和工具可用性由客户端实际执行时确认。
- [代理配置](../../internal/modules/agents/service/profiles.go)维护用于工作的命名配置。保存新的配置及切换项目默认时只接受外部代理。旧配置保留 ID 和历史，替换其中的代理类型后原引用继续生效。旧固定值要由用户明确更换，执行时不会自动转给其他客户端。

### 模型发现与应用

[保存供应商](../../internal/modules/agents/service/suppliers.go)时先验证名称、地址、协议和已有引用。可用 `apiKey` 写入独立密钥文件，未指定引用名时自动生成。保存后按记录 ID 重新读取供应商和密钥，再发起 [GET 模型目录](../../internal/agent/discovery.go)。查询期间不占用数据库事务。密钥缺失时返回 `missingKey`，获取失败时随保存结果返回 `refreshError`。手动刷新只接受路径中的 ID，失败时保留原目录。切换统一地址会清空旧地址的自动目录。

普通页面用 `GET /api/v1/suppliers?summary=true` 读取摘要。摘要省略顶层的手工模型 `models` 和有效目录 `catalog`，保留各客户端的实际协议、地址和默认模型。服务端在查询时剔除模型参数，只有按协议自动选择默认模型时才另读模型标识，按发现目录、手工配置的顺序复用客户端选择规则。旧版记录保留原有 `clients`。

在代理配置、任务操作、交互回答或蓝图中编辑代理值时，[代理表单](../../web/fields.js)用 `GET /api/v1/suppliers/{supplierId}` 读取当前供应商详情。切换供应商后按新选择更新候选，保留已填写的模型。供应商管理页仍用 `GET /api/v1/suppliers` 读取完整列表，支持跨供应商按模型标识搜索、统计数量和编辑手工参数。以上读取均使用本地数据，不刷新上游目录。

| 主要协议 | 默认目录 | 认证与分页 |
| --- | --- | --- |
| [OpenAI Responses 和 Chat Completions](https://developers.openai.com/api/reference/resources/models/methods/list/) | `/v1/models` | Bearer。已有路径前缀时保留路径，读取 `data`，按 `after` 续页 |
| [Anthropic Messages](https://platform.claude.com/docs/en/api/models/list) | `/v1/models` | `anthropic-version` 配合 `x-api-key` 或 Bearer，按 `after_id` 续页 |
| [Gemini](https://ai.google.dev/api/models) | `/v1beta/models` | `x-goog-api-key`。去掉模型名称的 `models/` 前缀，按 `pageToken` 续页 |

只访问已保存的地址，不跟随重定向。整次请求限时 15 秒，所有页面的响应体合计上限 4 MiB，错误只返回摘要。按 ID 去重，跳过已知的非对话模型。`catalog` 由服务端刷新，`models` 保存手动字段。读取时用[参数合并逻辑](../../internal/agent/models.go)依次采用手工配置、网关返回值和内置数据。未知值不写入客户端配置。修改手工参数不再请求目录。

统一供应商和模型元数据参考 [CC Switch](https://github.com/farion1231/cc-switch/blob/main/src/components/universal/UniversalProviderFormModal.tsx) 的[参数处理](https://github.com/farion1231/cc-switch/blob/main/src/lib/modelsDev.ts)，按客户端分别设置模型的做法参考 [AI Toolbox](https://github.com/coulsontl/ai-toolbox)。内置参数由 [models.dev](https://github.com/anomalyco/models.dev) 的公开数据生成，随程序分发[许可](../../web/vendor/models-dev.LICENSE.txt)。维护时从 [api.json](https://models.dev/api.json) 下载到 `.tmp/models-dev.json`，执行 `node tools/model-catalog.mjs .tmp/models-dev.json`。运行时不依赖该站点。

`POST /api/v1/suppliers/{supplierId}/apply` 在一个事务内写入所选客户端的默认值和代理配置的引用。`model` 缺省保留原值，空字符串清空配置中的模型，其余值固定模型。任一目标不兼容时整批回滚。`PUT /api/v1/providers/{providerId}/supplier` 仍可单独切换客户端，置空恢复原生配置。

### 按次转接模型协议

供应商支持客户端原生协议时优先直连，即使它在协议列表中排在后面。OpenCode 能直接使用四种协议，按客户端例外或供应商首选协议连接。其余客户端缺少原生接口时，沿用客户端自己的模型请求和会话，只把请求与回复转换到供应商的首选协议。转接需要选定具体模型。

| 客户端 | 原生直连 | 需要本机转接的上游 |
| --- | --- | --- |
| Codex | OpenAI Responses | Chat Completions、Anthropic Messages、Gemini |
| Claude Code | Anthropic Messages | Chat Completions、OpenAI Responses、Gemini |
| Gemini CLI | Gemini GenerateContent | Chat Completions、OpenAI Responses、Anthropic Messages |

[启动客户端](../../internal/agent/cli.go)时为本次调用创建[本机接口](../../internal/agent/relay.go)，监听 `127.0.0.1` 的随机端口。客户端只拿到本次地址和临时凭据，供应商密钥仅用于请求已选定的上游。转接只开放对应的生成接口，使用保存的地址、协议和选定模型，不跟随重定向，不记录 HTTP 正文。客户端退出或任务取消时关闭监听及未完成的请求。后续轮次仍由客户端根据原生会话标识加载上下文、调用工具和决定何时结束。

转接默认使用主模型。Claude Code 请求体中的 `model` 匹配本次明确指定的系列、子代理或备用模型时，转发对应模型。Gemini CLI 从生成请求路径识别代码库调查模型，`inherit` 沿用主模型。客户端请求其他模型时仍使用主模型。上游的请求路径和请求体共用此次选择。

[协议转换](../../internal/agent/wire/wire.go)只复用 [CLIProxyAPI v6.10.9 的内置转换器](https://github.com/router-for-me/CLIProxyAPI/tree/v6.10.9/sdk/translator/builtin)，[MIT 许可](../../web/vendor/CLIProxyAPI.LICENSE.txt)随程序分发。运行时不启动该项目的代理服务、账号管理或模型目录更新。普通请求返回 JSON，流式请求按 SSE 事件即时回写，单次请求内保留文本和工具参数的增量状态，处理结束事件与用量。Gemini 省略调用 ID 时，按函数名与调用顺序关联结果。

[结束原因](../../internal/agent/wire/finish.go)在转换前读取。达到输出上限和内容过滤分别映射到 Responses 的 `max_output_tokens / content_filter`、Claude 的 `max_tokens / refusal`、Gemini 的 `MAX_TOKENS / SAFETY`。Responses 同时标记 `incomplete`，流式终止事件为 `response.incomplete`。流式回复须有上游结束标记，Claude 还需收到 `message_stop`。提前断流、只有 `[DONE]` 或无法识别的结束原因均按转接失败处理。

跨协议优先支持文本和普通函数工具。协议之间没有对应字段的功能可能丢失，例如 Codex 的工具命名空间、供应商托管搜索、专有推理选项及缓存控制。转接不提供独立的计数、文件上传或服务端会话接口。依赖这些能力时应使用原生接口。上游还需支持所选模型的工具调用和请求的流式模式。

## 代理值与优先级

「调用 Agent」用 `agent:agent` 开始新对话。「继续会话」用 `session:session` 续接已有对话。两个输入类型独立，均无隐式转换。代理值描述如何发起调用，登录和原生对话由客户端维护。可复制下列值作为代理常量，修改变量不影响原配置。

```json
{
  "provider": "codex",
  "model": "",
  "modelOptions": {"reasoningEffort": "high"},
  "instructions": "先列出影响范围，再给出审查结论。",
  "mcpIds": ["mcp:docs"],
  "skillIds": ["skill:review"]
}
```

| 取参项 | 决定顺序 | 在详情里保留 |
| --- | --- | --- |
| `agent` | 先取连线值，再取引脚默认。新节点跟随项目，可指定命名配置 | 来源、当时的名称与完整代理值 |
| `supplierId`、`launchId` | 两者独立选择。省略或空字符串跟随该客户端当前默认值，`native` 固定原生配置或自动查找程序，其他 ID 固定引用对应记录 | 供应商 ID、名称、协议与地址，启动方案内容和实际程序路径 |
| `model` | 节点 → 代理值 → 启动方案 → 供应商的客户端例外 → 供应商默认或按协议匹配的模型 → 客户端默认模型。代理变量写入 `""` 会清空其配置模型 | 节点指定、最终请求、实际报告模型分开。未报告不推断 |
| [`modelOptions`](../../internal/agent/model_options.go) | 按客户端分别校验，每个字段依次取代理值、启动方案、供应商客户端例外中的首个非空值 | `effectiveModelOptions` 记录传给客户端的参数，包含自动补全的 Codex 推理强度和 Claude Code 系列模型 |
| `instructions` | 取本次代理值提供的指令 | 当次输入 |
| `mcpIds`、`skillIds` | 两项分别处理。未提供时按代理配置合并，`mcpOnly`、`skillOnly` 为真时忽略相应客户端默认。显式列表整体替换，`[]` 只清空对应一项 | 继承或覆盖、当时选中的名称、ID 和来源 |
| `prompt` | 先取连线，再取默认值。有值就直接使用，包括空字符串 `""`。未提供时展开 `config.template` | 本次请求的提示词与实际引用字段 |
| `directory` | 省略时在项目根目录执行，指定子目录时按项目相对路径解析 | 本次工作目录 |
| `timeout` | 单次调用的秒数。0 或省略沿用全局调用时限 | 实际调用时限 |
| `session` | 只用于「继续会话」。按项目读取首轮绑定，本轮只接受提示词、具名输入输出和超时设置 | 内部会话引用与实际使用的配置 |

蓝图单独写入代理变量的 `provider` 时，仅在客户端改变后清空该代理的 `modelOptions` 并解除原客户端的具名启动方案。嵌套代理也遵循此规则。原生选择 `launchId: "native"`、供应商、主模型等通用设置保留。

每次新对话都重新取参。续接保留首轮确定的客户端、可执行程序、启动方案、供应商、主模型、模型选项、工作目录和扩展 ID。「获取会话代理」只带出合并后的显式模型选项，自动推导的参数在新对话中重新计算。启动时读取配置文件、当前密钥和选定的扩展条目。常量跟随图版本，变量读取实时值，赋值动作的输出取该步骤完整快照。详见[切换模型样例](examples/review-agent.json)。

## 执行接口和调用记录

[节点入口](../../internal/modules/agents/service/runner.go)负责准备请求。[调用服务](../../internal/modules/agents/service/call.go)统一驱动轮次、校验输出、决定修正或等待。[调用记录](../../internal/modules/agents/service/history.go)负责按项目、任务和会话查询摘要、事件及额度观测。[Runner](../../internal/modules/agents/service/service.go) 接收 [agent.Request](../../internal/agent/agent.go)，根据 [命令行适配器](../../internal/agent/cli.go) 启动进程。命令异常退出时同时保留可得的标准输出与错误信息。

| 边界 | 输入 | 返回和副作用 |
| --- | --- | --- |
| `GET /api/v1/providers` | 客户端安装状态和已保存的方案 | 程序路径、可用性、方案及当前默认模型、扩展、会话和输出能力 |
| `Run` | 可取消上下文、供应商接口与密钥名称、启动方案、代理与模型、工作目录、提示词、选定扩展、原生会话标识、进度回调 | `agent.Result` 包含本轮回复、客户端返回的会话标识及上报的模型和用量。每次启动独立进程 |
| `Server.Tools` | 服务 ID、工作目录 | 工具名、说明、参数定义及可用输出定义 |
| `Server.Call` | 可取消上下文、服务、工具名、参数 | 工具原始内容、可识别的结构化结果或调用错误 |

执行前在 `steps.call_json.requested` 记录来源、代理值、有效模型和扩展选择。`source` 取 `project / profile / literal / wire / session`，分别对应跟随项目、指定配置、固定值、数据线或已有会话。连线时 `sourceNode` 记录实际取值的节点名称。`prompt` 保存任务提示词及首轮代理指令，`responseInstructions` 保存本次选用的执行指令与结果要求。`interactive` 记录是否选择 Codex 双向交互。`agent` 保存首轮引脚原值或续接时的代理配置，`supplier` 保存本次接入快照，`launch` 保存命名启动方案快照，`executable` 记录检测到的程序。`mcpMode, skillMode` 标明继承、覆盖或沿用会话选择，`extensions` 保存最终提供的条目摘要。

`outputs_json` 存业务回复、会话引用及通过校验的动态输出。步骤结束时，`call_json.reported.status` 记录最终结果，`corrections` 记录实际修正次数。具名输出校验通过时，代理提供的补充说明单独保存到 `reported.summary`。校验失败时仍保留可用的会话引用，便于从失败分支继续处理。进度和修正原因写入 `run_logs`。启动方案只记录配置路径或名称。

`reported.calls` 包含首轮、自动修正、回答续接、结束当前轮后补充和额度恢复，`durationMs` 累加各轮执行器耗时，包含报错轮次，不计排队时间。`usageCalls` 统计其中有总词元数的调用次数，便于核对用量覆盖情况。一次客户端调用内部可能发出多个模型请求。`reported.model` 取最近一次有报告的轮次。客户端只给出分模型计数时，按模型名排序并列出。

`reported.usage` 逐轮累加，输入 `inputTokens` 已包含缓存读取和写入，输出 `outputTokens` 已包含推理。明细 `cachedInputTokens`、`cacheWriteTokens`、`reasoningTokens` 不再重复计入总量。`totalTokens` 优先使用已报告的总数，否则在输入、输出均已知时相加。未上报的字段省略，旧记录仍可查看。

### 客户端安装与密钥

[安装任务](../../internal/modules/agents/service/install.go)只由用户在客户端页面发起。每个客户端最多有一项待完成的操作，所有客户端共用一个安装名额，不占代理并发名额。任务状态及最近 80 行日志保留在内存，经事件流通知页面更新。进程退出会取消安装，重启和保存设置都不会发起安装。

[安装器](../../internal/agent/install.go)按固定包名和正式版本号执行 npm。优先复用已准备好的独立环境或系统环境。[运行环境](../../internal/agent/node.go)按平台选择官方包，校验后仅解压 Node.js 和 npm。安装在独立目录完成，检查入口及版本命令后再将目录切换为 `cli/<客户端>`。卸载保留系统程序和共享运行环境。

[运行设置](../../internal/board/settings.go)在数据目录下保存 `settings.json`。[密钥管理](../../internal/modules/agents/service/keys.go)将密钥单独写入 `credentials.json`。配置写入成功后替换内存快照，调度器重新检查队列。密钥按本次调用解析，客户端原生密钥仅传给对应客户端，供应商和 MCP 按名称引用。后台值不写入看板进程环境、代理配置或会话绑定。

### 客户端原生配置

单向调用用 `--model` 接收主模型。首轮和续接默认按[免审批模式](../configuration.md#执行权限)启动，代理可以修改运行账户有权写入的工作目录外文件。Linux 和 macOS 上 Claude Code 要求以非 root 用户运行。

| 客户端 | `modelOptions` 的落点 |
| --- | --- |
| Codex | `reasoningEffort` 优先于模型目录中的推理强度，经 `-c model_reasoning_effort=…` 传入。可选 `minimal`、`low`、`medium`、`high`、`xhigh`、`max`、`ultra`，具体支持范围取决于客户端和模型。供应商提供上下文窗口时还设置 `model_context_window` |
| Claude Code | `haikuModel`、`sonnetModel`、`opusModel` 分别覆盖 `ANTHROPIC_DEFAULT_*_MODEL`。未填时，直连按目录匹配系列，缺少或转接时沿用主模型。`subagentModel` 设置 `CLAUDE_CODE_SUBAGENT_MODEL`，`fallbackModel` 通过 `--fallback-model` 传入。已知限制传给 `CLAUDE_CODE_MAX_CONTEXT_TOKENS` 和 `CLAUDE_CODE_MAX_OUTPUT_TOKENS` |
| Gemini CLI | 指定供应商后，将 `investigatorModel` 合并到 `agents.overrides.codebase_investigator.modelConfig.model`。使用原生接入时忽略该字段，避免为此切换登录和历史目录 |
| OpenCode | `smallModel` 在 1.x 设置 `small_model`，2.x 设置 `agents.title.model`。指定供应商时为主模型和轻量模型分别提供目录参数。1.x 要求上下文和最大输出同时存在才传 `limit`，推理能力使用 `reasoning`。2.x 的[模型配置](https://github.com/anomalyco/opencode/blob/dev/packages/schema/src/config/provider.ts)可单独指定两项限制和 `capabilities.reasoning.supported` |

| 接入 | 启动方案、供应商与扩展 |
| --- | --- |
| Codex | `codex exec --profile` 选择已有命名配置。指定供应商时用 `-c` 传入 [Responses 接口和密钥环境变量名](https://developers.openai.com/codex/config-advanced/)。MCP 通过本次命令参数及环境注入，不支持旧版 SSE。多项服务共享同名环境变量时，解析出的值须一致。冲突时启动前提示两个服务名和变量名，隐藏变量值 |
| Claude Code | `claude -p --settings` 指定设置文件。选择供应商时按[宿主管理选项](https://code.claude.com/docs/en/env-vars)设置 `CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST`、`ANTHROPIC_BASE_URL` 及 API Key 或 Bearer 变量。本次服务用 `--mcp-config` 单独提供 |
| Gemini CLI | 用 `GEMINI_CLI_HOME` 指定用户目录。指定供应商或附加 MCP 时，在 `VK_DATA_DIR/sessions/<会话引用>` 合并指定的 `.gemini/settings.json` 和本次设置。调用结束删除临时设置，保留会话文件。供应商地址用 [`GOOGLE_GEMINI_BASE_URL`](https://geminicli.com/docs/reference/configuration/)，有密钥时选 `gemini-api-key`，无密钥网关使用 `gateway` 和外部认证。保留项目自身的认证约束 |
| OpenCode | 用 `OPENCODE_CONFIG` 指定配置文件。通过 `OPENCODE_CONFIG_CONTENT` 合并本次[供应商](https://opencode.ai/docs/providers/)和 MCP。2.x 用 `--standalone`、`providers` 和 `mcp.servers`，旧版使用 `provider` 和 `mcp`。为模型名加本次供应商前缀 |

### 提示词与会话

「调用 Agent」和「继续会话」收到完整 `prompt` 时跳过全部模板具名输入。使用模板时只读取实际引用的参数。跳过的参数不解析连线或默认值，也不会把相应的上游函数写入本次求值记录。代理、会话、超时等固定输入仍按各自的规则取值。

`config.args` 使用带类型的具名输入，`template` 是文本段和引用段的有序数组。`{"input":"card","path":["title"]}` 只插入标题，`{"input":"card"}` 插入完整任务。文本原样插入，数字、逻辑、结构体和数组用 JSON 表达。缺省可选字段用空片段表示，输入记录仍保留未提供语义。每轮按需加入输出约束。代理指令、技能正文和 MCP 说明仅在首轮写入提示词，MCP 服务配置每轮提供。其余任务、变量、历史和未引用字段不自动拼入。

[会话绑定](../../internal/modules/agents/service/sessions.go)将蓝图引用映射到原生会话。首轮客户端正常返回会话标识时，`agent.call` 输出 `session`。自定义启动脚本可直接返回符合下方格式的结果，无会话标识时仅支持单次调用。续接成功时 `session.continue` 传出同一个引用。缺少会话、客户端拒绝恢复或返回不同标识时走失败分支。

| 客户端 | [回复解析](../../internal/agent/reply.go) | 续接命令参数 |
| --- | --- | --- |
| Codex | 从 JSON 事件读取 `thread_id`、末条代理消息和轮次结束时的 `usage` | `exec … resume <id> -` |
| Claude Code | 读取 `session_id`、`result` 和 `usage`，用 `modelUsage` 补齐缺少的明细 | `--resume <id>` |
| Gemini CLI | 读取 `session_id` 和 `response`，按 `stats.models` 汇总各模型的 `tokens` | `--resume <id>` |
| OpenCode | 读取 `sessionID` 和文本片段，累加各个 `step_finish` 的 `part.tokens` | `run --session <id>`，2.x 先用 `session export` 检查原对话仍存在，丢弃导出内容，避免客户端自动新建 |

项目更换目录后，原会话关联仅供查看，即使改回原路径也不能继续。续接时还会检查原工作目录是否仍在当前项目内。

「获取会话代理」输出首轮确定的代理值，可接入「调用 Agent」另开对话。会话历史、上下文保留和压缩均由客户端管理，看板不会回放步骤记录。跨次执行的连线示例见[任务讨论](nodes.md#在同一张任务上继续讨论)，目录要求见[配置说明](../configuration.md#选择代理和模型)。

## 过程和交互

[逐行适配](../../internal/agent/events.go)在完整行到达时提取公开消息和工具状态。Codex 的推理事件不进入时间线。OpenCode 按同一消息 ID 拼接文本，最终结果仍由原有解析器提取。Claude Code、Gemini CLI 和单次脚本以返回内容为准。诊断日志与结构化事件分别展示。

打开「Codex 实时交互」后，[双向适配](../../internal/agent/codex_live.go)通过标准输入输出连接 `codex app-server`，用 `thread/start` 或 `thread/resume` 指定目录、模型和按需审批策略，`turn/start` 发送提示词和输出约束。即时补充等待 `turn/steer` 回应。原生请求绑定客户端请求 ID、步骤和轮次。只支持当次批准或拒绝，不授予永久权限。秘密输入不能通过待处理收集。详见[客户端实测范围](agent-runs.md#真正的运行中交互)。

「生成交接内容」从指定会话在当前项目最近结束的已采集调用，或本执行路径上最近的代理步骤选取材料。用户在「待处理」核对后将 `text` 连到新「调用 Agent」的提示词，来源写进 `handoffStep`，原生会话、密钥和账号配置由各客户端独立管理。

## 无人值守回复与具名输出

[代理回复协议](../../internal/modules/agents/service/reply.go)为「调用 Agent」和「继续会话」生成相同的执行约定。每轮在任务、技能和 MCP 说明之后追加指令，要求代理根据项目现状自主选择方案、验证成果并给出结论。代理无法独立解决的问题以受阻或失败结束。默认模式下不把普通提问当成暂停信号。开启「允许 Agent 提问」后，提示词和输出约束增加 `needs_input`。

四种客户端都按下列格式提供最终回复。例如，开发代理完成了一次评估并给出业务结论。

```json
{
  "status": "completed",
  "reason": "",
  "summary": "",
  "outputs": {"complete": false, "report": "已实现导出，分页测试未通过"}
}
```

| 状态 | 回复内容与蓝图出口 |
| --- | --- |
| `completed` | 未声明具名输出时，`summary` 填写完整正文，`outputs` 为 `null`。有具名输出时，`outputs` 按字段 ID 提供业务对象。`raw` 引脚在这两种情况下分别显示为「回复正文」和「结果 JSON」，对应完整正文和业务对象的 JSON。有效的 `false` 或「不通过」也走成功出口 |
| `needs_input` | 仅在允许提问时有效。`reason` 是明确问题，`summary` 为进度，`outputs` 必须为 `null`。有可续接会话时原步骤等待答复，否则按受阻处理 |
| `blocked` | 缺少必要条件，在 `reason` 写明原因，`summary` 可记录进度，`outputs` 为 `null`。走失败出口，错误码为 `agent_blocked` |
| `failed` | 已尝试执行但无法完成，按受阻时的格式说明失败原因。走失败出口，错误码为 `agent_failed` |

内部状态与业务字段分开。业务字段仍可叫 `status` 或 `outputs`。逐项检查必需字段、基本类型、枚举值、结构体字段和数组元素，整组校验通过后才发布具名输出。受阻或失败时，`raw` 显示进度，没有进度时显示原因。无法解析时保留最后一轮原文。

Codex 新建和续接都使用 [`--output-schema`](https://learn.chatgpt.com/docs/non-interactive-mode) 传入根据业务类型生成的 JSON Schema，`--json` 用于读取事件。协议转接或供应商可能无法保留原生约束，因此所有客户端都使用同一套回复校验。生成问卷等任务可以正常返回问句，校验不根据标点猜测是否需要交互。

遇到非结构化提问、缺失状态、格式错误或业务字段校验失败时，[代理调用](../../internal/modules/agents/service/runner.go)向同一原生会话说明错误，要求沿用现有进度，最多修正两次。三轮共用一个步骤、一次并发名额和一个截止时间。无会话、修正耗尽、明确受阻或失败、程序出错和超时都直接走失败出口。若自动修正调用报错，失败出口仍可读取上一轮已确认的会话引用。用户停止或服务中断仍遵循[执行状态规则](runtime.md#执行状态与停止)。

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
- [扩展管理](../../internal/modules/agents/service/extensions.go)允许新建、编辑、移除、按客户端单项或批量启停。列表只返回摘要。编辑详情用 `••••••` 替代 MCP 环境变量和请求头的明文值，沿用占位符时按原键取回旧值。技能编辑和导出保留名称、说明和正文。
- 选择 MCP 或技能时，按 ID 从库解析，保留 [agent.go](../../internal/agent/agent.go) 的技能正文与资源路径注入。`[]` 表示应用本次不附加该类扩展，客户端自行读取的原生配置另行说明。库条目已移除时指出缺失项。
- 独立 `mcp.call` 的 `config` 保存 `serverId, tool, inputSchema, outputSchema`，输出声明可缺省。可通过 `inputTypes` 按参数名绑定项目类型，通过 `outputType` 指定结果类型。编辑时读取服务工具目录，按参数属性生成引脚，用 `inputSchema.required` 标记运行时必填项，默认值仍按引脚规则设置。字符串、数值、逻辑、同型数组按对应类型映射，枚举与固定对象绑定明确的类型定义。无法表达的参数用标注为 JSON 的文本输入，调用前解析。工具必填项取参后仍缺少时，指明字段并走失败出口。
- 调用复用 [mcp.go](../../internal/agent/mcp.go) 的连接逻辑，按实际参数调用一次。可映射的结果在 `value` 输出对应类型，否则 `value:text` 为 JSON 文本，`raw` 保留原始结果。工具报告失败走失败出口。独立调用没有 Agent 步骤，不消耗 Agent 并发额度，重启按外部调用处理。

## 并行审查联调

[并行审查样例](examples/parallel-review.json)从任务操作取任务快照和检查要求，主代理输出检查要点。`fork` 拆为测试与审查，两路分别使用项目默认代理和审查变量。成功出口接 `merge.in0` 和 `merge.in1`。汇总节点通过 `plan.session` 继续主代理原对话，显式接入要点、测试结果、审查结论和必要的错误信息，展示总结后执行 `ui.choose.multiple → foreach → task.create`。遍历节点展开当前建议的 `title`、`content` 两个字段，直接接入创建任务的对应输入。本例将测试与审查节点的失败出口也接到各自的汇合输入，并把错误文本传给汇总。关闭「运行测试」时「判断」的「假」直接接入 `merge.in0`，汇总收到 `tested=false`，测试结果未提供。

| 模拟返回或决定 | 可核对的步骤 |
| --- | --- |
| `plan` 返回 `{"points":["筛选条件","文件编码"]}` | `test` 与 `audit` 各得到两项要点 |
| `test` 返回 `{"passed":false,"failures":["空结果"]}`，`audit` 返回 `{"verdict":"reject","issues":["未导出表头"]}` | 都走正常出口，两路各记一次。先后次序不影响汇总取值 |
| `summary` 返回 `report` 和三条 `followUps`，提交 `[0,2]` | `show` 显示结果，`select` 返回两份建议，`create` 共执行两次 |
| `select` 提交空列表或取消 | 前者经过空遍历，后者走 `cancel` 展示取消说明，两者均不建卡 |

把代理并发上限设为 1 时，两路调用依次完成，不会由等待汇合的主代理占住名额。设为 2 时，两路可以重叠运行。它们默认在同一项目目录工作，写文件顺序由蓝图安排，不保证相互隔离。
