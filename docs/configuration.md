# 运行与配置

[返回快速入门](../README.md)

## 环境变量

可执行文件从启动进程读取环境变量，相对路径以启动时所在目录为准。使用 [Compose 模板](../compose.yaml) 时，先取消要使用的参数行的注释，再通过同目录的 `.env` 文件或终端环境设置它们，执行 `docker compose up -d` 使修改生效。

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `VK_ADDR` | `127.0.0.1:8080` | HTTP 监听地址和端口 |
| `VK_USERNAME` | 空 | 远程访问用户名 |
| `VK_PASSWORD` | 空 | 远程访问密码，任一凭据为空时远程访问返回 403 |
| `VK_DATA_DIR` | `./data` | SQLite 数据库、独立任务目录、Git 工作树和执行时临时文件 |
| `VK_PROJECTS_DIR` | `./projects` | 一个已有提交的 Git 仓库，或直接包含多个仓库的目录 |
| `VK_IMPORT_DIR` | 当前用户的主目录 | 点击「扫描本机」时查找已有代理配置与技能的根目录 |
| `VK_CONCURRENCY` | `3` | 同时运行的卡片数上限，也是跨卡片的代理调用总上限。设为 1 时按顺序执行 |
| `VK_TIMEOUT` | `30m` | 单次任务总时限，从出队开始，包含工作区准备、分工、子任务和整合，支持 `90m`、`2h` 等 |
| `VK_DEFAULT_AGENT` | 首个可用代理 | 按 `codex`、`claude`、`gemini`、`opencode`、`api` 的顺序检测。可在浏览器内单独设置偏好 |
| `VK_API_BASE` | 有密钥时默认 `https://api.openai.com/v1` | 内置代理的接口根地址，程序自动追加 `/chat/completions` |
| `VK_API_KEY` | 空 | 内置代理的接口密钥，本地免密服务可省略 |
| `VK_MODEL` | 空 | 内置代理使用的模型名称，同时提供接口地址或密钥后启用 |

## 容器与远程访问

镜像带有 Git、Node.js、npm 和 CA 证书。Web 资源和数据库驱动已编入 Go 程序。只启用内置代理时无需安装额外的 CLI。Compose 中所有持久化均使用相对路径的绑定挂载。

| 变量 | 用途 |
| --- | --- |
| `VK_IMAGE_TAG` | 模板使用的镜像标签，默认 `latest`。也可填已发布的版本标签，如 `v1.0.0` |
| `VK_UID`、`VK_GID` | 启用 `user` 后指定宿主机用户和组。Linux 下可以用 `id -u`、`id -g` 查询 |
| `VK_CLI` | 容器启动时按需安装的客户端，默认不安装。可用 `codex,claude,gemini,opencode` 中的一项或多项 |
| `CODEX_API_KEY` | Codex 非交互执行密钥 |
| `ANTHROPIC_API_KEY` | Claude Code 密钥 |
| `GEMINI_API_KEY` | Gemini CLI 密钥，使用看板导入的 MCP 时请设置此项 |
| `OPENAI_API_KEY` | OpenCode 等命令行客户端使用的 OpenAI 密钥 |

例如，同时使用 Codex 和 Claude Code 时，取消下列四个变量在模板中的注释，在 `.env` 中填入实际密钥。

```dotenv
VK_CLI=codex,claude
VK_DEFAULT_AGENT=codex
CODEX_API_KEY=替换为你的密钥
ANTHROPIC_API_KEY=替换为你的密钥
```

首次安装需要访问 npm。容器的主目录为 `/app/data/home`，已安装的 CLI 位于 `/app/data/cli`，与任务数据一同保存在 `./data`。容器只会使用其中配置的账号和传入的密钥。挂载项目时启用 `./projects:/app/projects`，配置导入时启用 `./imports:/app/imports:ro` 和 `VK_IMPORT_DIR`。修改容器内数据路径时还要同步修改对应的挂载路径。

### 访问规则

