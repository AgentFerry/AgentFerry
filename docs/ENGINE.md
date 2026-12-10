# The engine

AgentFerry **is** the engine: a single Go program that lives in [`engine/`](../engine/README.md), a vendored and rebranded fork of [Magpie](https://github.com/yetone/magpie). The window, the tray, the terminal UI, the web UI and the CLI are five surfaces of that one binary. There is no Electron shell, no Node dashboard and no sidecar.

## Upstream and license

`engine/` is pinned at Magpie commit `b751729b6a63ea554c3f5b482534f819b73fe379` (2026-12-10), recorded with the daily upstream check in [`engine/UPSTREAM`](../engine/UPSTREAM) and [UPSTREAM.md](UPSTREAM.md). Magpie is MIT-licensed. Its copyright and permission notice are kept in [`engine/LICENSE`](../engine/LICENSE); every third-party notice it carries is kept in [`engine/THIRD_PARTY_NOTICES`](../engine/THIRD_PARTY_NOTICES). Both must ship with every binary build. AgentFerry is not affiliated with the upstream project.

## What is in it

| Area | What it does |
| --- | --- |
| Sessions | Read, search, show, relocate, purge and carry sessions across ~30 agents |
| Conversation archive | Desktops push their sessions to a self-hosted server, one folder per user and agent; the same account's other computers read them back |
| Memory | Durable records, digest into instructions, MCP server, sync, prune |
| Library | Instructions, MCP servers, skills, subagents, MCP router, skill router |
| Gateway | OpenAI Chat Completions and Responses, Anthropic Messages, Gemini; streaming, tools, reasoning, images |
| Providers | Presets, custom endpoints, model catalog, pricing, context, efforts, fallbacks |
| Subscriptions and accounts | Multiple Claude/ChatGPT/Gemini/Antigravity/Copilot accounts, quotas, switching |
| Agent wiring | Rewrites each agent's settings while preserving comments and order; profiles, drift, disconnect, WSL twins |
| Routing groups | `smart`, `order`, `rotate`, `usage`, `pace`, `weight`, `free`, `fast`, `cheap`, `drain`, `expiring`, `fit`, and nesting |
| Privacy masking | Rule-based and optional local PII model, reversible placeholders, fail-closed |
| Plugins | Bun runtime, provider plugins, gateway middleware, plugin tools and pages |
| Usage and cost | Tokens, cache, reasoning, official pricing, quota windows, bills, OTLP export |
| Artifacts | Sandboxed pages, storage, assets, model sampling, comments |
| Sync and backup | WebDAV, S3, Azure Blob, private GitHub repository; sealed backup and restore |
| Network | LAN keys and budgets, TLS, allowlists, reverse proxy, Docker |
| Auto-update | Not wired to AgentFerry releases yet; update from GitHub Releases |

The engine's own documentation — the most detailed reference for its behaviour — is in [`engine/docs/`](../engine/docs/).

## Build and run

```sh
npm run build          # desktop app -> engine/bin/agentferry
npm start              # open it
npm run build:headless # nogui build, no cgo: servers, Docker, CI
```

The desktop build uses Wails with tags `production,grpcnotrace`; on Linux it adds `gtk3` and needs GTK 3 and WebKitGTK 4.1. The headless build uses `nogui grpcnotrace` with `CGO_ENABLED=0` and cross-compiles anywhere. Go 1.26.8+ is required; `GOTOOLCHAIN=auto` fetches it when missing.

Run the built app directly:

```sh
engine/bin/agentferry                 # the window
engine/bin/agentferry tui             # the terminal UI
engine/bin/agentferry web             # the same pages in a browser
engine/bin/agentferry serve --web=127.0.0.1:8080
engine/bin/agentferry --help
```

The engine keeps its files in `~/.config/agentferry` (cache under `%LOCALAPPDATA%\agentferry` on Windows). A `.portable` file beside the binary makes it portable.

## Branding and hosted services

The vendored fork was renamed mechanically:

- Go module: `github.com/agentferry/agentferry/engine`
- CLI and product strings: `agentferry` / `AgentFerry`
- Environment variables: `AGENTFERRY_*`
- Data/config/asset names, embedded SVGs, icons and screenshots

What cannot be renamed mechanically is vendor infrastructure. AgentFerry does not operate Magpie's hosted services, so:

- **Telemetry** is off. `internal/stats` sends only when a test explicitly names `AGENTFERRY_STATS_HOST`.
- **Partner list** is off. `internal/provider/partners.go` defaults to `off` and never fetches a hosted list.
- **Artifact sharing, library sharing, group sharing and import links** are local-only. Plugin discovery reads public GitHub community data rather than a hosted AgentFerry market; the update feed points at this repository's releases. `ShareSite`, `libshare.Site` and `groupshare.Site` are empty unless `AGENTFERRY_SHARE_SITE` points at a compatible self-hosted server, so a share action says “sharing is off here” instead of calling a vendor. `iconproxy` fetches an icon from its own host unless `AGENTFERRY_ICON_PROXY` is set.
- **Auto-update** is not supported in this release; users update from GitHub Releases.

If AgentFerry later operates a share/import/market/update service, point the corresponding environment variable at it (`AGENTFERRY_SHARE_SITE`, `AGENTFERRY_PARTNERS`, `AGENTFERRY_PLUGIN_MARKET`, `AGENTFERRY_UPDATE_FEED`) rather than reintroducing vendor URLs in code.

## Release

- CI builds the headless app on Linux, the desktop app on Windows and macOS, and smoke-tests the web surface.
- `node scripts/release.mjs --windows|--macos|--linux` packages the app: Windows `.exe` (amd64 and arm64), a macOS `.app` zip, a Linux `.tar.gz`.
- The Docker image is the headless app serving the web UI on `17630` and the gateway on `17625`.
- `engine/bin/` is ignored; no binary is committed.

## Long sessions and memory pressure

Upstream Magpie has open reports of the process ending during long, high-concurrency sessions rather than returning an error ([yetone/magpie#3341] and others). The pinned engine carries upstream's body limits, memory budget, cache bounds and leak fixes, but the reports are open. If you run large contexts, keep an eye on memory and set `GOMEMLIMIT` (the container image does not guess one) so the collector runs earlier instead of the OS killing the process. Compacting affected sessions, or streaming fewer large-context agents at once, lowers the pressure.

[yetone/magpie#3341]: https://github.com/yetone/magpie/issues/3341
