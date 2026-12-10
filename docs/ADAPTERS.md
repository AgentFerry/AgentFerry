# Agent support

Session reading, carrying and writing live in the engine's
[`internal/sessions`](../engine/internal/sessions/) package. Every reader is
**read-only**: source stores are opened for reading, caches are built beside
them, and nothing in an agent's folder changes until you explicitly carry a
session into another agent.

## What is read

The engine discovers and reads each agent's own store, including:

- JSONL transcripts (Claude Code, Codex, Gemini CLI, Antigravity, OpenCode,
  Droid, Kimi, Grok, Qwen, WorkBuddy/CodeBuddy, Pi and others);
- SQLite stores (Cursor's `state.vscdb`, Zed, and agent databases opened with
  WAL);
- zstd-compressed frames and packed/binary formats (`zcode`, `dsh`, Hermes);
- WSL homes and alternate profiles for agents that have them.

Each store becomes one session model — messages, reasoning, tool calls and
results, files, subagents, compactions, tokens and cost — so the library,
search and the ferry work the same way across agents.

## What is written

A ferry never edits the original. It writes a new session with a new ID and a
parent link:

- **native carry** — Claude Code, Codex, OpenCode, Grok Build, Pi, oh-my-pi,
  Raft, Cindy and Qoder's sessions can be converted for each other
  (`carry_convert.go`), and Pi's sessions can be handed to oh-my-pi with its own
  `--fork` command without conversion;
- **handoff packet** — when a native writer is not available, an explicit
  Markdown/JSON packet is written for the target to read.

The engine decides per session which of these is possible from the source
format, the target's installed version and the folder the session belongs to;
the Sessions page shows the options before anything is written.

## Adding an agent

An agent is added in the engine, not in this repository's former TypeScript
adapters. Look at a nearby reader in
[`internal/sessions`](../engine/internal/sessions/) (for example
`claude.go` or `codex.go`), its tests, and the discovery list; then add the
store's discovery, parser and — if the agent can resume sessions — a carry or
convert path. The engine's [code standards](../engine/docs/code-standards.md)
apply.