- 只有客户端连接来自回环地址，且浏览器地址使用 `localhost` 或回环 IP，且请求没有代理转发标记，才免登录。通过局域网 IP、域名或反向代理访问均要求 HTTP Basic 登录。页面、接口、进度流和文件下载共用同一鉴权规则。
- 远程登录共用一组账号。两项凭据都已设置时，未提供凭据或凭据错误会返回 401，浏览器将弹出登录框。使用 [HTTP Basic](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Authentication) 时请通过 HTTPS 传输。
- 推荐由同机 HTTPS 反向代理转发到 `127.0.0.1:8080`。保留原始 `Host`（包括非默认端口），设置 `Forwarded` 或 `X-Forwarded-For`，向上游传递 `Authorization`，关闭 `/api/stream` 的响应缓冲。如果代理把远程请求改写为本机直连且移除所有转发信息，服务将无法识别真实来源。
- 需要从其他机器直接连接时，设置 `VK_ADDR=0.0.0.0:8080` 以及 `VK_USERNAME`、`VK_PASSWORD`。程序本身提供 HTTP，直接暴露 HTTP 不能保护密码。
- 使用 [Go 标准库的跨来源保护](https://pkg.go.dev/net/http#CrossOriginProtection)。浏览器跨站提交、从同一机器其他端口发起的跨来源写操作会被拒绝。通过看板所在地址提交即可。

### 持久化

数据库位于 `data/board.db`，每张卡片的交付物在 `data/workspaces/<编号>`。一个数据目录对应一个运行实例。备份时先停止看板，再一起保存数据目录和关联项目。恢复时沿用原路径，Git 工作树会引用项目的 `.git`。

## 扩展

本机扫描以 `VK_IMPORT_DIR` 为根。容器不会自动读取宿主机的家目录。可以只将需要的配置和技能复制到 `./imports`，保留以下相对位置。

| 来源 | 常见位置 |
| --- | --- |
| Codex | `.codex/config.toml`、`config.toml`、`.codex/skills/` |
| Claude Code / Desktop | `.claude.json` 中的全局配置和 `projects` 内的项目配置、`.mcp.json`、`.claude/skills/`、`claude_desktop_config.json` 和各平台常见的 Claude Desktop 配置目录 |
| Gemini CLI | `.gemini/settings.json`、`.gemini/skills/` |
| OpenCode | `.config/opencode/opencode.json`、`.config/opencode/opencode.jsonc`、`opencode.json`、`opencode.jsonc`、`.config/opencode/skills/`、`.opencode/skills/` |
| Cursor、VS Code 与通用目录 | `.cursor/mcp.json`、`.cursor/skills/`、`.vscode/mcp.json`、`mcp.json`、`.agents/skills/`、`skills/` |

技能目录结构为 `skills/<技能名>/SKILL.md`。选中后会把技能正文交给该任务的执行代理。扫描导入时会同时提供原资源目录的路径，引用的脚本和文档需要继续保留在该路径。更改正文或 MCP 配置后可重新扫描并覆盖同名扩展。

MCP 支持本机标准输入输出、Streamable HTTP 和旧版 SSE。导入时读取命令、参数、环境变量、服务地址和请求头。可使用 `${TOKEN}`、`${TOKEN:-默认值}` 或 `{env:TOKEN}` 引用看板进程的环境变量，容器部署时需要将对应变量传入容器。访问看板的凭据和 `VK_API_KEY` 不用于变量替换。下面是一个可粘贴的配置示例。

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

使用前把地址和令牌变量替换为实际服务的信息。看板会在「测试连接」时启动或连接该服务并列出工具。内置代理通过 MCP Go SDK 调用工具，命令行代理使用各自的原生配置方式。原客户端的登录会话与 OAuth 授权不会随配置导入。每个客户端自身的全局配置仍可能生效。

导入 [Codex MCP 配置](https://developers.openai.com/codex/mcp) 时，`env_vars` 中的本机变量会保留为变量引用。来自远端执行器的 `source = "remote"` 不会导入。

| 代理 | 执行方式与注意事项 |
| --- | --- |
| Codex | 使用 `codex exec` 的 `workspace-write`。导入的远程 MCP 请用 Streamable HTTP，Codex 不支持旧版 SSE |
| Claude Code | 使用 `claude -p` 和 `acceptEdits`，允许调用卡片选中的 MCP 服务。需要额外批准的命令可能无法在非交互模式下完成 |
| Gemini CLI | 以 `auto_edit` 模式运行，仅在该次 CLI 会话中信任任务工作区。选择 MCP 时使用一次性用户配置并信任所选服务，请提供 `GEMINI_API_KEY` |
| OpenCode | 使用 `opencode run`，在 2.x 中使用独立进程读取每张卡片的配置。指定模型时使用相应提供商要求的名称 |
| 内置代理 | 通过 Chat Completions 使用文本文件工具和 MCP 工具。可读取扫描导入的技能资源，内置的写文件工具只在任务目录内工作 |

**请只让可信用户访问看板，使用可信的项目、技能和 MCP 配置。** 命令行代理和本机 MCP 服务可以在运行看板的机器上执行程序，并可能把任务内容传给配置的模型服务。扩展配置、任务日志和 CLI 登录信息会存入数据目录。配置中的明文密钥也会保存在数据库中，建议使用环境变量引用，不要把数据目录、导入目录或 `.env` 提交到仓库。
