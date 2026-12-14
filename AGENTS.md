# AgentFerry

AgentFerry is a desktop app and shared server for the conversations and
projects of coding agents (Claude Code, Codex, OpenCode, Cursor, Gemini CLI
and others): it lists them, lets a project move to another agent, and routes
each agent's model calls through one gateway. The desktop app is the Go/Wails
engine itself — one binary with a window, a tray icon, a TUI, a web UI and a
CLI. There is no Electron or Node UI.

## Layout

- `engine/` — the app: Go/Wails desktop, CLI, gateway, agent adapters,
  session readers, GUI assets. A rebranded fork of
  [yetone/magpie](https://github.com/yetone/magpie); `engine/UPSTREAM` is the
  pin.
- `server/` — the self-hosted shared server (Go, PostgreSQL/pgvector) that
  devices sync to.
- `site/` — the static site for useagentferry.com. Plain HTML, no build step.
- `scripts/` — build, release, smoke and upstream tooling.
- `docs/` — architecture, deployment, ports, releasing.

## Commands

Run from the repository root:

```sh
npm test                     # go vet + go test for the whole engine (internal/library alone is ~20 min on Windows: it is slow, not hung)
npm run build                # desktop app for this platform
npm run start                # run the dev app
npm run build:headless       # server/headless build
npm run smoke                # smoke the engine
npm run check:upstream       # upstream Magpie commits since the pin
```

## Working rules

- Read [`engine/docs/code-standards.md`](engine/docs/code-standards.md) before
  changing behaviour. Its rules are what reviews check: a test that fails
  without the fix, real inputs, unknown on a failed read, every sibling of a
  bug, the whole path.
- Before a feature, run `npm run check:upstream` and look at claude-mem's
  changes. Port upstream bug fixes, especially in routing and the gateway,
  which this project builds on Magpie's code.
- **Every release syncs upstream first.** Before cutting a version, bring
  [`engine/UPSTREAM`](engine/UPSTREAM) to Magpie's current `main`, merge the
  changes, and leave `npm run check:upstream` reporting "up to date". The
  release workflow checks the pin with `--exit-changed` and stops a build
  that is behind. Keep the rebrand, the icons, the default ports and this
  project's own features intact; see [`docs/UPSTREAM-SYNC.md`](docs/UPSTREAM-SYNC.md)
  for the mapping and the three-way merge procedure.
- Keep the default ports: gateway `17625`, web UI `17630`, shared server
  `17640`. `3425` is Magpie's own and must not be used. See
  [`docs/PORTS.md`](docs/PORTS.md).
- The version lives in `package.json`; release builds read it. Do not hand-edit
  generated icon/version resources — [`docs/RELEASING.md`](docs/RELEASING.md)
  and [`docs/BUILD-ICONS.md`](docs/BUILD-ICONS.md) own that path.
- A project without instructions gets one from AgentFerry's seed; this file is
  the repository's own, not a generated seed.

More detail: [`docs/ENGINE.md`](docs/ENGINE.md),
[`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md),
[`engine/docs/subsystems/README.md`](engine/docs/subsystems/README.md).
