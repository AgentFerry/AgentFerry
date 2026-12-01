# AgentFerry

**A local-first library for every coding-agent conversation on your machine — and a loss-aware ferry between them.**

AgentFerry reads the session stores that Claude Code, Codex, Cursor, CodeBuddy, WorkBuddy, DeepSeek Harness, Pi and twenty more agents already leave on disk. It gives you one searchable dashboard, then lets you **copy** a conversation into another agent while the original stays exactly where it was.

The point is not “any-to-any migration magic”. The point is a **continuity report** that tells you, before anything is written, what will be kept, what will change, and what will be left behind.

![AgentFerry dashboard](docs/screenshot.png)

<p align="center">
  <img src="docs/screenshot-modal.png" alt="Continuity report before writing" width="720" />
</p>

---

## Why this exists

Every agent invents its own session format. Claude Code writes project-scoped JSONL with thinking blocks and `tool_use` IDs. Codex writes dated `rollout-*.jsonl` files with `response_item` records. Cursor hides composer data in `state.vscdb`. dsh appends zstd frames. Zed stores zstd blobs inside SQLite. CodeBuddy and WorkBuddy look almost like Claude Code until they don’t.

The naive answer is N × M converters. That collapses under its own weight: twenty agents means 380 directions, each with its own tool schema, reasoning format, approval state and resume semantics.

AgentFerry uses the shape that scales:

> **one canonical model + N adapters + one capability matrix + two writers + a handoff fallback.**

It is deliberately honest about loss. A moved session does not carry the agent’s working memory; it carries a transcript. AgentFerry shows you the difference.

The local control-plane pattern is inspired by [Magpie](https://github.com/yetone/magpie), which manages models for many agents from one place. AgentFerry applies the same idea to conversation history. It is not affiliated with Magpie.

---

## What works today (v0.1)

| Capability | Status |
|---|---|
| Index and search local sessions | ✅ 26 built-in read adapters + custom sources |
| Dashboard for every detected agent | ✅ local HTTP UI + Electron shell |
| Native write + `resume` | ✅ Claude Code and Codex |
| Handoff packet + files | ✅ any readable agent |
| Continuity / loss report | ✅ before every ferry |
| Original session untouched | ✅ verified by tests (source SHA-256 unchanged) |
| Secret redaction before indexing/export/migration | ✅ on by default |
| Team sync, audit, cloud | ❌ intentionally out of scope for v0.1 |

### Read coverage

Native/structured readers ship for:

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

**Windows `.exe`:** see [docs/BUILD-WINDOWS.md](docs/BUILD-WINDOWS.md). The short version:

```powershell
npm ci
npm run dist:win      # release\AgentFerry-0.1.0-x64.exe (installer)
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
agentferry serve                Open the dashboard
agentferry doctor               Show detected stores and adapter status
agentferry agents               Show the capability matrix
agentferry links                Show ferries already performed
```

Global options: `--json`, `--data-dir <path>`, `--no-redact`, `--help`.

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
3. a fixture-based test (the repo runs 34 tests across 21 adapter paths);
4. a note in the capability matrix.

The long-term moat is the schema, the fixtures and the conformance tests — not a hand-written converter for every pair.

---

## Limitations (read this before trusting a ferry)

- Session formats are **undocumented and version-sensitive**. Native write is best-effort; always verify `resume` after importing.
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

**v0.2** — native writers for Gemini CLI, OpenCode and Pi; incremental indexing; hook-based collection where agents expose hooks; optional SQLite FTS5 backend.

**v0.3** — adapter SDK + conformance fixtures; live session sync; a loss-report API other tools can call.

**v1.0** — team read-only links, audit (“who asked which model to touch which client file”), retention/export policy. That is the version teams pay for; the local library remains free.

---

## Development

```bash
npm install
npm run build
npm test              # 34 tests: adapters, search, redaction, writers, HTTP, CLI
npm run typecheck
npm run build:demo    # self-contained ui/demo.html + ui/demo-list.html
npm run screenshots   # requires Playwright's Chromium
```

Layout:

```text
src/core        canonical types, store, search, redaction, loss report
src/adapters    one file per store family (26 adapters)
src/writers     Claude Code, Codex, handoff
src/server      loopback HTTP API + static dashboard
src/cli         agentferry command
ui/             dependency-free dashboard
electron/       thin desktop shell
test/           fixtures + end-to-end tests
docs/           architecture, adapters, matrix, privacy
```

The project is MIT licensed. Contributions are welcome; start with an issue that names the agent and the store path you want to support.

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
