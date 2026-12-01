# AgentFerry · 智能体会话摆渡

**把电脑上所有 coding agent 的历史对话收进一个本地书架，并且能带着上下文“摆渡”到另一个 agent —— 原对话保持不动。**

AgentFerry 读取 Claude Code、Codex、Cursor、CodeBuddy、WorkBuddy、DeepSeek Harness、Pi 等 26 个 agent 已经写在磁盘上的会话存储，提供统一索引、搜索和面板；迁移时先生成一份**连续性报告**，告诉你哪些会保留、哪些会变形、哪些会丢失，再决定是否写入目标端。

![AgentFerry 面板](docs/screenshot.png)

<p align="center">
  <img src="docs/screenshot-modal.png" alt="写入前的连续性报告" width="720" />
</p>

---

## 它解决什么

每个 agent 都有自己的会话格式：Claude Code 是项目级 JSONL，Codex 是按日期分目录的 `rollout-*.jsonl`，Cursor 把 composer 数据塞在 `state.vscdb`，dsh 追加 zstd 帧，Zed 用 SQLite 存 zstd blob，CodeBuddy / WorkBuddy 看起来像 Claude Code 但细节不同。

“所有 agent 任意互转”是 N × M 个转换器，20 个 agent 就是 380 个方向，格式一改就全坏。

AgentFerry 采用可扩展的结构：

> **一个 canonical session model + N 个只读 adapter + 一张能力矩阵 + 两个原生 writer + handoff 兜底。**

它不承诺“无损搬运”。它承诺**把损失说清楚**：thinking block、tool id、审批状态、图片、子 agent、文件 diff，各自会发生什么，在写入前就列出来。

