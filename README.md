# AgentFerry

**A local-first library for every coding-agent conversation on your machine — and a loss-aware ferry between them.**

AgentFerry reads the session stores that Claude Code, Codex, Cursor, CodeBuddy, WorkBuddy, DeepSeek Harness, Pi and twenty more agents already leave on disk. It gives you one searchable dashboard, then lets you **copy** a conversation into another agent while the original stays exactly where it was.

It also carries **project memory**, not only transcripts: a Codex project can be ferried into Claude Code together with a project brief, its `AGENTS.md` context, and a managed `CLAUDE.md` block. See [docs/MEMORY.md](docs/MEMORY.md).

The point is not “any-to-any migration magic”. The point is a **continuity report** that tells you, before anything is written, what will be kept, what will change, and what will be left behind.

![AgentFerry dashboard](docs/screenshot.png)

<p align="center">
  <img src="docs/screenshot-modal.png" alt="Continuity report before writing" width="720" />
</p>

---

## Download and run

Every push to `main` and every `v*` tag builds installers on GitHub Actions and
publishes them on [Releases](https://github.com/agentferry/agentferry/releases):

- Windows: `AgentFerry-<version>-x64.exe` (NSIS installer)
- macOS: `.dmg` and `.zip` for Intel and Apple Silicon
- Linux: `.AppImage` and `.deb`
- Docker: `ghcr.io/agentferry/agentferry:latest` for `linux/amd64` and `linux/arm64`

`main-latest` is a rolling prerelease rebuilt from the latest commit; version
tags are stable releases. `SHA256SUMS.txt` is attached to every release.

Release builds are signed and notarized when the repository has the signing
secrets (`WINDOWS_CSC_LINK`, `MACOS_CSC_LINK`, `APPLE_ID`,
`APPLE_APP_SPECIFIC_PASSWORD`, `APPLE_TEAM_ID`). Without them the binaries
still run, but Windows SmartScreen or macOS Gatekeeper may show an
“unidentified developer” warning; use **More info → Run anyway**, or build
from source. Docker avoids the issue entirely.

### Docker / NAS

```sh
docker compose up -d
docker compose logs agentferry | grep token
```

Open `http://<server>:4319/?token=<token>`. Every computer keeps its own desktop
app; the server is the aggregation center that archives conversations, holds
the shared memory, and distributes private skills and MCP definitions. Clients
push, pull and install with `agentferry hub`. Full guide:
[docs/DOCKER.md](docs/DOCKER.md).

---

## Why this exists

Every agent invents its own session format. Claude Code writes project-scoped JSONL with thinking blocks and `tool_use` IDs. Codex writes dated `rollout-*.jsonl` files with `response_item` records. Cursor hides composer data in `state.vscdb`. dsh appends zstd frames. Zed stores zstd blobs inside SQLite. CodeBuddy and WorkBuddy look almost like Claude Code until they don’t.

The naive answer is N × M converters. That collapses under its own weight: twenty agents means 380 directions, each with its own tool schema, reasoning format, approval state and resume semantics.

AgentFerry uses the shape that scales:

> **one canonical model + N adapters + one capability matrix + two writers + a handoff fallback.**

It is deliberately honest about loss. A session copy does not carry runtime state — it carries a transcript. The memory layer carries durable project context separately, and the report shows what a session ferry leaves behind.

The local control-plane pattern is inspired by [Magpie](https://github.com/yetone/magpie), which manages models for many agents from one place. AgentFerry vendors a rebranded, local-only fork of Magpie as its gateway engine (MIT, notices kept in [`engine/`](engine/)). It is not affiliated with the upstream project.

---

## What works today (v0.1)

| Capability | Status |
|---|---|
| Index and search local sessions | ✅ 26 built-in read adapters + custom sources |
| Dashboard for every detected agent | ✅ local HTTP UI + Electron shell |
| Native write + `resume` | ✅ Claude Code and Codex |
| Handoff packet + files | ✅ any readable agent |
| Continuity / loss report | ✅ before every ferry |
| Project memory sync (experimental) | ✅ `CLAUDE.md` / `AGENTS.md` / `GEMINI.md` managed blocks |
| Original session untouched | ✅ verified by tests (source SHA-256 unchanged) |
| Secret redaction before indexing/export/migration | ✅ on by default |
| Gateway engine: providers, routing, masking, plugins, usage, library, artifacts, sync | 🧪 bundled headless engine, separate window |
| Unified memory between the engine and the ferry | 🧪 mirrored by `agentferry memory engine sync` |
| Shared session/memory server (`agentferry hub`) | 🧪 token-protected HTTP API, Docker/NAS, skill/MCP bundles |
| Team sync, audit, cloud | ❌ intentionally out of scope for v0.1 |

### Read coverage

Readers ship for:

Claude Code · Codex CLI · Cursor · CodeBuddy · WorkBuddy · Droid · DeepSeek Harness (dsh) · Pi · Qwen Code · Kimi Code · Gemini CLI · Copilot CLI · OpenCode · Cline · Roo Code · Continue · Aider · Goose · Crush · Zed · VS Code Chat · Windsurf · Trae · Qoder · Kiro · Antigravity.

Detected but not yet mapped (the UI tells you so): MiMo Code, Amp, T3 Code, Devin. Any other JSON/JSONL/Markdown store can be added through `customSources` in `config.json` without writing code.

See the full matrix in [docs/CAPABILITY-MATRIX.md](docs/CAPABILITY-MATRIX.md).

---

## Quick start

Requires **Node.js 22.5+** (tested on 22.23). No native modules.

```bash
git clone https://github.com/agentferry/agentferry.git
cd agentferry
npm install
npm run build
npm link            # optional: puts `agentferry` on PATH
```

Scan this machine and open the dashboard:

```bash
agentferry scan
agentferry serve --open
```

Or without linking:

```bash
node dist/src/cli.js scan
node dist/src/cli.js serve --open
```

The dashboard binds to `127.0.0.1` only. Nothing is sent anywhere.

> If `npm install` fails while downloading the Electron binary, retry or point `ELECTRON_MIRROR` at a mirror. The CLI, tests and `npm run build` do not need the Electron binary; only `npm run desktop` / `npm run dist` do.

### Desktop shell

```bash
npm run desktop     # builds and launches Electron against the same local service
npm run dist        # packaged installers via electron-builder
```

Electron packaging targets Windows NSIS, macOS dmg/zip, and Linux AppImage/deb. The shell is a thin wrapper around the same HTTP service used by `agentferry serve`.

### Gateway engine

The desktop app also starts a headless gateway engine built from [`engine/`](engine/), a rebranded MIT fork of Magpie. It is the local control plane for model providers, subscriptions and accounts, routing groups, privacy masking, plugins, usage and cost, the library (instructions, MCP, skills), artifacts, memory and sync. It listens on loopback only:

- gateway: `127.0.0.1:17325` (`AGENTFERRY_GATEWAY_ADDR` to change)
- web UI: a random loopback port, opened from **Gateway → Open AgentFerry Gateway** (`Ctrl/Cmd+Shift+G`)

The engine is optional in a development checkout; build it once with:

```bash
npm run build:engine
npm run smoke:engine   # starts it, checks the web surface, stops it
```

Requirements: Go 1.26.8+ (the toolchain is fetched automatically if missing). See [docs/ENGINE.md](docs/ENGINE.md) for the architecture, what is wired today, branding/hosted-service status and the parity roadmap.

The engine does **not** send telemetry. Hosted Magpie services are off: artifact, library and group sharing say “sharing is off here” unless `AGENTFERRY_SHARE_SITE` names a compatible self-hosted server; the icon proxy fetches directly unless `AGENTFERRY_ICON_PROXY` is set; the hosted partner list is not fetched, and plugins are discovered from public GitHub community data, not an AgentFerry market. Auto-update is not wired; use GitHub Releases.

### Coming from Magpie

Magpie keeps its files in the same layout as the engine. On the first launch after installing, the desktop app offers **Migrate now / Not now / Choose folder…**; the same import is available later from **File → Import from Magpie…**.

It carries over:

- model providers and their API keys, settings, `logins.json`, caller keys and app sign-ins;
- the Library: `library.json` with instructions, MCP servers and skills, plus `library/`;
- memory (`memory.json` or the `memory/` folder) and `distill.json`;
- `plugins.yml`, `plugin-icons.json` and MCP sign-ins.

AgentFerry's own values win: missing keys are filled in, arrays and library folders only gain entries they lack, and nothing already configured is replaced. Magpie's gateway key keeps its value, so clients already using it go on working; Magpie's gateway port and key id are reset because AgentFerry uses its own. Magpie's built-in MCP servers (`magpie-memory`, `magpie-web-search`, …) are renamed to AgentFerry's and pointed at the AgentFerry binary, so they don't keep calling a program that is about to be removed. Caches and history (`mcp-npm`, `usage.jsonl`, `routing/`, `icons/`, backups) stay behind.

From a terminal or a headless install:

```bash
agentferry import-magpie --dry-run   # what would come over
agentferry import-magpie --yes       # import, then restart AgentFerry
agentferry import-magpie --from /path/to/magpie --to ~/.config/agentferry
```

The import writes only the engine's config folder (`~/.config/agentferry`, or `$XDG_CONFIG_HOME/agentferry`); nothing leaves the computer.

**Windows `.exe`:** see [docs/BUILD-WINDOWS.md](docs/BUILD-WINDOWS.md). The short version:

```powershell
npm ci
npm run dist:win      # release\AgentFerry-<version>-x64.exe (installer)
npm run pack:win      # release\win-unpacked\AgentFerry.exe (no install)
```

---

## Ferry a conversation

```bash
# 1. Find the session
agentferry search "postgres migration"
agentferry list --agent claude-code

# 2. Inspect the continuity report without writing anything
agentferry migrate claude-code:<session-id> --to codex --dry-run

# 3. Write a native Codex rollout
agentferry migrate claude-code:<session-id> --to codex

# 4. Continue in Codex
codex resume <new-codex-id>
```

For an agent without a native writer, a handoff packet is written instead:

```bash
agentferry migrate codex:<session-id> --to cursor
agentferry migrate codex:<session-id> --to cursor --mode handoff
```

The source is **never** opened for writing. The result includes a provenance link in `~/.agentferry/index.json` and a packet under `~/.agentferry/handoffs/`.

### Modes

- **native** — write the target’s own session format, then `resume` there. Claude Code and Codex only. Best-effort and version-sensitive.
- **handoff** — write a compact packet (recent turns, tool summary, files touched, open threads) and, for Claude/Codex, a one-turn session containing it. Works for every readable agent.
- **auto** — native when the target supports it, handoff otherwise.

Before writing, AgentFerry scores the ferry:

```
Continuity 94/100  (native mode)
kept    2 messages · 1 tool call · 1 tool result · 1 reasoning block
changed 1 file edit → paths kept, diffs may flatten
lost    2 images · 1 approval state
notes   Native write is best-effort; verify with `resume`.
        The source transcript is untouched; this is a fork, not a move.
```

That report is the product. It is generated from the target’s published capability matrix, not from optimism.

---

## Memory, not only transcripts

A ferry copies a transcript. A **project memory** carries what the next agent
should know before it starts: the original request, files touched and open
threads — plus decisions and conventions you add with `agentferry memory add`
or import from the other agent's rule file.

```bash
# Index, then ferry the latest Codex session into Claude Code and write CLAUDE.md
agentferry scan
agentferry sync --latest --agent codex --to claude-code --cwd .

# Continue in Claude Code
claude --resume <printed-session-id>
```

What is carried:

- the native Claude Code session (so `resume` works);
- a deterministic project brief stored in `~/.agentferry/memory.jsonl`;
- the source project's `AGENTS.md` (minus generated blocks), imported as a
  memory record;
- a managed block in the target project's `CLAUDE.md` (or `AGENTS.md` for
  Codex), written between `<!-- agentferry:memory:start -->` markers.

The memory file itself is never replaced. AgentFerry only rewrites its own
marked block, preserves the file's line endings, and opens the source memory
file read-only. No model call is involved in this version.

```bash
agentferry memory list --project .
agentferry memory search "database choice"
agentferry memory add "Use SQLite for the local index" --kind decision --project .
agentferry memory sync --to all --cwd . --dry-run
agentferry memory engine sync          # mirror with the gateway engine's store
```

### Share one library across computers

Every computer keeps its own desktop app. One machine (a NAS, a home server, a
VPS) can run the Docker image as an **aggregation center**: an archive of
pushed conversations, one shared memory store, and the distribution point for
private skills and MCP definitions.

```bash
# Pair this desktop: the server owner runs `agentferry hub devices approve <id>`
agentferry hub pair --server https://ferry.example.com --name laptop-a

agentferry hub push --latest 20
agentferry hub list
agentferry hub pull <session-id> --to claude-code --cwd ~/work/project

# Turn selected history into a private knowledge page or skill, then distribute it
agentferry hub distill --name team-lessons --kind knowledge --latest 20
agentferry hub library list
agentferry hub library pull team-lessons --to ~/notes/agentferry
agentferry hub library pull review --to ~/.claude/skills/review

agentferry hub clients
```

Sharing is explicit and one-directional per command: the server never writes
into an agent on your computer by itself. A paired device gets its own token,
which the owner can revoke; the owner token is only needed to approve devices.
Run the server with Docker on a NAS or VPS: [docs/DOCKER.md](docs/DOCKER.md).

Full design, data model and roadmap: [docs/MEMORY.md](docs/MEMORY.md).

---

## How it works

```text
┌────────────────────────────┐
│ Electron shell / browser   │
└─────────────┬──────────────┘
              │  127.0.0.1 only
┌─────────────▼──────────────┐
│ local HTTP API + dashboard │
└─────────────┬──────────────┘
              │
     ┌────────▼─────────┐
     │ canonical model  │  messages · thinking · tools · files
     │ + local index    │  approvals · subagents · compaction
     └────────┬─────────┘
              │
   ┌──────────┴───────────┐
   │ 26 read adapters     │  file / SQLite / zstd / VS Code stores
   └──────────┬───────────┘
              │
   ┌──────────┴───────────┐
   │ writers              │  Claude JSONL · Codex rollout · handoff
   └──────────────────────┘
```

- **Adapters** only read. They expose a capability matrix and tolerate corrupt or partially written files.
- **Canonical events** are the contract. Every store becomes the same `message / thinking / tool_call / tool_result / file_edit / approval / subagent / compaction` stream.
- **Native writers** create new sessions with new IDs and a parent link. They never edit the source.
- **Handoff** is the long-tail strategy: one stable format that every agent can read, with explicit truncation.
- **Search** is local BM25 over title + conversation text, with CJK bigram tokenization. No embedding service, no network.

More detail: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

---

## Data and privacy

Everything lives in `~/.agentferry/` (override with `AGENTFERRY_HOME` or `--data-dir`):

```text
~/.agentferry/
├── index.json       # metadata + search text + provenance links
├── memory.jsonl     # durable project memory records (experimental)
├── config.json      # optional
└── handoffs/        # Markdown + JSON packets
```

Agent stores are opened **read-only**. SQLite databases are read with WAL support when the runtime provides `node:sqlite`, with a pure-JS `sql.js` fallback. Secret-looking strings are redacted before they enter the index, the dashboard, exports, or a ferry. Redaction is a safety net, not a guarantee — see [docs/PRIVACY.md](docs/PRIVACY.md).

The HTTP API binds to loopback and rejects non-local `Host` headers (DNS-rebinding defense). There is no telemetry, no cloud, and no external font or asset request in the UI.

---

## Configuration

`~/.agentferry/config.json`:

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

`customSources` is the escape hatch: point it at a JSON, JSONL or Markdown store and it will heuristically extract messages. It is intentionally marked experimental.

---

## CLI

```text
agentferry scan                 Index every installed agent
agentferry list                 List sessions
agentferry search <query>       Full-text search
agentferry show <id>            Render a session as Markdown
agentferry export <id>          Export md | json | handoff
agentferry migrate <id> --to X  Copy into another agent
agentferry sync                 Ferry the latest session + sync project memory
agentferry memory               List, search, add, forget or sync memory
agentferry import-magpie        Bring Magpie's setup over (--dry-run, --yes)
agentferry gateway <command>    Run the bundled gateway engine CLI
agentferry serve                Open the dashboard
agentferry doctor               Show detected stores and adapter status
agentferry agents               Show the capability matrix
agentferry links                Show ferries already performed
```

Global options: `--json`, `--data-dir <path>`, `--no-redact`, `--help`.

`agentferry gateway …` is a pass-through to the bundled engine's own CLI:

```bash
agentferry gateway --help          # providers, accounts, groups, usage, library, …
agentferry gateway providers       # list providers and models
agentferry gateway doctor          # engine diagnostics
agentferry gateway serve --web     # gateway + engine web UI without Electron
```

---

## Adding an agent

The adapter contract is small:

```ts
interface Adapter {
  def: AgentDefinition;
  detect(ctx): Promise<Detection>;
  scan(ctx): Promise<Session[]>;
  load(ctx, ref): Promise<Session>;
}
```

If you can map a store into canonical events, you can add an agent. Start with [docs/ADAPTERS.md](docs/ADAPTERS.md). A contribution is expected to include:

1. a parser that tolerates partial writes;
2. a capability declaration that is honest about thinking, tools, images and approvals;
3. a fixture-based test (the suite covers adapters, writers, memory and CLI);
4. a note in the capability matrix.

The long-term moat is the schema, the fixtures and the conformance tests — not a hand-written converter for every pair.

---

## Limitations (read this before trusting a ferry)

- Session formats are **undocumented and version-sensitive**. Native write is best-effort; always verify `resume` after importing.
- Project memory is **experimental**: briefs are deterministic, not model-distilled. Managed-block sync targets Claude Code, Codex and Gemini CLI; other agents receive `AGENTFERRY.md`.
- Memory is CLI-first in this version; the dashboard does not render memory records yet.
- Claude Code scopes projects by working directory. A ferry with the same `cwd` joins that project; a different `cwd` creates a separate project. Pass `--cwd` deliberately.
- Memory sync writes to the target project root only when you run `sync` or `migrate --memory`; use `--dry-run` to inspect the exact block first.
- Thinking blocks are not portable across vendors. Claude → Claude can keep signatures; everything else flattens or drops them.
- Images, approval state, sub-agent links and file diffs are usually lossy. The report says so.
- Cursor, VS Code, Windsurf, Trae, Qoder, Kiro and Antigravity are extracted from internal SQLite/JSON stores and are marked experimental.
- Aider discovery needs `scanRoots`; it does not crawl your entire disk by default.
- SQLite stores (Goose, Crush, Zed) are read with WAL support when the runtime provides `node:sqlite`; the pure-JS fallback may miss rows still in `-wal` until the owning agent checkpoints.
- Claude Desktop conversations live server-side and are not indexed. Claude Code, Codex and the CLI/IDE agents above are.
- No team sharing, audit trail, encryption-at-rest or retention policy yet. Those are roadmap items, not hidden features.
- The Electron shell is not code-signed in this repository.

---

## Roadmap

**v0.2 (in progress)** — project memory MVP (local records, deterministic briefs, `CLAUDE.md`/`AGENTS.md` sync); the bundled gateway engine (providers, routing, masking, plugins, usage, Library, artifacts, sync); native writers for Gemini CLI, OpenCode and Pi; incremental indexing; hook-based collection where agents expose hooks; optional SQLite FTS5 backend.

**v0.3** — deeper memory merge: deletion propagation, a migration report, conflict review, and editing an engine memory without losing its `af:` link; engine/ferry session cross-links; memory review queue, deduplication and conflict detection, more memory targets, portable memory bundles; adapter SDK + conformance fixtures; live session sync; a loss-report API other tools can call.

**v1.0** — team read-only links, audit (“who asked which model to touch which client file”), retention/export policy. That is the version teams pay for; the local library remains free.

---

## Development

```bash
npm install
npm run build
npm test              # 41 tests: adapters, search, redaction, writers, memory, HTTP, CLI
npm run typecheck
npm run build:demo    # self-contained ui/demo.html + ui/demo-list.html
npm run screenshots   # requires Playwright's Chromium
```

Layout:

```text
src/            canonical model, store, search, redaction, loss report, memory
src/adapters/   one file per store family (26 adapters)
src/writers/    Claude Code, Codex, handoff
src/server.ts   loopback HTTP API + static dashboard
src/cli.ts      agentferry command
ui/             dependency-free dashboard
electron/       thin desktop shell
engine/         headless Go gateway engine (rebranded MIT fork; see docs/ENGINE.md)
scripts/        build/smoke demo and engine helpers
test/           fixtures + end-to-end tests
docs/           architecture, adapters, matrix, memory, engine, privacy
```

CI runs on Linux, macOS and Windows (`.github/workflows/ci.yml`). Every push to
`main` builds Windows NSIS, macOS x64/arm64 dmg/zip and Linux AppImage/deb
packages and refreshes the rolling `main-latest` prerelease; a `v*` tag
publishes a versioned release with `SHA256SUMS.txt`
(`.github/workflows/release.yml`). See [docs/RELEASING.md](docs/RELEASING.md).

The project is MIT licensed. Contributions are welcome; start with an issue that names the agent and the store path you want to support. By participating you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

---

## Format references

AgentFerry’s parsers were built from public format notes and real fixtures. Useful references:

- [deja-vu session-format registry](https://github.com/vshulcz/deja-vu/tree/main/docs/registry)
- [Pi session format](https://raw.githubusercontent.com/vshulcz/deja-vu/db6bb255d9ca269197e0929939348f18b37f2523/docs/registry/pi.html)
- [DeepSeek Harness session format](https://raw.githubusercontent.com/vshulcz/deja-vu/6e275d91e7dfe6a6ea2e7b37696ea33a5369c4f0/docs/registry/deepseek.html)
- [CodeBuddy directory structure](https://www.codebuddy.ai/docs/cli/codebuddy-dir)
- [WorkBuddy session manager](https://github.com/Ne0x-ai/workbuddy-session-manager)
- [Copilot CLI session format](https://github.com/specstoryai/getspecstory/blob/main/specstory-cli/pkg/providers/copilotcli/COPILOTCLI-FORMAT.md)
- [Goose session storage](https://goose-docs.ai/docs/guides/sessions/session-management/)
- [Crush sessions](https://github.com/charmbracelet/crush)
- [Zed thread store](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/zed.md)
