# AgentFerry engine

AgentFerry itself: one Go program with a Wails window, a tray icon, a TUI, a
web UI and a CLI. It reads the session stores of the coding agents on the
machine, carries a conversation into another agent, keeps project memory, and
serves the model gateway, providers, accounts, routing, plugins and library.

This directory is a **vendored fork** of [Magpie](https://github.com/yetone/magpie),
pinned at the commit in [UPSTREAM](UPSTREAM) (`b751729b…`, 2026-12-10) and
watched daily since ([docs/UPSTREAM.md](../docs/UPSTREAM.md)).
Magpie is MIT-licensed; its original license is kept in [LICENSE](LICENSE),
and every third-party notice Magpie carries is kept in
[THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES). Rebranding and local-only changes
are described below; the upstream copyright notice is preserved as the MIT
license requires.

## Build

From the repository root:

```sh
npm run build           # the desktop app -> engine/bin/agentferry
npm run build:headless  # no window, no cgo: servers, Docker, CI
```

Or from this directory, with GNU make:

```sh
make build           # the desktop app for this machine
make cli             # the headless, cross-compiling build
make dev             # UI from internal/gui/assets, reload on save
```

The desktop build uses Wails with tags `production,grpcnotrace` (plus `gtk3`
on Linux, which needs GTK 3 and WebKitGTK 4.1 through cgo). The headless build
uses `nogui,grpcnotrace` with `CGO_ENABLED=0`.
agentferry finds the subscriptions your agents are signed in to by reading their sign-ins (Claude Code's and Codex's files, the Keychain). To keep it from reading them, turn off Settings → Privacy → *Subscription accounts*, or run `agentferry accounts discovery off` (`on` turns it back on). `AGENTFERRY_NO_ACCOUNTS=1` turns it off for one run without changing the saved setting. API-key providers work either way. `AGENTFERRY_NO_KEYCHAIN=1` keeps one run away from the system keychain only (macOS' Keychain, Linux's Secret Service, Windows' Credential Manager): no item is read, written or deleted, and sign-ins kept in files, such as Codex's `auth.json`, are read as before.

## Supported agents

<table>
<tr><td>

Claude Code · Claude Desktop · Claude Science · cc-haha · Codex · Gemini CLI · Antigravity CLI · Dim · OpenCode · OpenChamber · MiMo Code · DevEco Code · Pi · oh-my-pi · StepCode · MothX · PenguinHarness · Aside · OmO · Prime Agent · mu · Feynman · Goose · Cursor CLI · Cursor Private Inference · Zed · VS Code Chat · VS Code Insiders · VSCodium Chat · Zoo Code · JetBrains Air · Air (JetBrains IDEs) · Copilot (JetBrains) · Copilot CLI · GitHub Copilot · Crush · DeepSeek Harness · Reasonix Studio · Command Code · fx · Devin · Hermes Agent · Mister Morph · Kimi Code · jcode · Mistral Vibe · Bub · Qwen Code · Muse Code · Empryo · oi · nanobot · miniQ · Paimon · MiniMax Code · Droid · Cline · Qoder · Qoder CN · Grok Build CLI · Kigi · Grok App · ZCode · WorkBuddy · WorkBuddy AI · CodeBuddy · Pencil · Paseo · OpenPencil · OpenBot · Craft Agents · Tuanjie Cowork · NewMax · PopAgent · LiveAgent · Raycast · Tinycast · Wox · Juggler · NextAI Translator · DeepTutor · Kiro Crew · OpenMausBot · PI-Desktop · T3 Code · OpenHanako · AtomCode · Open Code Review · Snow CLI · Alma · Shelley · Cindy · Lody · AionUi · Cherry Studio · Ante · AstrBot · QwenPaw · OpenClaw · Avibe · Kun · Nowledge Mem

The binary also exposes the memory store to tools outside Go:

```sh
agentferry memory list|search|save|update|forget [--json]
```

They go through the same lock, journal and validation as the MCP server and
the GUI; do not edit the Markdown files under the config folder directly.

Requirements: Go 1.26.8 or newer (the toolchain is fetched automatically by
`GOTOOLCHAIN=auto` when it is not installed). Node.js is only needed by
plugins, MCP servers and the build scripts.

## What changed from upstream

- The Go module is `github.com/agentferry/agentferry/engine`; imports,
  identifiers, CLI output, environment variables (`AGENTFERRY_*`), data
  folders, embedded assets and documentation use the AgentFerry name.
- The hosted vendor surface is removed or off by default:
  - no usage telemetry (`internal/stats` sends only in tests that name a host);
  - no hosted partner list (`internal/provider/partners.go` is `off`);
  - no hosted update feed is assumed: releases are built by this repository's
    GitHub Actions and the update source points at this repository.
- The marketing site (`site/`), upstream READMEs, development notes and
  GitHub workflow files are not vendored; the root repository owns those.
- The hosted sharing, import-link, icon-proxy and plugin-market endpoints that
  Magpie operated are **not** reimplemented. Their code paths remain where
  they are harmless and are disabled by default; see
  [docs/ENGINE.md](../docs/ENGINE.md) for the exact status.

## Updating the fork

The pin lives in [UPSTREAM](UPSTREAM) and is watched daily by
`.github/workflows/upstream.yml`; `node scripts/upstream.mjs` prints what
landed since it. [docs/UPSTREAM.md](../docs/UPSTREAM.md) has the full
procedure. In short:

1. Fetch the upstream commit to vendor.
2. Copy it with `scripts/`-level exclusions (`.git`, `site`, upstream READMEs).
3. Re-apply the rename and local-only patches. The intended rename is:
   `github.com/yetone/magpie` → `github.com/agentferry/agentferry/engine`,
   `MAGPIE_*` → `AGENTFERRY_*`, `Magpie` → `AgentFerry`, `magpie` →
   `agentferry` in text files, plus filenames containing `magpie`.
4. Build `npm run build` and `npm run build:headless` and run the packages the
   change touched: `go test ./internal/memory ./internal/stats` and
   `go test ./internal/provider -run 'Partner'` (the full provider suite has
   real Codex-app integration tests and is not run in CI).
5. Update `UPSTREAM` (commit and date) and the line in `docs/ENGINE.md`.

The daily check is repository maintenance: the shipped client never contacts
upstream.

Do not replace the engine wholesale: the local-only patches and the
AgentFerry integration live here.