架构参考了 [Magpie](https://github.com/yetone/magpie) 的“本地控制面 + 多 agent 适配”思路；Magpie 管模型接入，AgentFerry 管会话上下文。两者没有隶属关系。

---

## 当前能力（v0.1）

| 能力 | 状态 |
|---|---|
| 本地索引与全文搜索 | ✅ 26 个内置只读适配器 + 自定义来源 |
| 面板查看本机所有 agent 会话 | ✅ 本地 HTTP 面板 + Electron 壳 |
| 原生写入并 `resume` | ✅ Claude Code、Codex |
| handoff 包 | ✅ 所有可读 agent |
| 迁移前连续性报告 | ✅ 每次 ferry 都有 |
| 原会话不被修改 | ✅ 测试校验源文件 SHA-256 不变 |
| 索引 / 导出 / 迁移前自动脱敏 | ✅ 默认开启 |
| 团队同步 / 审计 / 云 | ❌ v0.1 不做 |

### 已支持读取

Claude Code、Codex CLI、Cursor、CodeBuddy、WorkBuddy、Droid、DeepSeek Harness (dsh)、Pi、Qwen Code、Kimi Code、Gemini CLI、Copilot CLI、OpenCode、Cline、Roo Code、Continue、Aider、Goose、Crush、Zed、VS Code Chat、Windsurf、Trae、Qoder、Kiro、Antigravity。

仅检测、尚未映射格式：MiMo Code、Amp、T3 Code、Devin（面板会明确显示）。其它 JSON / JSONL / Markdown 存储可以通过 `config.json` 的 `customSources` 接入，无需写代码。

完整矩阵见 [docs/CAPABILITY-MATRIX.md](docs/CAPABILITY-MATRIX.md)。

---

## 快速开始

需要 **Node.js 22.5+**，没有原生模块。

```bash
git clone https://github.com/agentferry/agentferry.git
cd agentferry
npm install
npm run build
npm link            # 可选：把 agentferry 放到 PATH
```

```bash
agentferry scan
agentferry serve --open
```

不 link 也可以：

```bash
node dist/src/cli.js scan
node dist/src/cli.js serve --open
```

面板只监听 `127.0.0.1`，不上传任何数据。

> 如果 `npm install` 在下载 Electron 二进制时失败，重试，或把 `ELECTRON_MIRROR` 指向镜像。CLI、测试和 `npm run build` 不需要 Electron 二进制；只有 `npm run desktop` / `npm run dist` 需要。

桌面壳：

```bash
npm run desktop     # Electron，复用同一个本地服务
npm run dist        # 打包 Windows NSIS / macOS dmg / Linux AppImage、deb
```

**Windows `.exe`：** 详细步骤见 [docs/BUILD-WINDOWS.md](docs/BUILD-WINDOWS.md)。最短路径：

```powershell
npm ci
npm run dist:win      # release\AgentFerry-0.1.0-x64.exe（安装包）
npm run pack:win      # release\win-unpacked\AgentFerry.exe（免安装文件夹）
```

---

## 摆渡一次对话

```bash
# 1. 找到会话
agentferry search "postgres migration"
agentferry list --agent claude-code

# 2. 先看损失，不写任何东西
agentferry migrate claude-code:<session-id> --to codex --dry-run

# 3. 写入 Codex 原生 rollout
agentferry migrate claude-code:<session-id> --to codex

# 4. 在 Codex 继续
codex resume <new-codex-id>
```

目标端没有原生 writer 时，自动降级为 handoff：

```bash
agentferry migrate codex:<session-id> --to cursor
```

源文件只读，不会被修改。迁移关系记录在 `~/.agentferry/index.json`，handoff 文件在 `~/.agentferry/handoffs/`。

### 三种模式

- **native**：写目标 agent 自己的 session 格式，之后可在目标端 `resume`。目前只有 Claude Code 和 Codex；属于 best-effort，格式随版本变化。
- **handoff**：生成紧凑上下文包（最近对话、工具摘要、涉及文件、未完成事项），并为 Claude / Codex 写一个只含该包的新会话。
- **auto**：能 native 就 native，否则 handoff。

写入前的报告示例：

```
Continuity 94/100  (native mode)
kept    2 messages · 1 tool call · 1 tool result · 1 reasoning block
changed 1 file edit → paths kept, diffs may flatten
lost    2 images · 1 approval state
notes   Native write is best-effort; verify with `resume`.
        The source transcript is untouched; this is a fork, not a move.
```

这张报告才是产品核心：**别人卖“任意迁移”的魔法，这里卖“到底丢了什么”的确定性。**

---

## 工作原理

```text
Electron 壳 / 浏览器
        │  仅 127.0.0.1
本地 HTTP API + 面板
        │
canonical session model + 本地索引
        │
26 个只读 adapter（文件 / SQLite / zstd / VS Code 存储）
        │
writer：Claude JSONL · Codex rollout · handoff
```

- adapter 只读，容忍写到一半的文件；
- 所有格式统一成 `message / thinking / tool_call / tool_result / file_edit / approval / subagent / compaction` 事件；
- writer 只创建新会话，不碰源文件；
- handoff 是长尾策略：一个稳定格式，所有 agent 都能读，明确标注截断；
- 搜索是本地 BM25，支持中文 bigram，不调用 embedding 服务。

更多细节见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。

---

## 数据与隐私

所有数据在 `~/.agentferry/`（可用 `AGENTFERRY_HOME` 或 `--data-dir` 覆盖）：

```text
~/.agentferry/
├── index.json       # 元数据、搜索文本、迁移关系
├── config.json      # 可选
└── handoffs/        # Markdown + JSON 包
```

agent 存储以只读方式打开。SQLite 优先使用运行时的 `node:sqlite`（支持 WAL），否则回退到纯 JS 的 `sql.js`。密钥样式字符串在进入索引、面板、导出和迁移前会被脱敏；这是安全网，不是保证，见 [docs/PRIVACY.md](docs/PRIVACY.md)。

HTTP API 只绑定 loopback，并校验 `Host`，防止 DNS rebinding。没有 telemetry、没有云、UI 不加载外部字体或脚本。

---

## 配置

`~/.agentferry/config.json`：

```json
{
  "redact": true,
  "maxFileMb": 96,
  "disabledAgents": ["amp"],
  "scanRoots": ["D:\\work", "C:\\Users\\me\\code"],
  "customSources": [
    {
      "id": "my-agent",
      "name": "My Agent",
      "path": "~/.my-agent/sessions",
      "format": "jsonl"
    }
  ]
}
```

`customSources` 是长尾接入方式，按 JSON、JSONL、Markdown 做启发式抽取，标记为 experimental。

---

## 命令

```text
agentferry scan                 扫描并索引所有已安装 agent
agentferry list                 列出会话
agentferry search <query>       全文搜索
agentferry show <id>            以 Markdown 查看
agentferry export <id>          导出 md | json | handoff
agentferry migrate <id> --to X  迁移到目标 agent
agentferry serve                打开面板
agentferry doctor               检查存储路径与适配器状态
agentferry agents               查看能力矩阵
agentferry links                查看已完成的迁移
```

全局选项：`--json`、`--data-dir <path>`、`--no-redact`、`--help`。

---

## 已知边界

- 会话格式未公开且随版本变化；原生写入是 best-effort，迁移后请实际 `resume` 验证。
- thinking 无法跨厂商原样搬运；Claude → Claude 可保留 signature，其它目标会压平或丢弃。
- 图片、审批状态、子 agent、文件 diff 通常有损；报告会列出。
- Cursor、VS Code、Windsurf、Trae、Qoder、Kiro、Antigravity 来自内部 SQLite/JSON 存储，标记为 experimental。
- Aider 需要配置 `scanRoots`，默认不扫全盘。
- SQLite 存储（Goose、Crush、Zed）优先用 `node:sqlite`（支持 WAL）；纯 JS 回退可能读不到仍在 `-wal` 里的最新行，直到原 agent checkpoint 或关闭数据库。
- Claude Desktop 的会话在服务端，不在本地索引范围；Claude Code、Codex 以及上面的 CLI/IDE agent 才在。
- 没有团队共享、审计、加密存储或保留策略；这些是路线图，不是隐藏功能。
- 仓库里的 Electron 壳未做代码签名。

---

## 路线图

**v0.2** — Gemini CLI / OpenCode / Pi 原生 writer；增量索引；有 hooks 的 agent 优先走 hooks；可选 SQLite FTS5。

**v0.3** — adapter SDK + 固定 fixture 与兼容性测试；实时同步；对外提供 loss-report API。

**v1.0** — 团队只读链接、审计（谁在什么时候让哪个模型改了哪个客户文件）、保留与导出策略。这是愿意付费的层；本地书架保持免费。

---

## 开发

```bash
npm install
npm run build
npm test              # 34 个测试：adapter、搜索、脱敏、writer、HTTP、CLI
npm run typecheck
npm run build:demo    # 生成 ui/demo.html / ui/demo-list.html
npm run screenshots   # 需要 Playwright Chromium
```

目录：

```text
src/core        canonical 类型、store、搜索、脱敏、loss report
src/adapters    按存储家族拆分的 26 个适配器
src/writers     Claude Code、Codex、handoff
src/server      loopback HTTP API + 静态面板
src/cli         agentferry 命令
ui/             无构建依赖的面板
electron/       轻量桌面壳
test/           fixture 与端到端测试
docs/           架构、适配器、能力矩阵、隐私
```

MIT License。欢迎贡献；开 issue 时请写清 agent 名称和存储路径。
