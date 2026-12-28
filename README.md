# VibeKanban

在 Web 看板上添加需求，默认开发蓝图会调用项目代理并按结果移动卡片。你也可以自己连线，安排多个代理并行审查，等待用户确认，或者从需求文档盘点项目。停用所有蓝图后，仍能手动管理任务。

![三列任务看板，订单导出正在等待用户确认](docs/board.png)

VibeKanban 负责项目管理和外部代理编排，支持 Codex、Claude Code、Gemini CLI 和 OpenCode。模型调用、工具执行过程、上下文管理与压缩由各客户端负责。Go 可执行文件内嵌 Web 界面、蓝图引擎和 SQLite，无需单独部署前端、数据库或消息队列。

[配置说明](docs/configuration.md) · [产品需求](docs/prd.md) · [实施设计](docs/design.md) · [接口契约](docs/design/openapi.yaml)

**外部代理以免审批模式运行。** 代理可以直接执行命令，也可能修改项目工作目录以外、运行账户有权写入的文件。请只向可信用户开放看板，并在可信环境中运行任务。Claude Code 在 Linux 和 macOS 上要求以非 root 用户运行看板。详见[执行权限](docs/configuration.md#执行权限)。

**从旧版升级前请停机备份数据目录和关联项目。** 首次启动会迁移数据库。旧版排队和执行中的任务不会自行启动，原有文件和补丁从卡片的「旧版记录」查看。详见[升级和回退](docs/configuration.md#升级和回退)。

## 直接运行

下载 [Releases](https://github.com/kkqy/vibekanban/releases) 中对应系统和架构的文件。下面以 Linux x86-64 为例，在想保存数据的目录中运行。

```sh
chmod +x vibekanban-linux-amd64
./vibekanban-linux-amd64
```

也可在源码目录使用 Go 1.27.5 或更高版本编译。界面无需单独构建。

```sh
go build -o vibekanban .
./vibekanban
```

打开 [本机看板](http://127.0.0.1:8080)，本机直连免登录。未配置代理时，可以先停用「默认开发」，或试用下方无需代理的交互示例。

打开右上角「系统设置」可调整并发上限、调用时限、新项目默认客户端、项目及扩展目录，并管理密钥。未创建项目也能使用。详见[运行与配置](docs/configuration.md)。

在顶部的「供应商」统一管理接入，在「代理中心」选择使用这些接入的客户端和代理配置。

1. **供应商**　使用客户端已有登录时可跳过。添加供应商，填写接口地址、协议和密钥，保存后自动获取模型，并补全已知模型的上下文窗口、最大输出和推理参数。点击「应用到代理」可一次设为多个客户端的默认供应商，或指定给多份代理配置。
2. **客户端**　缺少程序时点击「安装最新版」或「指定版本」。看板会在后台完成安装，缺少 Node.js 和 npm 时会下载独立运行环境。已安装的系统程序也可以直接使用。点击「登录与密钥」完成接入。可指定默认供应商，保存和切换包含程序路径、原生配置及默认模型的启动方案。
3. **代理配置**　选择客户端、模型、常用指令、MCP 服务和技能。供应商和启动方案可以跟随客户端，也能分别固定。将常用配置设为当前项目默认，其他项目仍可选用不同配置。

每个客户端都有自己的[模型选项](docs/configuration.md#启动方案与模型优先级)。例如，可以在供应商中指定 Claude Code 的 Haiku 模型，在代理配置中单独指定备用模型。留空的选项依次沿用启动方案和供应商的设置。继续已有对话时保留首轮的选择。

下图使用演示数据。「功能开发」跟随 Codex 的默认供应商，「代码审查」固定到另一家网关。两者可以并行执行。切换默认供应商只影响后续跟随它的调用，客户端全局文件保持原样。

![代理中心中两份 Codex 配置各自使用研发网关和审查专线，Claude Code 也复用研发网关](docs/agent-center.png)

添加供应商时只勾选它实际支持的协议。看板优先让客户端原生直连。协议不匹配时，看板会为本次调用在本机临时转接。例如，只有 OpenAI Chat Completions 接口的服务也可供 Codex 使用。外部客户端仍负责发起推理请求并管理对话历史。如何选择模型、调整参数和使用旧配置，见[配置说明](docs/configuration.md#选择代理和模型)。

## Linux AppImage

在 [Actions](https://github.com/kkqy/vibekanban/actions/workflows/build.yml) 的成功构建中下载 `vibekanban-appimage-x86_64` 或 `vibekanban-appimage-aarch64` 并解压。发布版本也可从 [Releases](https://github.com/kkqy/vibekanban/releases) 直接下载 `.AppImage` 文件。

在希望保存数据的目录运行下列命令。ARM64 设备将文件名中的 `x86_64` 换成 `aarch64`。

```sh
chmod +x vibekanban-x86_64.AppImage
./vibekanban-x86_64.AppImage
```

打开 [本机看板](http://127.0.0.1:8080)，在终端按 `Ctrl+C` 停止。AppImage 使用与普通可执行文件相同的环境变量和数据目录。若系统没有 FUSE，可使用 [AppImage 自带的解压运行模式](https://docs.appimage.org/user-guide/troubleshooting/fuse.html)。

```sh
./vibekanban-x86_64.AppImage --appimage-extract-and-run
```

## Docker Compose

[compose.yaml](compose.yaml) 直接拉取 `ghcr.io/kkqy/vibekanban:latest`。首次部署需要仓库的默认分支已通过 Actions 发布镜像。包可见性为私有时，请先[登录 GHCR](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)。

1. 将模板放到部署目录，执行 `mkdir -p data projects` 创建两个挂载目录。容器沿用基础镜像的默认用户。
2. 本机运行无需额外参数。需要远程访问时，启用模板中的账号和密码选项，再通过环境变量或同目录 `.env` 提供值。模板只用相对路径映射，看板数据放在 `./data`，新项目默认放在 `./projects`。
3. 运行 `docker compose up -d`，访问 [本机看板](http://127.0.0.1:8080)。查看启动日志可用 `docker compose logs -f vibekanban`。

例如，在「代理中心 → 客户端」安装 Codex，在「系统设置」配置 `CODEX_API_KEY` 或使用客户端登录。重建容器会复用 `./data/cli`。启动方案填写容器内路径。更多例子见[容器与远程访问](docs/configuration.md#容器与远程访问)。

模板采用[宿主机网络](https://docs.docker.com/engine/network/drivers/host/)，便于识别本机连接。适用于 Linux，Docker Desktop 4.34 及以上需在设置中启用 Host networking。远程访问须同时设置 `VK_USERNAME` 和 `VK_PASSWORD`，并通过 HTTPS 反向代理或调整 `VK_ADDR` 开放服务。

本机直连免登录。远程访问时，在看板登录页输入上述账号和密码。右上角可退出登录，服务重启后需要重新登录。使用脚本或反向代理时，请按[访问规则](docs/configuration.md#访问规则)配置会话 Cookie。

## 新建项目

点击「新建项目」，选择创建方式。目录浏览器显示看板后端所在机器或容器中的文件夹。项目说明、默认代理和项目命令都可稍后在项目设置中填写。

| 方式 | 操作 |
| --- | --- |
| 新建空白项目（默认） | 填写名称，自动生成 `./projects/<项目名>`。可修改目标目录、浏览上级目录或勾选「初始化 Git 仓库」 |
| 打开已有项目 | 浏览或填写已有目录。普通文件夹和 Git 仓库都可以，文件留在原处。已关联看板的目录可直接切换到该项目 |
| 克隆 Git 仓库 | 填写仓库地址，分支留空使用默认分支。系统从地址提取项目名并预填目标目录，两项都能改 |

例如两个团队都有 `orders.git`。第一次使用 `orders`，第二次预填 `orders-2`，若该目录或名称也被占用则继续编号。手填的名称或目录发生冲突时，点击「使用建议」或自行修改。新建或克隆不会复用已有目录，即使该目录为空。

初始化和克隆需要后端安装 Git。私有仓库使用后端的 Git 凭据，详见[项目目录与 Git](docs/configuration.md#项目目录与-git)。

## 从需求到交付

1. **选择项目。** 按上方步骤创建项目，或从看板顶部切换到已有项目。
2. **添加需求。** 按 `C` 新建未完成任务，写下标题、限制和验收要求。默认开发图会先将它移到「进行中」，再把标题和内容发给项目代理。代理报告完成时进入「已完成」，明确未完成或调用失败时回到「未完成」。
3. **跟踪执行。** 在卡片上查看进度、待回答请求、历次执行和成果。可随时编辑、拖动、归档或恢复卡片。任务状态与执行状态分开，停止某次执行只结束该次的分支和请求，已完成的操作和文件改动会保留。
4. **盘点已有项目。** 在「项目操作」中选「项目盘点」，指定需求文档和代理。配套蓝图读取文档和已有卡片，按代理返回的已实现、未实现列表分别创建已完成和未完成任务。每张新卡都触发添加事件，默认开发图只处理手工添加的未完成卡。

**代理默认无人值守。** 遇到多种可行方案，代理会按项目约定自行选择。缺少必要条件时，节点显示「受阻」，从失败出口返回原因。若代理只回复了一句提问，或返回的字段不合要求，看板会在原会话内[自动修正](docs/configuration.md#无人值守与自动修正)最多两次。只有蓝图中明确添加的交互节点或断点会等待用户操作。

项目代理直接在项目目录工作，同一项目的并行调用共用文件。需要隔离改动时，可将不同工作目录分别登记为项目。看板不会自动提交、合并或推送 Git 变更。

### 试做一个可以回答的操作

无需模型就能试用事件、输入和展示。

1. 打开「蓝图 → 操作 → 新建操作」，取名「确认交付范围」，选择「项目操作」，勾选固定按钮，保留空参数列表。创建操作后，节点库中就有同名入口。
2. 新建蓝图，从「节点库」添加「确认交付范围」「请求输入」「展示信息」三个节点。从「确认交付范围」右侧的白色箭头拖到「请求输入」左侧的箭头，再从「请求输入」的「成功」出口连到「展示信息」。
3. 把「请求输入」的圆形「回答」输出连到「展示信息」的「内容」输入。保存并启用，回到看板点击「确认交付范围」。
4. 在「待处理」或执行画布中提交文字，打开最后一步查看展示内容。关闭表单可以稍后再答，明确取消才会走取消出口。

![在执行画布中查看等待用户选择的任务操作](docs/run.png)

### 编排更多工作

[蓝图节点使用指南](docs/design/nodes.md)列出了可用节点和连线示例。在「任务状态变化」节点展开变更后的标题，接入「格式化文本」，就能为[交付验收](docs/design/examples/delivery.json)生成带任务标题的提示语。也可以在「项目设置」添加测试命令，使用「执行项目命令」按通过、未通过和执行失败分流。

文件和命令操作作用于后端的项目目录。Docker 部署时，应确保镜像里有需要调用的工具，项目目录可从容器内访问。命令使用逐行参数，写入结果会保留在对应目录中。

![在蓝图中连接项目操作、分析代理、用户确认和任务创建](docs/blueprint.png)

- **画布。** 点击「网页全屏」收起主导航。拖动面板标题可以移动面板，点击停靠按钮可把面板固定在画布旁。白色执行箭头集中在节点头部。有多个分支时，每个出口都标明去向，如「成功」「取消」「失败」。下方的彩线传递数据，方形引脚表示数组。未连线时，点击可选输入旁虚线框内的加号可设置默认值，点击已有值可修改。连线后，悬停在输入引脚名称上可查看来源，点击名称可定位上游节点。
- **代理和并发。** 在「代理中心」保存常用配置。使用「调用 Agent」节点的代理引脚连接常量、变量或表单选择的代理。把主代理的输出交给多个分支，用「WaitGroup 汇合」收齐信号，再让主代理整合。所有项目共用「系统设置」中的并发上限，等待用户或等待汇合不占调用名额。可参考[并行审查](docs/design/examples/parallel-review.json)。
- **会话复用。** 「调用 Agent」每次都开启新对话。把它的橙色「会话」输出连到「继续会话」，即可沿用先前的上下文。同一会话的调用依次执行，不同会话可以并行。要在下一次操作时接着聊，可用「设置任务会话」按名称保存，再用「获取任务会话」读取。参见[讨论任务示例](docs/design/examples/task-session.json)和[连线步骤](docs/design/nodes.md#在同一张任务上继续讨论)。
- **变量。** 在「变量」面板定义变量，选择蓝图共享、本次执行或当前分支。拖出后选择读取、整体赋值或指定属性。例如只修改审查代理的模型，保留指令、MCP 和技能。编辑共享变量的当前值立即影响后续读取，改常量或图结构需要保存。参见[切换审查模型](docs/design/examples/review-agent.json)。
- **版本。** 只要同一蓝图仍有排队、工作、延时、等待条件、断点、等待回答或等待汇合的节点，新触发就继续用运行版。界面持续标明运行版和已保存版。全部执行结束后，直接切到最新保存版。历史画布始终展示当时的版本。
- **失败恢复。** 重启后继续排队和等待。中断的外部调用保留记录，由用户决定是否重试。「从失败处继续」复用已经完成的步骤结果，「从头执行」会再次产生写文件、建卡等效果。原图已切版时，重试使用不监听事件的历史副本。

### 管理 MCP 和 Skills

打开「代理中心」的「MCP 服务」或「Skills」，直接新建并编辑，或点击「导入扩展」扫描后端机器、上传文件或粘贴配置。支持 JSON、JSONC、TOML 和带 YAML 文件头的 `SKILL.md`。预览后按名称和来源勾选。扫描技能可以保留资源目录，单独上传技能文件只导入正文。

点击客户端名称可切换默认启用范围，也可以搜索后批量操作。代理配置可以叠加或单独指定服务与技能。调用时明确给出的列表优先，包括空列表。「调用 MCP 工具」可以直接选服务和工具，使用自动生成的参数引脚，无需调用模型。详见[扩展配置与权限](docs/configuration.md#扩展)。

## 开发与发布

```sh
go vet ./...
go test -race ./...
node --test tools/web/*.test.mjs
docker compose config --quiet
```

预构建的 X6、Markdown 渲染器和许可证位于 [web/vendor](web/vendor)。仅更新前端依赖时执行 `npm ci --prefix tools/web` 和 `npm run --prefix tools/web build`。

测试使用临时 Git 仓库、本机模拟客户端和 MCP 服务，无需真实模型账号。[构建工作流](.github/workflows/build.yml) 在拉取请求和主分支提交时验证代码、构建六种可执行文件并启动容器检查访问控制。Linux 程序会通过 [appimagetool](https://github.com/AppImage/appimagetool) 打包为两种架构的 AppImage，并在对应架构的运行器上启动，检查版本号。AppImage 与镜像还会运行[发行检查](tools/smoke.mjs)，实际创建临时项目、读取模板并执行蓝图。

默认分支发布 Linux amd64、arm64 镜像及 `latest`。推送 `v*` 标签后发布同名 GHCR 镜像和 GitHub Release，附带六个可执行文件、两个 AppImage 及覆盖全部八个文件的 `SHA256SUMS`。

## 设计参考

- [Vibe Kanban](https://github.com/BloopAI/vibe-kanban) 的任务工作区与改动审阅流程。
- [OpenAI Symphony 规范](https://github.com/openai/symphony/blob/main/SPEC.md) 的任务调度、并发限制与工作区生命周期。
- [CC Switch](https://github.com/farion1231/cc-switch/blob/main/README_ZH.md) 的统一供应商管理、客户端切换和 MCP、Skills 按客户端启停。
- [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 的 SDK 用于转换模型协议，见[许可](web/vendor/CLIProxyAPI.LICENSE.txt)。
- [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) 用于工具发现、连接测试和独立 MCP 调用，[Agent Skills 规范](https://agentskills.io/specification) 定义技能文件结构。
