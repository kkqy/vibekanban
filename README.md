# VibeKanban

把需求写成卡片，选择代理，点击「创建并执行」。看板会自动排队、分配工作并更新进度。打开卡片就能看执行记录、下载文件、检查 Git 差异，或补充要求让代理继续工作。

![任务看板示例，包含待处理、执行中、待验收和已完成的任务](docs/board.png)

Go 单进程内嵌 Web 界面和 SQLite。支持 Codex、Claude Code、Gemini CLI、OpenCode 和兼容 OpenAI Chat Completions 的模型。可以单独执行，也能让主代理规划、子代理并行处理，最后由主代理整合。

## 直接运行

下载 [Releases](https://github.com/kkqy/vibekanban/releases) 中对应系统和架构的文件。下面以 Linux x86-64 为例，在想保存数据的目录中运行。

```sh
chmod +x vibekanban-linux-amd64
./vibekanban-linux-amd64
```

也可在源码目录使用 Go 1.25 或更高版本编译。界面无需单独构建。

```sh
go build -o vibekanban .
./vibekanban
```

打开 [本机看板](http://127.0.0.1:8080)。本机直连免登录。在「代理管理」检查已安装的命令行代理，未接入代理时也能保存草稿。

- **已有命令行代理**。让运行看板的用户能从 `PATH` 找到已登录的 `codex`、`claude`、`gemini` 或 `opencode`。「已检测到命令」只表示找到了程序。可在浏览器为新任务选择默认代理。
- **只使用可执行文件**。为内置代理提供支持工具调用的模型即可。它能列出、读取、写入任务文件，调用 MCP 工具。需要运行终端命令时请选择命令行代理或接入相应的 MCP 服务。

例如，连接已有的本地模型服务时，将模型名称和地址改为实际值。

```sh
export VK_DEFAULT_AGENT=api
export VK_API_BASE=http://127.0.0.1:11434/v1
export VK_MODEL=你的模型名称
./vibekanban
```

如果接口需要密钥，再设置 `VK_API_KEY`。直接运行时从进程环境读取参数，修改后重启。所有参数见[配置说明](docs/configuration.md)。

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

1. 将模板放到部署目录。先执行 `mkdir -p data`，确保容器用户能写入。默认用户的 UID 和 GID 均为 1000，其他用户可启用模板里的 `user` 行并设置 `VK_UID`、`VK_GID`。
2. 需要自动执行时，**取消对应参数行的注释**，再通过环境变量或同目录 `.env` 提供值。仅启动看板无需额外参数。模板只用相对路径映射，默认持久化到 `./data`。
3. 运行 `docker compose up -d`，访问 [本机看板](http://127.0.0.1:8080)。查看启动日志可用 `docker compose logs -f vibekanban`。

例如，使用内置代理连接本机免密模型时，启用 `VK_API_BASE` 和 `VK_MODEL` 两行，在 `.env` 填写下面的值。

```dotenv
VK_API_BASE=http://127.0.0.1:11434/v1
VK_MODEL=你的模型名称
```

使用 Codex 时可改为启用 `VK_CLI` 和 `CODEX_API_KEY` 两行，设置 `VK_CLI=codex` 和自己的密钥。镜像首次启动按需安装 CLI，后续复用 `./data/cli`。更多例子见[容器与远程访问](docs/configuration.md)。

模板采用[宿主机网络](https://docs.docker.com/engine/network/drivers/host/)，便于识别本机连接。适用于 Linux，Docker Desktop 4.34 及以上需在设置中启用 Host networking。远程访问须同时设置 `VK_USERNAME` 和 `VK_PASSWORD`，并通过 HTTPS 反向代理或调整 `VK_ADDR` 开放服务。

## 从需求到交付

1. **建卡**。按 `C` 新建，填写标题和验收要求。选择独立任务或 Git 项目，可指定优先级、代理、模型和扩展。`Ctrl / ⌘ + Enter` 提交。草稿可稍后拖到「执行中」。
2. **调度**。空出执行位置时优先处理紧急任务，同优先级按入队或最后编辑时间排序。运行中可停止，失败可编辑再重试。重启后继续调度排队任务，被中断的卡片显示「已停止」，由用户决定何时继续。
3. **协作**。勾选「多代理协作」并选出可用的子代理。主代理规划 1 到 6 项分工，可多次使用同一种代理。各卡片的工作目录独立，同一卡片的子代理共享目录，主代理按文件分工。涉及同一个文件的紧密改动适合单代理。所有任务的代理调用共用 `VK_CONCURRENCY` 上限。
4. **验收**。默认执行成功进入「待验收」。可补充要求后再次执行，复用原工作区。确认完成或勾选自动完成只改变卡片状态。看板不会自动提交、合并或推送代码。

### 在已有 Git 项目中工作

将有提交记录的 Git 仓库放在 `./projects/项目名`。也可直接将 `VK_PROJECTS_DIR` 指向单个仓库。点「全部项目 → 关联 Git 项目 → 重新扫描」。使用容器时启用项目目录映射，创建工作树需要写入项目的 `.git`。

每张卡片从创建工作区时已提交的 `HEAD` 建立独立的 [Git worktree](https://git-scm.com/docs/git-worktree)，不带入原目录的未提交修改。打开「文件与改动」查看变化和下载补丁。确认内容后，在目标仓库执行，例如应用任务 12 的补丁。

```sh
git apply --check /path/to/VK-12.patch
git apply /path/to/VK-12.patch
```

独立任务直接在 `data/workspaces/<任务编号>` 生成文件，无需 Git。删除卡片会删除对应记录，工作目录仍保留。请先保存需要的成果，再按需使用 `git worktree remove <工作目录>` 清理 Git 工作树。容器内的工作树记录使用容器路径，建议通过看板下载补丁。

### 导入 MCP 和 Skills

在「扩展库 → 导入扩展」扫描看板所在机器，或从浏览器上传配置文件、粘贴配置。预览后勾选所需项，同名扩展可选择来源。导入不会改写原代理配置。可先用「测试连接」列出 MCP 工具，再在卡片中选择供本次任务使用的扩展。

支持 JSON、JSONC、TOML 和带 YAML 文件头的 `SKILL.md`。扫描本机能保留技能资源目录的路径，单独上传 `SKILL.md` 只导入正文。详见[来源、权限和传输方式](docs/configuration.md#扩展)。

## 开发与发布

```sh
go vet ./...
go test -race ./...
docker compose config --quiet
```

测试使用临时 Git 仓库、本机模拟模型和 MCP 服务，无需真实模型账号。[构建工作流](.github/workflows/build.yml) 在拉取请求和主分支提交时验证代码、构建六种可执行文件并启动容器检查访问控制。Linux 程序会通过 [appimagetool](https://github.com/AppImage/appimagetool) 打包为两种架构的 AppImage，并在对应架构的运行器上启动，检查 Web 界面和版本号。

默认分支发布 Linux amd64、arm64 镜像及 `latest`。推送 `v*` 标签后发布同名 GHCR 镜像和 GitHub Release，附带六个可执行文件、两个 AppImage 及覆盖全部八个文件的 `SHA256SUMS`。

## 设计参考

- [Vibe Kanban](https://github.com/BloopAI/vibe-kanban) 的任务工作区与改动审阅流程。
- [OpenAI Symphony 规范](https://github.com/openai/symphony/blob/main/SPEC.md) 的任务调度、并发限制与工作区生命周期。
- [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) 提供内置代理和连接测试使用的客户端，[Agent Skills 规范](https://agentskills.io/specification) 定义技能文件结构。
