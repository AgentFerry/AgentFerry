# AgentFerry · 智能体会话摆渡

**把电脑上所有 coding agent 的历史对话收进一个本地书架，并且能带着上下文“摆渡”到另一个 agent —— 原对话保持不动。**

AgentFerry 读取 Claude Code、Codex、Cursor、Gemini CLI、OpenCode、Kimi、Grok 等众多 agent 已经写在磁盘上的会话存储，提供统一索引、搜索和书架；迁移时先生成一份**连续性报告**，告诉你哪些会保留、哪些会变形、哪些会丢失，再决定是否写入目标端。

它不只搬运 transcript，也搬运**项目记忆**；同时（因为它建立在下面的引擎之上）管理你的 agent 使用的模型、供应商、预算与账号。

![AgentFerry](docs/screenshot.png)

## 一个程序，一个二进制

AgentFerry 是一个 Go 程序，窗口由 Wails 驱动 —— 与 [Magpie](https://github.com/yetone/magpie) 同一套客户端技术栈、同一个上游引擎。没有 Electron，没有内置浏览器内核，也没有独立的后台服务：

- **窗口** — `agentferry`，桌面应用
- **托盘** — `agentferry tray`，常驻菜单栏 / 通知区域
- **终端** — `agentferry tui`，在终端里使用整个应用
- **浏览器** — `agentferry web`，同一套页面，走本机回环；放在 NAS 上可加 TLS
- **命令行** — 页面上的每个动作都能脚本化

它们共用一个程序、一份设置和一个网关。

## 下载与运行

每个 `v*` 标签、以及每次推送到 `main`，都会自动构建并发布到
[Releases](https://github.com/agentferry/agentferry/releases)：

- Windows：`agentferry-windows-amd64.exe` / `agentferry-windows-arm64.exe`
- macOS：`agentferry-macos-arm64.zip` / `agentferry-macos-amd64.zip`（`.app` 应用包）
- Linux：`agentferry-linux-amd64.tar.gz`（需要 GTK 3 与 WebKitGTK 4.1）
- Docker：`ghcr.io/agentferry/agentferry:latest`，支持 `linux/amd64` 与 `linux/arm64`
- 服务端 Docker：`ghcr.io/agentferry/agentferry-server:latest`，支持 `linux/amd64` 与 `linux/arm64`（[`server/`](server/) 里的共享服务端）

`main-latest` 是从最新提交滚动重建的预发布版，版本标签是稳定版。每个 release 附带
`SHA256SUMS.txt`。发布包未签名，Windows SmartScreen 或 macOS Gatekeeper
可能要求你确认；也可以直接从源码构建。

### macOS 提示「AgentFerry 已损坏，无法打开」

macOS 版本没有使用 Apple Developer ID 签名，也没有经过公证（notarization），
所以 Gatekeeper 会给下载的文件加上隔离标记，并可能提示应用「已损坏」。
这表示 macOS 拒绝运行未签名的应用，而不是 zip 包真的损坏了。

解压并把 **AgentFerry.app** 移到「应用程序」后，执行一次下面的命令去掉隔离标记：

```sh
xattr -dr com.apple.quarantine /Applications/AgentFerry.app
```

然后正常打开应用即可。右键 →「打开」可以处理「无法验证开发者」的提示，
但对「已损坏」无效。要排除下载损坏，可以先执行
`shasum -a 256 agentferry-macos-arm64.zip`（Intel 版用 `agentferry-macos-amd64.zip`），
与同一个 release 附带的 `SHA256SUMS.txt` 对比。签名并公证后就不再需要这一步，
见 [docs/RELEASING.md](docs/RELEASING.md#code-signing)。

### Docker / NAS —— 桌面应用

```sh
mkdir -p data/config data/home data/cache data/xdg-data data/state
sudo chown -R 65532:65532 data     # 仅 Linux 需要
cp .env.example .env                # 设置 TZ（可选再设 Web 密钥）
docker compose up -d
```

浏览器打开 `http://<服务器>:17630/` 使用 Web UI，把 `http://<服务器>:17625/` 当作模型网关。
应用写入的所有内容都在 `docker-compose.yml` 旁边的 `data/` 下，按用途分目录，备份时复制这个目录即可。
桌面端用 `agentferry archive push` 把本机会话推到服务端的对话归档，用 `agentferry archive list|pull` 读回其他电脑推送的会话；服务端的 Library（skill、prompt、MCP server）通过 Remote agentferry provider 共享回各台电脑。
同一个文件里还提供 PostgreSQL/pgvector（`--profile knowledge`）和 Qdrant（`--profile qdrant`），供后续的知识库使用。完整说明见 [docs/DOCKER.md](docs/DOCKER.md)。端口为什么是 `17625`/`17630`、如何修改，见 [docs/PORTS.md](docs/PORTS.md)。

### 部署共享服务端（NAS 或 VPS）

多台电脑共用一个账户（电脑列表、收件箱、把项目或对话交给指定电脑）时使用。服务就是 [`server/`](server/README.md)：两个容器（服务端 + 带 pgvector 的 PostgreSQL），只发布一个端口（`17640`），全部状态放在 compose 文件旁边的 `data/` 下。

要求：任意 64 位 Linux 主机，装有 Docker Compose v2 —— 群晖 / 威联通 NAS 的 Container Manager、Unraid，或者一台小 VPS 都可以；大约 1 GB 内存足够。

1. **取得部署文件。** [Release 页面](https://github.com/agentferry/agentferry/releases)的源码包里有，或者直接克隆标签：

   ```sh
   git clone --depth 1 --branch v0.1.3 https://github.com/AgentFerry/AgentFerry.git
   cd AgentFerry/server
   ```

2. **配置。** 复制 `.env.example`，至少改掉数据库密码和第一个管理员：

   ```sh
   cp .env.example .env
   mkdir -p data/postgres data/files
   sudo chown -R 10001:10001 data/files   # 服务端容器以 uid 10001 运行
   ```

   `.env` 里把 `POSTGRES_PASSWORD` 改成长随机密码，`AGENTFERRY_ADMIN_USER` / `AGENTFERRY_ADMIN_PASSWORD` 设为第一个管理员账号，`AGENTFERRY_VERSION` 设为你部署的版本（`0.1.3`）。`.env` 只留在主机上，已被 git 忽略。

3. **启动。** 会拉取 `ghcr.io/agentferry/agentferry-server:v0.1.3`（linux/amd64 与 linux/arm64）和 `pgvector/pgvector`，自动建表并创建第一个管理员：

   ```sh
   docker compose pull
   docker compose up -d
   docker compose ps        # postgres 与 server 应为 healthy / running
   ```

4. **从客户端登录。** 打开 AgentFerry 的**服务器**页面，填入 `http://<NAS 地址>:17640`、管理员账号和密码。注册默认关闭，其他账户由管理员在该页面创建。NAS 防火墙只需在内网放行 `17640`。

5. **可选：暴露到公网。** 把域名解析到主机，使用 `full` profile：Caddy 自动申请并续期 Let's Encrypt 证书，明文端口只留在回环地址。`.env` 中：

   ```sh
   AGENTFERRY_DOMAIN=ferry.example.com
   AGENTFERRY_SERVER_BIND=127.0.0.1
   ```

   ```sh
   docker compose --profile full up -d
   ```

   客户端地址就是 `https://ferry.example.com`（不带端口）；申请证书需要 80 和 443 端口可达。

6. **备份与升级。** `docker compose --profile standard up -d` 会额外启动备份容器，每天把数据库导出和文件归档写到 `./backups`。升级：

   ```sh
   docker compose pull
   docker compose run --rm migrate
   docker compose up -d
   ```

服务端没有遥测，也不依赖任何托管服务。除了登录用户主动发往自己配置的 embedding / 模型端点的文本，没有任何内容离开主机。备份与恢复、API 与 profile 的完整说明见 [`server/README.md`](server/README.md)。

## 能做什么

**项目优先.** 打开窗口先看到这台电脑上各个 agent 工作过的文件夹——所有 agent 放在一起——以及每个文件夹里跑过哪些 agent、最新的对话。展开项目可看到最近的会话，也可以把最新的对话直接摆渡到另一个 agent。

**会话书架.** 把机器上每个 agent 的会话收进一个库：标题、项目、工具、token、成本，以及全文搜索。源存储只读打开；每个 agent 的存储位置按「用户指定 → 它自己的配置 → 平台默认」逐级确认，会话页的「存储位置」对话框显示当前用的是哪个及原因，存储被搬走时可以手动指定。从 claude-mem 借鉴了什么、放弃了什么，见 [docs/RESEARCH-CLAUDE-MEM.md](docs/RESEARCH-CLAUDE-MEM.md)。

**摆渡一次对话.** 选中会话、选择目标 agent、先看连续性报告，再写入。原生写入器会创建带新 ID 和父链接的新会话，绝不修改或删除原始会话；无法原生写入时，退回到显式的交接包（handoff packet）。

![继续到另一个 agent](docs/screenshot-ferry.png)

**记忆.** 项目事实、决策和约定与 transcript 分开保存，并以受管区块写入目标 agent 自己的记忆文件。见 [engine/docs/subsystems/memory.md](engine/docs/subsystems/memory.md)。

**Library.** 从一处把 instructions、MCP server 和 skill 写进所有 agent，前面再放一个统一的 MCP router 端点。

**归档.** 自己部署的服务端长期保存每台电脑推送的对话（每个用户一个目录、每个 agent 一个子目录），并通过 `agentferry archive push|list|pull` 交还给该用户的其它电脑。私有、按网关密钥隔离，永不发布到公网。

**服务器.** 多台电脑时，[`server/`](server/README.md) 是独立部署的服务（独立 Go 模块，Postgres + pgvector）。每台电脑登录同一个**服务器账户**（不是任何 agent 的账号），把本机的项目和对话推送上去；客户端的**服务器**页面列出该账户的电脑和它们推送的全部内容，可完整阅读一段对话、保存，并把选中的项目或对话交给指定电脑，对方在**收件箱**里收到。服务器的资源库存放供所有电脑使用的 skill、MCP server、prompt 和知识文档。它的 `docker compose up -d` 把全部状态放在 `server/data/` 下，只发布 API 的一个端口（17640）。

**网关.** 所有 agent 的模型只在一个地方选：供应商与密钥、路由组、订阅账号与额度、预算与用量历史。见 [engine/docs/subsystems/gateway-routing.md](engine/docs/subsystems/gateway-routing.md)。

**Artifacts.** agent 发布的页面，保存在本地，由 AgentFerry 提供服务。

## 从源码构建

需要 Go 1.26.8 或更新版本，以及 Node 22（只用于几个构建脚本）。

```sh
npm run build          # engine/bin/agentferry —— 本机的桌面应用
npm start              # 打开它
npm run build:headless # 不带窗口、不需要 cgo：服务器、Docker、CI
```

Windows 与 macOS 上的桌面构建是纯 Go。Linux 会链接 GTK 3 与 WebKitGTK 4.1，请先安装 `libgtk-3-dev` 和 `libwebkit2gtk-4.1-dev`。开发时 `cd engine && make dev` 会直接从磁盘加载 UI 并热重载。

打包发布：`node scripts/release.mjs --windows|--macos|--linux`。

## 数据与隐私

AgentFerry 把自己的文件放在 `~/.config/agentferry`（Windows 的缓存目录在 `%LOCALAPPDATA%\agentferry`；在二进制旁边放一个 `.portable` 文件即为便携模式）。供应商密钥、会话和记忆不会离开本机 —— 除非你自己把同步指向自己的 WebDAV、S3、Azure Blob 或私有 GitHub 仓库。

Web UI 默认只监听回环并需要密钥；`--lan` 与 TLS 都是显式选择。没有遥测，也没有任何托管服务。详见 [docs/PRIVACY.md](docs/PRIVACY.md) 与 [engine/docs/reference.md](engine/docs/reference.md)。

## 致谢与许可

AgentFerry 的引擎是 **[Magpie](https://github.com/yetone/magpie) 的 vendored 分叉**（MIT），固定版本见 [engine/README.md](engine/README.md)。Magpie 的版权声明以及它携带的全部第三方声明都保留在 [engine/THIRD_PARTY_NOTICES](engine/THIRD_PARTY_NOTICES)。AgentFerry 与上游项目无从属关系。

AgentFerry 自身以 MIT 许可发布，见 [LICENSE](LICENSE)。欢迎贡献，请先读 [CONTRIBUTING.md](CONTRIBUTING.md)。
