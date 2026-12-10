# Architecture

AgentFerry is one Go program: the **engine** in [engine/](../engine/README.md), a vendored, rebranded fork of [Magpie](https://github.com/yetone/magpie). It has no Electron shell, no Node dashboard and no sidecar process.

```text
         ┌────────────────────────────────────────────────┐
         │                engine/bin/agentferry           │
         │                                                │
  window │  Wails (WebView2 · WKWebView · WebKitGTK)      │
  tray   │  internal/gui                                  │
  tui    │  internal/tui (Bubble Tea)                     │
  web    │  internal/gui + internal/gateway (HTTP)        │
  cli    │  internal/cli                                  │
         └───────────────┬────────────────────────────────┘
                         │
        ┌────────────────┼─────────────────┬──────────────┐
        │                │                 │              │
  internal/sessions  internal/memory  internal/library  internal/gateway
  (read, carry,      (facts, digest,  (skills, MCP,     (providers, routing,
   relocate, purge)   sync, prune)     instructions)     accounts, usage)
        │                │
        └────────────────┴────────── agent stores on disk (read-only)
```

## Surfaces

The window, the tray, the terminal UI, the web UI and the CLI are five front doors to the same runtime. They share one settings file (`~/.config/agentferry`), one library index and one gateway. The web UI is the window's own pages served over HTTP, so a page is never written twice.

## Reading

`internal/sessions` discovers each agent's store, decodes it (JSONL, SQLite, zstd frames, VS Code's `state.vscdb`, WSL homes) and normalizes it into one session model: messages, reasoning, tool calls and results, files, subagents, compactions. Every reader opens the source read-only.

## Writing

A ferry is a copy with a new identity: a native writer creates a session in the target agent's own format with a new ID and a parent link, and the original is never edited or deleted. Where a native writer does not exist the engine falls back to an explicit handoff packet. Every ferry has a preview — the continuity report — before it writes.

## Memory

`internal/memory` keeps durable project records apart from transcripts: facts, decisions and conventions with provenance, search, digest and prune. They are written into the target agent's memory file inside a managed block. Sync (`internal/davsync`) merges them between computers through WebDAV, S3, Azure Blob or a private GitHub repository.

## Library

`internal/library` writes instructions, MCP server definitions and skills into every agent from one place, and can put one MCP router endpoint in front of all of them.

## Gateway

`internal/gateway` serves the OpenAI, Anthropic and Gemini protocols on one address, routing each request by the model an agent picked: providers and keys, routing groups, subscription accounts and quotas, budgets, usage history and request hooks.

## Conversation archive

A self-hosted server is also where its desktops' conversations collect: `internal/archive` keeps each pushed session under `<settings.Dir()>/archive/<user>/<agent>/<id>.json`, one folder per gateway key's user. Desktops push with `agentferry archive push` and pull from other machines with `list|pull`; the server's Library, memory and MCP travel back the other way through a Remote agentferry provider. Detail: [engine/docs/subsystems/conversation-archive.md](../engine/docs/subsystems/conversation-archive.md).

## Server (`server/`)

The multi-computer service is a product of its own: a separate Go module beside the engine, not compiled into the client. It serves `/v2` on Postgres with pgvector — accounts, per-device bearer tokens (SHA-256 at rest), projects and sessions pushed by each device, user-initiated deliveries between devices, and a library of skills, MCP servers, prompts and knowledge items. Migrations are embedded in the binary and applied at start; state lives under `server/data/` (`postgres/`, `files/`) when run from its compose file.

The client side is `engine/internal/serverlink` (the token in `<config>/agentferry/server-link.json`, 0600; pushes redacted with `internal/redact`; hashes of what was pushed, so the next push only sends changes) and the built-in `server` plugin, which draws the Server page. Devices see only their own account: an account never sees another's conversations. Guide: [server/README.md](../server/README.md).

## Where the detail lives

The engine documents each subsystem under [engine/docs/subsystems/](../engine/docs/subsystems/); [engine/docs/reference.md](../engine/docs/reference.md) is the long-form reference.
