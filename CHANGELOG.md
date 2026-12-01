# Changelog

## 0.1.0 — 2026-11-30

First public cut.

### Added

- Local session library with SQLite-backed stores, JSONL stores, zstd blobs, VS Code `state.vscdb` and SQLite project databases.
- 26 built-in read adapters:
  Claude Code, Codex, Cursor, CodeBuddy, WorkBuddy, Droid, DeepSeek Harness (dsh), Pi, Qwen Code, Kimi Code, Gemini CLI, Copilot CLI, OpenCode, Cline, Roo Code, Continue, Aider, Goose, Crush, Zed, VS Code Chat, Windsurf, Trae, Qoder, Kiro, Antigravity.
- Custom JSON/JSONL/Markdown sources via `~/.agentferry/config.json`.
- Canonical event model: messages, thinking, tool calls/results, file edits, approvals, subagents, compaction.
- Capability matrix + continuity/loss report before every ferry.
- Native writers for Claude Code JSONL and Codex rollouts.
- Handoff packet (Markdown + JSON) for every readable agent; one-turn native handoff session for Claude/Codex.
- Fork semantics: source never modified; provenance links in the local index.
- Local BM25 search with CJK bigram tokenization; project/agent filters.
- Local HTTP API bound to loopback with Host validation.
- Electron desktop shell and electron-builder configuration for Windows/macOS/Linux.
- Offline dashboard with session browser, timeline, continuity report and ferry flow.
- Secret redaction before indexing, export and migration.
- 34 tests covering adapters, search, redaction, loss scoring, native writers, source immutability, HTTP and CLI.

### Known limitations

- Native writers are best-effort; verify `resume` after importing.
- Images, approval state, sub-agent links and file diffs are lossy.
- Cursor and VS Code-family stores are internal and marked experimental.
- No team sharing, audit, encryption at rest or retention policy.
- Desktop builds are not code-signed.
