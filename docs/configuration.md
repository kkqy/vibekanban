# 运行与配置

[返回快速入门](../README.md)

**外部代理按免审批模式启动。** 代理可以直接执行命令，也可能改动项目工作目录之外、运行账户有权写入的文件。部署前请查看[执行权限](#执行权限)。

## 启动配置

本机使用默认值即可直接启动。监听地址、数据目录和远程账号在启动时读取。使用 [Compose 模板](../compose.yaml) 时，先取消对应行的注释，通过同目录的 `.env` 或终端环境设置，再执行 `docker compose up -d`。

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `VK_ADDR` | `127.0.0.1:8080` | HTTP 监听地址和端口 |
| `VK_USERNAME` | 空 | 远程访问用户名 |
| `VK_PASSWORD` | 空 | 远程访问密码，任一凭据为空时拒绝远程访问 |
| `VK_DATA_DIR` | `./data` | 数据库、后台设置、密钥、托管客户端、会话和运行数据 |

## 系统设置

点击页面右上角的齿轮即可修改。保存后立即生效。已有项目目录、默认配置和执行中的调用保持原样。

| 设置 | 初始值 | 旧部署可用的环境变量 |
| --- | --- | --- |
| 新项目默认客户端 | 按 Codex、Claude Code、Gemini CLI、OpenCode 的顺序选择首个可用程序 | `VK_DEFAULT_AGENT` |
| 代理并发上限 | 所有项目共用 3 个名额。调高会唤醒排队调用，调低不终止已有调用 | `VK_CONCURRENCY` |
| 单次调用时限 | `30m`。支持 `90m`、`2h` 等。适用于代理和独立 MCP 调用，不含排队、交互及汇合 | `VK_TIMEOUT` |
| 默认项目目录 | `./projects`。用于新建、克隆和解析项目相对路径 | `VK_PROJECTS_DIR` |
| 扩展导入目录 | 看板运行用户的主目录，用于扫描 MCP 和 Skills | `VK_IMPORT_DIR` |

看板只在用户点击安装后下载客户端，启动和保存设置都不会触发安装。首次保存运行设置前，以上旧环境变量可提供初始值。保存后以数据目录中的 `settings.json` 为准，重启也不会再被这些变量覆盖。目录会按服务启动位置转为绝对路径。使用容器时应填写容器内可见路径。

### 安装和管理客户端

1. 打开「代理中心 → 客户端」。缺少程序时点击「安装最新版」或「指定版本」。支持 Codex、Claude Code、Gemini CLI 和 OpenCode。安装在后台逐个执行，可离开页面，稍后查看进度、日志或取消。失败后可重试。
2. 安装过程复用已有的 Node.js 20 及以上版本和 npm。缺少可用环境时，看板下载 [Node.js 24 官方发行包](https://nodejs.org/dist/latest-v24.x/)，按 [SHA-256 清单](https://nodejs.org/dist/latest-v24.x/SHASUMS256.txt) 校验，保存到 `cli/node`。安装需能访问 npm，独立环境还需要访问 nodejs.org。
3. 「管理版本」可检查更新、选择正式版、重装或卸载。新版本在独立目录安装，执行 `--version` 验证通过后才切换。安装中断或失败时仍可使用原版。卸载只删除看板安装的副本。系统程序、原生登录和代理配置会保留。
4. 启动时优先使用方案指定的可执行文件，其次使用看板安装的版本，最后按 `PATH` 查找系统程序。系统程序可点击「检查版本」查看版本和安装独立副本。点击「登录与密钥」查看登录命令或配置密钥。安装完成后无需重启看板。

### 密钥

「系统设置 → 密钥」支持新增、更新和清除。仅显示名称、配置状态和来源，保存后不能查看原值。密钥写入数据目录下独立的 `credentials.json`，文件未加密。Unix 系统下文件权限为 `0600`，Windows 使用[文件访问控制列表](https://learn.microsoft.com/en-us/windows/win32/api/aclapi/nf-aclapi-setnamedsecurityinfow)仅授权给看板的运行账户。备份和共享数据目录时注意保护此文件。

使用原生配置时，Codex、Claude Code、Gemini CLI 和 OpenCode 分别支持 `CODEX_API_KEY`、`ANTHROPIC_API_KEY`、`GEMINI_API_KEY` 和 `OPENAI_API_KEY`。供应商和 MCP 还可以引用自定义名称。优先使用后台保存的值，清除后恢复读取同名环境变量。更新密钥会影响后续调用，包括续接会话。登录看板的用户名与密码仍由启动环境提供。

### 项目目录与 Git

新建空白项目只需填写项目名。默认在「默认项目目录」下建立同名文件夹，也可以浏览上级目录或输入新的完整路径。打开已有项目时选择服务端目录，可直接使用普通文件夹。相对路径统一从该目录开始。修改项目设置中的路径只会改变关联，不会搬移文件。

克隆时可填写 HTTP(S)、SSH 地址（如 `git@example.com:team/orders.git`）、服务端本地仓库的绝对路径或 `file://` 地址。分支留空时跟随远端默认分支。看板调用后端的 [Git 克隆命令](https://git-scm.com/docs/git-clone)，Git 会保留远端地址。看板拒绝带用户信息的 HTTP(S) 链接、含密码的 SSH 链接及带查询参数或片段的链接。私有仓库请预先为运行看板的系统用户配置 [Git 凭据](https://git-scm.com/docs/gitcredentials)或 SSH 密钥，并确认能在服务端非交互访问。

项目名称不区分大小写。系统同时检查已登记的名称、项目路径和磁盘上已有的文件与目录。克隆时自动生成的名称和路径使用首个可用编号，如 `orders`、`orders-2`、`orders-3`。手填值冲突时需要确认建议或自行修改。相同仓库可克隆多次，分别关联独立的目录和看板。

### 选择代理和模型

在「代理中心 → 客户端」安装或检测已有程序。使用原生配置时，先按客户端要求完成登录。需要切换网关或为不同工作分配账号时，按下面的三层设置。

1. **添加供应商**　在顶部「供应商」填写名称、接口根地址和主要协议。可选用预填地址，或填写自建网关。保留服务商要求的路径前缀，不要在地址中加入 `/models`、`/responses` 等请求路径、凭据或查询参数。可直接输入新密钥、引用已有密钥或环境变量、选择无需密钥。直接输入时看板会生成一个独立的密钥名称，原值只保存在密钥文件中。
2. **获取和调整模型**　「其他兼容协议」只勾选供应商本身已支持的协议。若某个客户端需要不同的接口根地址、默认模型或 OpenCode 协议，展开「按客户端调整」填写。点击「保存并获取模型」，看板根据主要协议查询模型目录。
3. **应用到代理**　选择要设为默认的客户端，或直接勾选要固定到这家供应商的代理配置。批量指定代理时可保留各自的模型、清空模型让其跟随默认值，或统一指定一个模型。指令、启动方案和扩展选择会保留。只影响新对话。
4. **单独调整**　在「代理中心 → 客户端」可切换默认供应商，用「新建方案」保存程序路径、原生配置和默认模型。在「代理配置」中可以跟随这些默认值、固定一条记录，或固定使用客户端原生配置。可以将同一份配置设为多个项目的默认代理。

例如，在「系统设置」添加 `TEAM_API_KEY`。新增「团队网关」，选择 OpenAI Responses 并引用 `TEAM_API_KEY`。保存后将它设为 Codex 的默认供应商。「日常开发」跟随默认，「独立审查」固定另一家供应商。两份配置可以同时运行，切换默认只影响「日常开发」新开的对话。

#### 模型目录和参数

「刷新模型」只读取已保存的统一地址，不会发送项目内容或发起对话。一次获取最多等待 15 秒，所有分页合计最多读取 4 MiB，不跟随重定向。使用本地服务时，应确保看板进程能访问该地址。缺少密钥时可先保存，补齐密钥后点击「刷新模型」。同一地址刷新失败会保留上次成功的列表。若供应商没有目录接口，可直接「添加模型」。

主要协议为 OpenAI Responses 或 Chat Completions 时，根地址优先查询 `/v1/models`，自定义路径优先在原路径后加 `/models`。若接口返回 404 或 405，看板再尝试另一种路径。例如，填写 `/proxy` 后若从 `/proxy/v1/models` 获取成功，两种 OpenAI 协议的直连和转接都会使用 `/proxy/v1`。填写的地址保持原样，每次刷新都会先尝试常规路径。明确填写的 `/v1` 后缀和客户端专用地址不参与自动切换。

参数按**手动设置 → 供应商返回值 → 内置模型目录**逐项补齐。内置参数来自 [models.dev](https://github.com/anomalyco/models.dev)，运行时离线查询。未知项显示为「—」，交给客户端处理。点击模型行的编辑按钮可改显示名称、上下文窗口、最大输出、推理能力和 Codex 推理强度。上下文和输出按 Token 计。移除手动配置可恢复自动参数。刷新模型不会覆盖手动设置。

未指定供应商默认模型时，看板根据实际访问的供应商协议优先匹配 GPT、Claude 或 Gemini 系列，找不到时使用列表首项。可以点击「设为默认」或单独指定客户端默认模型。旧版供应商保留原有客户端范围和接口。编辑并保存统一地址后即可自动获取模型并启用按次转接。检查原有客户端例外设置，清空对应项即可跟随统一配置。

#### 原生直连和按次转接

「多协议网关」会预选下表中的四种协议。「CLIProxyAPI」还会预填本机地址 `http://127.0.0.1:8317`。请根据网关实际配置取消不支持的协议。看板在容器中运行时，需改填容器能够访问的网关地址。

| 客户端 | 原生协议 | 直连时的接口地址与模型 |
| --- | --- | --- |
| [Codex](https://developers.openai.com/codex/config-advanced/) | OpenAI Responses | 例如 `https://api.openai.com/v1`。传递模型、已知的上下文窗口和推理强度 |
| [Claude Code](https://code.claude.com/docs/en/llm-gateway-connect) | Anthropic Messages | 例如 `https://api.anthropic.com`。按网关选择 `x-api-key` 或 `Bearer`。设置模型、Haiku / Sonnet / Opus 对应模型和已知的上下文、最大输出，实际限制遵循[客户端规则](https://code.claude.com/docs/en/model-config) |
| [Gemini CLI](https://geminicli.com/docs/reference/configuration/) | Gemini API | 例如 `https://generativelanguage.googleapis.com`。传递模型，CLI 自行补充 API 版本并决定其余模型参数 |
| [OpenCode](https://opencode.ai/docs/models/) | OpenAI Chat Completions、OpenAI Responses、Anthropic Messages、Gemini API | 使用网关的实际模型标识，运行时必须能确定模型。直连 Anthropic 时使用供应商选择的认证方式。传入已知的推理能力。1.x 要求上下文与最大输出同时提供，2.x 可单独指定 |

客户端优先使用原生协议。OpenCode 可直连全部四种协议，默认跟随主要协议。Codex、Claude Code 和 Gemini CLI 各自使用一种原生协议。供应商缺少对应协议时，看板会把请求转换为另外三种协议中指定为主要协议的那一种，并将响应转回客户端需要的格式。此时「按客户端调整」中的地址应填写供应商提供的主要协议地址。

例如，网关只支持 OpenAI Chat Completions，就将它选为主要协议，其余选项留空。Codex 会显示「按次转接 · Responses → Chat」。若网关也提供 OpenAI Responses，勾选后 Codex 将原生直连。转接前必须能确定供应商模型。自动获取失败时，可手动添加模型，或在代理配置中填写实际模型标识。各协议支持的功能不同，依赖供应商专用工具或推理选项时请优先使用原生直连。

转接默认使用主模型。Claude Code 请求已明确指定的系列模型、子代理模型或备用模型，或 Gemini CLI 请求已指定的代码库调查模型时，看板按该模型转发。请填写供应商实际支持的模型标识。客户端自行选择的其他模型仍按主模型转发。

供应商记录只保存密钥名称。直连时看板将密钥交给客户端。转接时，客户端使用独立的临时凭据连接本机随机端口，看板使用供应商密钥向已保存的地址转发请求。转接服务不跟随重定向，不记录请求和响应正文，调用结束即关闭。客户端始终负责发起模型请求、选择工具和管理对话。外部账号的登录和授权仍在客户端或网关完成。

#### 启动方案与模型优先级

| 外部代理 | 启动方案中的原生配置 | 示例 |
| --- | --- | --- |
| [Codex](https://developers.openai.com/codex/cli/reference/) | `--profile` 对应的已有配置名称 | `work` |
| [Claude Code](https://code.claude.com/docs/en/cli-reference) | `--settings` 指定的设置文件绝对路径 | `/app/data/clients/claude/settings.json` |
| [Gemini CLI](https://geminicli.com/docs/reference/configuration/) | `GEMINI_CLI_HOME` 指定的用户目录，包含 `.gemini` 子目录 | `/app/data/clients/gemini` |
| [OpenCode](https://github.com/anomalyco/opencode/blob/dev/packages/core/src/config.ts) | `OPENCODE_CONFIG` 指定的配置文件绝对路径 | `/app/data/clients/opencode.json` |

主模型按**调用节点 → 代理配置 → 启动方案 → 供应商的客户端例外 → 供应商默认或自动匹配的模型 → 客户端默认值**取第一个非空值。使用 OpenCode 供应商或按次转接时，必须在启动前确定主模型。

其他模型选项按**代理配置 → 启动方案 → 供应商的「按客户端调整」**逐项取首个非空值。例如，在代理配置中只填备用模型，仍会沿用启动方案中的子代理模型。

| 客户端 | 可单独设置的选项 |
| --- | --- |
| Codex | 推理强度。留空时优先沿用所选模型的已知强度，实际支持的级别取决于模型 |
| [Claude Code](https://code.claude.com/docs/en/model-config) | Haiku、Sonnet、Opus 三个系列可分别指定。子代理模型用于没有自行指定模型的子代理。主模型过载或不可用时，客户端可改用备用模型 |
| [Gemini CLI](https://github.com/google-gemini/gemini-cli/blob/main/docs/core/subagents.md) | 代码库调查模型仅在选择供应商后生效。填 `inherit` 跟随主模型。只影响客户端调用内置代码库调查代理的任务 |
| OpenCode | 轻量模型在 1.x 用于轻量任务，在 2.x 用于生成会话标题。使用原生配置时填写含提供商前缀的模型名，选择看板供应商时填写实际模型标识 |

MCP 服务和技能分别选择。未提供时继承代理配置，显式空列表清空看板附加的该类扩展。客户端仍可能加载自己的配置。

每次调用启动一个新的进程。看板记录请求、可用的进度和原始回复，按具名输出检查 JSON 字段和类型。客户端负责模型调用、对话记录和上下文压缩。看板不回放历史记录，当前也不汇总令牌用量。

### 继续已有对话

四种接入都支持显式续接。「调用 Agent」新建对话，「继续会话」使用连入的会话。后者保留首轮选定的客户端、启动方案、供应商、主模型、模型选项、工作目录和扩展选择。要用同一份配置重新开始，请将「获取会话代理」的输出连接到「调用 Agent」。

请保留看板数据目录和客户端自身的会话数据。容器默认把两者都放在挂载的 `./data` 下。使用外部配置目录时，也要让该目录在重启后仍可访问。若客户端只返回文本，首次调用仍会得到回复，无法提供续接所需的会话。原会话失效时，「继续会话」走失败分支。

## 容器与远程访问

镜像带有 Git、SSH 客户端、Node.js、npm 和 CA 证书。Web 资源和数据库驱动已编入 Go 程序。仅管理任务时无需安装代理 CLI。要运行代理，请在「代理中心」安装并配置对应客户端。Compose 中所有持久化均使用相对路径的绑定挂载。

| 变量 | 用途 |
| --- | --- |
| `VK_IMAGE_TAG` | 模板使用的镜像标签，默认 `latest`。也可填已发布的版本标签，如 `v1.0.0` |

容器沿用基础镜像的默认用户。当前 [Node.js 镜像](https://github.com/nodejs/docker-node/blob/main/24/bookworm-slim/Dockerfile)没有指定运行用户，[Docker 默认以 root 运行](https://docs.docker.com/engine/containers/run/#user)，挂载目录中的新文件可能归 root 所有。看板不会更改已有文件的所有者。

使用 Claude Code 时，请用能读写挂载目录的非 root 用户运行看板。新版镜像发布后，执行 `docker compose pull` 和 `docker compose up -d` 更新容器。

容器的主目录为 `/app/data/home`，托管客户端位于 `/app/data/cli`，与任务数据一同保存在 `./data`。旧版 `/app/data/cli/bin` 下的程序仍可通过 `PATH` 使用。可在后台管理密钥，也可自行在 Compose 的 `environment` 中传入同名环境变量。

模板默认挂载 `./projects:/app/projects`。要导入配置，启用 `./imports:/app/imports:ro` 后，将「扩展导入目录」设为 `/app/imports`。修改容器内数据路径时还要同步修改对应的挂载路径。

### 访问规则

本机直连免登录。客户端连接和浏览器地址都要指向本机回环地址（包括 `localhost`），请求中也不能有代理转发标记。

通过局域网 IP、域名或反向代理访问时，在看板登录页输入 `VK_USERNAME` 和 `VK_PASSWORD`。两个变量中任意一个为空，远程访问都将返回 403。登录成功后会打开原来访问的页面。点击顶部连接状态可查看当前账号，右上角的退出按钮会让同一浏览器中共用该会话的标签页一起退出。其他浏览器不受影响。

远程用户共用一组管理员账号。登录会话只保存在服务进程内存中，浏览器使用[会话 Cookie](https://developer.mozilla.org/zh-CN/docs/Web/HTTP/Reference/Headers/Set-Cookie)，没有固定的过期时间。服务重启后需要重新登录。部分浏览器恢复窗口时也会恢复 Cookie，共用电脑请主动退出。退出看板不会停止正在执行的任务，也不会清除外部代理的会话。

- 推荐使用同机 HTTPS 反向代理转发到 `127.0.0.1:8080`。保留原始 `Host`（包括非默认端口），设置 `X-Forwarded-For` 和 `X-Forwarded-Proto: https`，转发 `Cookie` 及响应的 `Set-Cookie`，关闭 `/api/stream` 的响应缓冲。若代理把请求改写为本机直连且移除所有转发信息，服务将无法识别真实来源。
- 需要从其他机器直接连接时，设置 `VK_ADDR=0.0.0.0:8080` 以及 `VK_USERNAME`、`VK_PASSWORD`。程序本身提供 HTTP，明文连接不能保护账号密码和会话 Cookie。
- 登录、退出和其他写入都受 [Go 标准库的跨来源保护](https://pkg.go.dev/net/http#CrossOriginProtection) 约束。请从看板所在地址提交操作。

旧脚本需要从 HTTP Basic 切换到[登录接口](design/openapi.yaml)。向 `POST /api/v1/auth/login` 提交含 `username`、`password` 的 JSON。成功时返回 204，客户端后续请求携带响应中的 `vk_session` Cookie。使用 `GET /api/v1/auth/session` 查看当前登录状态，使用 `POST /api/v1/auth/logout` 退出。账号密码不正确或会话失效时，接口返回 401。

### 持久化

每个数据目录同时供一个实例使用。SQLite 数据库 `data/board.db` 保存项目、任务、蓝图版本、变量、交互请求、供应商、代理配置、扩展、会话绑定及执行历史。旧版创建的 `data/projects/<目录编号>` 继续使用原路径。新项目默认使用 `projects/<项目名>`。Compose 中填写 `orders` 会使用容器的 `/app/projects/orders`，对应宿主机的 `./projects/orders`。

使用旧版 Compose 模板升级时，请在宿主机创建可写的 `./projects`，启用 `./projects:/app/projects` 映射并重建容器。若已自行映射项目，请保留原有映射和路径。新项目指定其他位置时，应将该位置一并映射到宿主机。

卡片的「成果」收集展示信息、代理回复与工具结果。代理直接使用项目目录，同项目的并行调用能看到彼此的文件。备份时停止看板，再一起保存数据目录和关联项目。恢复时沿用原路径，旧 Git 工作树会引用项目的 `.git`。

### 升级和回退

**升级到会话版本时**，首次启动会将数据库升级到版本 5，旧蓝图和历史记录保持原样。旧的文本「会话标识」没有对应的原生对话，无法直接续接。需要保留上下文时，请用「调用 Agent」新开的会话连接「继续会话」。备份已有会话时，记得一并保留[客户端的会话数据](#继续已有对话)。

**从内置 API 代理迁移时**，启动前请取消 `VK_DEFAULT_AGENT=api` 或改为外部代理。旧的 `VK_API_BASE`、`VK_API_KEY` 和 `VK_MODEL` 已停止使用，可从看板部署环境移除。在「代理中心」点击旧配置的「更换代理」，选定客户端并核对模型名称后保存。原配置标识、指令和扩展选择会保留，引用它的项目无需重新绑定。不会自动替换写在旧图或变量中的固定代理值，执行到这些值时会提示更换。旧执行记录继续可查。

1. 停掉旧进程，备份整个 `VK_DATA_DIR` 和关联的项目目录。保留原项目目录及旧工作树。使用 Compose 时，先停服务再备份绑定挂载的主机目录。
2. 使用新程序打开旧数据目录。首次启动在一次 SQLite 事务中迁移旧任务，保留卡片编号、旧任务和原日志。原独立任务按工作目录登记项目，没有目录的任务放在「未分配」。已有项目安装默认开发和项目盘点蓝图。迁移本身不触发任何 Agent。
3. 检查任务数量、扩展和卡片的「旧版记录」。原「待验收」归入进行中，已完成仍为已完成，其余旧状态归入未完成。旧排队和运行中的任务不会重放。原工作区中的文件和补丁仍可下载。
4. 新版重启会恢复就绪队列、待回答请求和已到达的汇合分支。已经开始的外部调用会标为已中断，重试前请先检查项目中的实际改动。
5. 要退回旧版，先停止新进程并另存新数据，再恢复升级前的完整备份和对应路径，最后启动旧程序。回退后不会包含升级以来的新卡片和执行记录。

## 扩展

在「代理中心」分别打开「MCP 服务」和「Skills」。可直接新建、编辑、搜索和移除，也可用「导入扩展」扫描目录、上传文件或粘贴配置。导入前按名称和来源勾选，已有条目需明确选择覆盖。重新导入会保留已启用的客户端。

- 在列表点击客户端名称切换默认启用状态。筛选后可全选当前结果，点击「批量设置」为指定客户端启用或停用。Codex 不支持旧版 SSE。批量选择包含不兼容项时整批不变。
- 代理配置默认把客户端启用的条目与手动勾选项合并去重。勾选「仅使用下方勾选的」可独立忽略该类默认扩展。调用节点显式给出列表时优先，以空数组清空本次附加项。这些设置仅管理看板启动时附加的内容，客户端仍可能加载自己的全局或项目配置。
- MCP 的启动参数每行一个，环境变量和请求头每行填写 `名称=值`。编辑时保留 `••••••` 会沿用原值，输入新值即可更换。可以直接测试连接并查看工具列表。
- 技能编辑器分别填写名称、说明和正文。预览时可下载包含文件头和正文的 `SKILL.md`，不打包脚本等资源。看板中的编辑不会写回原始目录。

本机扫描以「系统设置」中的扩展导入目录为根。容器不会自动读取宿主机的家目录。可以只将需要的配置和技能复制到 `./imports`，保留以下相对位置。

| 来源 | 常见位置 |
| --- | --- |
| Codex | `.codex/config.toml`、`config.toml`、`.codex/skills/` |
| Claude Code / Desktop | `.claude.json` 中的全局配置和 `projects` 内的项目配置、`.mcp.json`、`.claude/skills/`、`claude_desktop_config.json` 和各平台常见的 Claude Desktop 配置目录 |
| Gemini CLI | `.gemini/settings.json`、`.gemini/skills/` |
| OpenCode | `.config/opencode/opencode.json`、`.config/opencode/opencode.jsonc`、`opencode.json`、`opencode.jsonc`、`.config/opencode/skills/`、`.opencode/skills/` |
| Cursor、VS Code 与通用目录 | `.cursor/mcp.json`、`.cursor/skills/`、`.vscode/mcp.json`、`mcp.json`、`.agents/skills/`、`skills/` |

技能目录结构为 `skills/<技能名>/SKILL.md`。选中后会把技能正文交给选用该技能的代理。扫描导入时会同时提供原资源目录的路径，引用的脚本和文档需要继续保留在该路径。更改正文或 MCP 配置后可重新扫描并覆盖同名扩展。

MCP 支持本机标准输入输出、Streamable HTTP 和旧版 SSE。导入时读取命令、参数、环境变量、服务地址和请求头。可使用 `${TOKEN}`、`${TOKEN:-默认值}` 或 `{env:TOKEN}` 引用后台密钥或看板进程的环境变量。访问看板的凭据和 `VK_API_KEY` 不用于变量替换。下面是一个可粘贴的配置示例。

```json
{
  "mcpServers": {
    "docs": {
      "type": "http",
      "url": "https://example.com/mcp",
      "headers": { "Authorization": "Bearer ${DOCS_TOKEN}" }
    }
  }
}
```

使用前把地址和令牌变量替换为实际服务的信息。看板会在「测试连接」时启动或连接该服务并列出工具。独立工具节点通过 MCP Go SDK 调用工具，命令行代理使用各自的原生配置方式。可在「调用 MCP 工具」中读取工具参数，为复杂参数或返回值选择匹配的项目类型。未映射的复杂结构沿文本引脚传递 JSON。原客户端的登录会话与 OAuth 授权不会随配置导入。每个客户端自身的全局配置仍可能生效。

导入 [Codex MCP 配置](https://developers.openai.com/codex/mcp) 时，`env_vars` 中的本机变量会保留为变量引用。来自远端执行器的 `source = "remote"` 不会导入。

## 执行权限

新对话和续接都使用客户端的免审批模式。项目目录是命令执行的起点，代理也能读写运行账户有权限访问的其他文件。容器中还应留意挂载的宿主机目录。客户端自身和管理员设置的限制仍然生效。

| 代理 | 执行方式与注意事项 |
| --- | --- |
| [Codex](https://developers.openai.com/codex/cli/reference/#codex-exec) | `codex exec --dangerously-bypass-approvals-and-sandbox`，关闭命令审批和客户端沙箱 |
| [Claude Code](https://code.claude.com/docs/en/permission-modes) | `claude -p --dangerously-skip-permissions`。在 Linux 和 macOS 上以 root 或 sudo 身份运行会被客户端拒绝 |
| [Gemini CLI](https://github.com/google-gemini/gemini-cli/blob/v0.74.1/packages/cli/src/config/config.ts#L740-L795) | `--approval-mode yolo` 自动批准工具调用。若管理员禁用此模式，启动会失败 |
| OpenCode | 1.x 为本次调用设置 `permission: "allow"`，2.x 以 `--standalone --auto` 启动独立进程并允许全部操作 |

Gemini CLI 指定供应商或附加 MCP 时，在 `VK_DATA_DIR/sessions/<会话引用>` 内合并所选方案的设置和本次服务。调用结束删除临时设置，保留客户端会话文件。不会复制原目录的登录文件，使用客户端原生认证时请提供 `GEMINI_API_KEY`。

**请只让可信用户访问看板，使用可信的项目、技能和 MCP 配置。** 命令行代理和本机 MCP 服务可以在运行看板的机器上执行程序，并可能把任务内容传给配置的模型服务。启动方案、扩展配置和任务日志保存在数据目录，客户端登录信息由各程序管理。手动输入或导入的 MCP 明文密钥也会保存在数据库中，建议使用环境变量引用，不要把数据目录、导入目录或 `.env` 提交到仓库。
