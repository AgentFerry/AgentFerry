# Changelog

## 0.1.9 — 2026-12-25

### Changed

- **Synced the engine to upstream Magpie's current `main` again**: the pin
  moves from `7530d696` to `4bb6a2cc` (410 commits, 0.1.7603's build series; the last ten fix Claude usage reading at "When I ask", signed-out gateway 401s, plugin Discover rows, Workers AI model names, Cursor Private Inference's version row, a shared routing group staying answered, a plugin page reply cut after its first event, and closing the window giving back memory).
  Merged across the engine: the Claude usage/allowance series, masking CPU
  work, Cloudflare Workers AI (FLUX, Leonardo and embedding models), memory
  learning from Alma/Droid/Cline/DeepSeek Harness sessions, CLI terminal
  anti-injection, gateway key badges, billion-context, artifact commands
  ending with the app, Windows back-button styling, plugins added from a
  folder or file into sync, skill checks (hooks/MCP/SKILL.md command scans),
  gateway and provider plugins/accounts work, the split Droid/Cline/dsh/Alma
  transcript readers (with the fork's `At`/`Parent` and dsh streamed-reply
  handling kept), the GUI phone strip, site documentation pages and the new
  test guards. The AgentFerry brand, icons, default ports, plugin scope, fork
  features and `engine/UPSTREAM` pin are kept; `engine/site` stays trimmed to
  the fork's own page set.
- **Synced the engine to upstream Magpie's current `main`**: the pin moves
  from `baf6f86d` to `7530d696` (1310 commits, 0.1.7338's build series).
  Merged across the engine: the GUI shell and page work (adaptive sidebar,
  skydive's display and model picker, model testing across accounts,
  provider/plugin account plans, Settings' What's new opener in `whatsnew.js`,
  the release-notes failure page #661, `useForRow`/`trayActivityRow`), the
  gateway and provider series (`responses/compact`, relay deltas, account
  windows, Google's `gemini-decision-<n>` models, Ante, WorkBuddy sign-in
  renewal, a wait on the serving lock), the new `skydive`, `pii`,
  `videoread` and `skillscan` internals, `magpie doctor` (`agentferry doctor`),
  library/plugin updates (plugin hooks removed cleanly, packages' modes and
  warnings, Library's plugin lists naming agents), the artifact share-server
  setting (`share_site.json`), session readers (gemini, qwen, droid, cline,
  dsh, alma transcripts, transcript `cut`/`tail` paging), usage cost
  placeholders and redaction (masking passwords starting with `$`, `%`, `*`;
  emails and keys in `doctor` names and ids), and the test suite's network
  guard and config-write counts. The AgentFerry brand, icons, default ports,
  plugin scope, fork features (projects, ferries, archive, server link,
  timeline, marks, time-range search, GitHub-pointed library and update
  wording) and the `UPSTREAM` pin are kept. A second incremental pass brings
  the pin to `7530d696` (20 more commits: skydive diagnostic files, shared
  artifact visitor comments, the gateway saving what was sent when its
  listener fails, PII turn-scoped masking, per-provider refresh, S3/WebDAV
  User-Agent, Claude paste-cache cleanup and the sync docs pages).
- `plugin.MagpieCompatVersion` is now `0.1.7603`, the release the pin names;
  `engine/UPSTREAM`, `docs/UPSTREAM.md`, `docs/ENGINE.md` and `engine/README.md`
  name the new pin.
- The artifact share-server prompt follows this fork's semantics (blank turns
  sharing off; no hosted share site), and the stale upstream-pointed i18n
  entries are dropped from the GUI and Library word tables.

### Fixed

- **Tests brought in from upstream are adapted where the fork's semantics
  differ.** Gemini and the newer agents' transcripts have their own readers,
  so the Claude-format "said rows" tests use `claude-desktop`; Codex's picture
  answer is checked across its parts; the gateway session-row tests note the
  fork's `origin` field; and `site/docs-index.sums` is regenerated from the
  fork's own pages.
- **`update.ReleasePage` points at this fork's release repository**
  (`agentferry/agentferry/engine-releases`), as the fork's other update tests
  do, so the release-notes failure page's link resolves.

## 0.1.8 — 2026-12-16

### Changed

- **Synced the engine to upstream Magpie's current `main`** as every
  release does: the pin moves from `16a00bba` to `baf6f86d` (236 commits,
  0.1.6631's build series). Merged: the packed (Zstandard) chat page and its
  build step, the usage feed's stream of events and reported-call labels,
  gateway work on relay deltas, reasoning-only replies, model-refused
  handover, served-model checks, group request caps and a user's own provider
  route; the Kiro Crew and DeepTutor session readers, the agents on other
  computers, chat/page groups and Korean in the GUI; the provider, plugin,
  library, sessions and settings work of the series. The AgentFerry brand,
  icons, default ports, plugin scope and fork features (projects, ferries,
  archive, server link, timeline, marks and time-range search) are kept.
  The last ten commits add named Codex usage purposes, the Routing plugin's
  purpose catalog, a Library client entry, a local-model image reader with an
  on/off switch, gateway response-delta and spool work, Cursor's OS secret
  store sign-in, and the Update pill's release-notes ask before restart.
- `plugin.MagpieCompatVersion` is now `0.1.6631`, the release the pin names.

### Fixed

- **Release packaging makes the chat page's packed zip.** The incoming
  `chatpage_packed.go` embeds `chatpage/chat-demo.packed.zip`, which
  `build/chatpack` writes from the release's zip; `scripts/release.mjs`'s
  `assetsPack()` now runs it beside `assetpack` and `datapack`, as the
  Makefile's `assets-pack` does. Without it `-tags packedassets` failed
  `//go:embed` on every platform.
- **Tests brought in from upstream are adapted where the fork's semantics
  differ.** The hub entry is named `agentferry` (`magpie` upstream), so its
  sorted position beside `fs` and `index` changes; the fork's own first
  featured server has no icon URL, so `TestOffered` no longer asserts one;
  `rowSourceKey` is set to this build's key. The site's `docs-index.sums`
  is regenerated from the fork's own pages.

## 0.1.7 — 2026-12-15

### Changed

- **Synced the engine to upstream Magpie's current `main`** as every
  release does: the pin moves from `8e0b4906` to `16a00bba` (125 commits,
  0.1.6460's build series). The typed-session search, plugin privacy kind,
  Claude Code download switch, pooled quota windows, incremental memory
  cursors, bigint middleware, model releases told apart by the dates in
  their ids, Claude Code's subscription runs loading the tap, keeping its
  claude.ai sign-in while a key is asked, and their gateway, GUI and
  documentation work are merged; the AgentFerry brand, icons, default
  ports, plugin scope and fork features (timeline, marks and time-range
  search) are kept.

### Fixed

- **Claude Desktop's projects are scanned again on macOS.** Desktop's
  records can live in another data folder and store than the signed-in
  account's `config.json` names; the readers now scan every account folder
  holding `local_*.json`, take the folders the user picked from
  `userSelectedFolders` with their `folderMountNames`, and leave out the
  `outputs` / `host-cwd` sandboxes and `/private/var/empty` placeholder
  cwd. `ReadOfficial` reports those names, so project ferries and the
  Projects page agree with what Desktop lists.
- **The first-launch "Import configuration from Magpie" dialog is offered
  once again** when a Magpie folder is there but the install was not a
  brand-new one (`magpie-import-asked` is now the once-only mark).
- **Cursor's shared database no longer crashes a scan.** A separate
  `dbsMu` guards the open-store maps: a listing already holds `mu`, so
  reading the editor store from a concurrent health scan deadlocked or
  hit Go's fatal concurrent-map-write error.

## 0.1.6 — 2026-12-14

### Changed

- **Synced the engine to upstream Magpie's current `main`.** The pin moves
  from `3c3b3458` (0.1.6285) to `8e0b4906` (0.1.6460): the rerun/restart
  and batch-undo work, the Codex app-server project store, the wider agent,
  gateway, GUI and documentation changes, and the stage-array fix of
  #10159. Branding, the AgentFerry icons, the default ports and this
  fork's native-visibility ferry features are kept; the branded-pin
  three-way merge procedure is now written down in
  [`docs/UPSTREAM-SYNC.md`](docs/UPSTREAM-SYNC.md).
- **Every release syncs upstream first.** `AGENTS.md` states the rule and
  [`release.yml`](.github/workflows/release.yml) enforces it with an
  `upstream` job that stops a tag built from a stale pin.

### Fixed

- **The release workflow's Linux build can package again.**
  `scripts/release.mjs`'s `assetsPack()` now runs both `build/assetpack`
  and `build/datapack`: `-tags packedassets` embeds the gzipped JSON the
  latter writes beside its sources. Without them `//go:embed` failed the
  "Build and package" step, so no artifacts or v0.1.5 release were
  published. The generated files are gitignored; each build makes them.

### Known issues

- `npm run build` on macOS needs Xcode's `actool` for the app icon;
  the headless build and smoke check pass without it.
- The incoming engine update ships a set of red guard tests in
  `internal/gui` (accent tints, core script budget, route parity, icon
  sharpness and others) and `TestCodexAppEnsureFindsTheFolderWithItsPathFlavor`
  in `internal/projectfork`. These are red on the untouched upstream
  commit too; they are not introduced by this release's changes.

## 0.1.5 — 2026-12-14

### Added

- **A ferry says what the target agent's own lists confirmed.** Project
  ferries between Claude Code, Codex and Claude Desktop now read the
  lists those agents' UIs draw from independently of the files the ferry
  wrote itself. The six-step result reports `confirmed`, `partial` or
  `none`, and the Projects row's "From {agent}" badge carries the same
  answer with the session count.
- **Codex's own catalog and state database list a carried conversation.**
  A carry into Codex writes the thread's row into both, so it shows before
  anyone opens the rollout, records the rows for verification, and takes
  exactly those rows out again on Undo.
- **The switch dialog shows step progress** and a restart note for agents
  whose app reads its lists only as it starts.

### Changed

- Merged the upstream engine update: rerun/restart handling, batch
  tracking for Undo, truncated-carry verification, the Codex app-server
  project store, and the wider agent and gateway changes it carries.
  Conflicts with the native-visibility work were resolved so both sets
  of behavior are kept.

### Known issues

- `npm run build` on macOS needs Xcode's `actool` for the app icon;
  the headless build and smoke check pass without it.
- The incoming engine update ships a set of red guard tests in
  `internal/gui` (accent tints, core script budget, route parity, icon
  sharpness and others) and `TestCodexAppEnsureFindsTheFolderWithItsPathFlavor`
  in `internal/projectfork`. These are red on the untouched upstream
  commit too; they are not introduced by this release's changes.

## 0.1.4 — 2026-12-11

### Fixed

- **macOS packages carry the current mark.** macOS 26 draws an app's icon from
  `Assets.car`, and the compiled file checked into the tree had fallen behind
  the `.icns`. Every macOS build (`npm run build`, `make app`,
  `node scripts/release.mjs --macos`) now recompiles `Assets.car` from
  `AppIcon.icon` with `actool`, so a release cannot ship the previous icon.
- **The README and the site explain the macOS "damaged" prompt.** Release
  builds are unsigned and not notarized, so Gatekeeper quarantines the app and
  reports it as damaged. Both give the one-time fix:
  `xattr -dr com.apple.quarantine /Applications/AgentFerry.app`.
- **Windows shows progress while a download installs itself.** After the folder
  dialog, the app copied the whole exe into the user's programs folder and
  started the installed copy with no window at all, so it looked gone for a
  while. A task dialog with an indeterminate progress bar now says
  "Installing agentferry…" and then "Starting agentferry…" until the window
  opens.

### Changed

- **A push to `main` does not publish.** Releases are a `v*` tag or a manual
  run of the release workflow. `main` no longer creates a version tag or
  refreshes a rolling prerelease.
- **One client stack, the same as Magpie.** The desktop app is now the Go/Wails
  engine itself — one binary with a window, a tray icon, a TUI, a web UI and a
  CLI — in place of the Electron shell and the Node dashboard. It is built with
  `npm run build` (or `cd engine && make build`), packaged by
  `node scripts/release.mjs`, and the Docker image is the same program built
  headless (`nogui`). Provider accounts, routing, privacy masking, the Library,
  memory, sync and the session library all live in the same process and share
  one settings file.
- The whole UI uses the light mint / deep teal palette in both themes, matching
  the swallow mark.
- **Default ports that don't collide.** The gateway, the web UI and the
  dedicated server now default to **17625**, **17630** and **17640**, in place
  of `3425`, `3430` and `3440`. `3425` is Magpie's own default — the engine
  inherited it as a fork — and the old block also fell inside Windows' dynamic
  exclusion ranges on some machines. The new block is outside Linux's and
  Windows' ephemeral ranges and is not a port Ollama, LM Studio, common dev
  servers or databases take. The policy and every place a change has to be
  made: [docs/PORTS.md](docs/PORTS.md).
- **Every platform's builds carry their icon.** Windows exes link in the icon
  group, DPI-aware manifest and version with `go-winres` from
  `build/windows/winres.json` before `go build` — the desktop app, the headless
  app, the CLI (including cross-built releases), the console launcher and the
  server. macOS builds produce `AgentFerry.app` with `Info.plist`,
  `agentferry.icns` and `Assets.car`, since macOS reads the icon from the
  bundle. Linux ELF binaries have nowhere to carry one, so the build and the
  release tarball ship `agentferry.desktop` and `agentferry.png` beside the
  binary. Detail: [docs/BUILD-ICONS.md](docs/BUILD-ICONS.md).
- **The engine is level with upstream Magpie again.** The vendored engine now
  carries everything upstream `yetone/magpie` changed between
  `b751729b` (the old pin) and `d818f697` — 126 commits across providers,
  routing, the gateway, sessions, the CLI, the plugin host and the GUI,
  including new providers, Orca chat titles and a long list of provider and
  GUI fixes. [`engine/UPSTREAM`](engine/UPSTREAM) names the new pin.
- **The plugin ecosystem works again.** The rebrand had renamed identifiers
  that belong to Magpie's real, published ecosystem rather than to this
  product: the market's `registry.json` URL, the `@magpie-community/` npm
  scope, the `magpie` key of `package.json` (`magpie.middleware`,
  `magpie.page`, `magpie.icon`, …), the `magpie-page` keyword and the
  `magpie-plugin` GitHub topic. None of the rebranded ones existed, so the
  market fell back to its 17 built-in entries and every one of them read
  **Coming soon**: no plugin could be installed, and no Magpie plugin's
  page, middleware or agent was recognized. Those identifiers are the
  published ones again, so Discover lists the community's plugins and the
  agents' auth plugins install as they do in Magpie; the product name stays
  AgentFerry everywhere else. Plugin pages also answer to the `magpie.*`
  bridge name they were published with (beside `agentferry.*`), and
  `engines.magpie` is judged against `plugin.MagpieCompatVersion` (the Magpie
  release this engine is level with, 0.1.6127), since Magpie's 0.1.<build>
  version series is unrelated to AgentFerry's own release numbers.

### Added

- **A project can be switched to another agent.** Each Projects row has
  **Switch agent**: a preview lists what would move into the files the target
  agent reads there — project instructions (appended in an agentferry block,
  the file's own text kept), skills, subagents and MCP servers — and what
  can't be carried yet (a model/provider choice, agent-specific ignore rules,
  hooks, a form agentferry can't read), so nothing is dropped silently. The
  folder stays where it is, so both agents work in one checkout; the newest
  conversation can continue as a new session of the target's, and the preview
  says how many others stay behind. If the project has no instructions file,
  a short memory seed is made first. Every changed file is copied to
  `.agentferry/backup/` and a switch is recorded under `.agentferry/forks/`;
  **Undo** restores the files, removes what was copied and deletes the carried
  session. The source agent's files are only read (`/api/projects/switch`).
- **Projects first, across agents.** The window now opens on **Projects**:
  every folder the agents on this computer worked in, the agents that ran in
  each (Claude Code, Codex, OpenCode, Grok Build, Pi, omp, DeepSeek Harness,
  …) and its newest conversations. A project unfolds to its recent sessions,
  each opening the Sessions page on it, and its newest conversation can be
  carried into another agent there — a new session of that agent's, listed in
  Sessions (`/api/projects`). Projects can be read one agent at a time: a chip
  for every agent that worked here narrows the list to its projects, its own
  session counts and its own newest sessions, while All agents keeps the
  cross-agent view. Sessions, the second page, groups each agent's sessions by
  the project folder they ran in, and a session's details name its folder.
  Agents is the third page; Providers, Routing and Gateway follow. The list is
  the same scan the Sessions page reads, folders apps and the system made left
  out.
- **Server administration, audit and version negotiation.** A deployment can
  name its first administrator (`AGENTFERRY_ADMIN_USER` /
  `AGENTFERRY_ADMIN_PASSWORD`, ignored once an administrator exists); that
  account lists, creates, resets, disables and promotes accounts at
  `/v2/admin`, and every admin read or change is written to `audit_events`
  (`GET /v2/admin/accounts/{id}/audit`). `GET /v2/info` answers the server's version,
  protocol 2, its features, `min_client_version` and whether registration is
  on. A client older than the floor is refused writes with 426; repeated
  failed logins are locked out for a while; a database newer than the binary
  refuses to start instead of being read half-knowingly. `server/.env.example`
  and `server/docker-compose.yml` carry the administrator and version
  variables.
- **Clients say who they are.** `serverlink` sends `X-AgentFerry-Client` (the
  build's version) on every call, and `serverlink.InfoOf` reads `/v2/info` so
  the app can show the server's release before signing in. A push also scrubs
  the session's folder and project name, not only its words.
- **Gemini CLI's sessions are listed.** They were found and their usage
  counted, but the Sessions page never showed them. Both of its file forms
  (the rewritten `session-*.json` snapshot and the append-only `.jsonl`) are
  now read — title, folder where Gemini names it, prompts, replies, tokens,
  tools — and their conversations open and can be pushed
  (`internal/sessions/gemini.go`).
- **Session-store locations, confirmed by priority.** Every agent whose
  sessions AgentFerry reads now resolves its store in a fixed order — the folder
  the user named for it, else the agent's own configuration (its env variable,
  then the platform default, plus every extra account or profile home) — and the
  Sessions page's **Storage** dialog shows, per agent, the folders in effect,
  why each was chosen (set here, `$VAR`, another account, also read, default)
  and whether it exists. A store that moved, a second account, or a build that
  ignores its usual home can be pointed at by hand: the dialog adds or replaces
  folders, "Use the folders it finds" restores the agent's own resolution, and
  the setting is kept in `settings.json`'s `sessionStores` (GET/POST
  `/api/session-stores`). It covers Claude Code, Codex, DeepSeek Harness,
  OpenCode, Pi, omp, Kimi, Grok, Hermes, ZCode, Cursor, Raft, Cindy, Step Code,
  Cline, Qoder, WorkBuddy, CodeBuddy, Droid, Alma, OpenMausBot, CatPaw, Dim,
  LiveAgent, MiniMax Code, agy and Devin.
- **A server of its own, and a Server page in every client.** `server/` is a
  separate Go module and deployment — Postgres with pgvector, SQL migrations
  applied by the binary, Argon2id password hashes, SHA-256 device tokens — that
  gives every computer of one **server account** (not any agent's sign-in) a
  place to push its projects and conversations. The client's new **Server**
  page connects to it, lists the account's devices and everything they pushed,
  reads a conversation whole, saves it, and shares chosen projects or
  conversations to chosen devices; the receivers find them under **Inbox**,
  save them to `<config>/agentferry/server-pulls/`, and mark them done. The
  server's library holds skills, MCP servers, prompts and knowledge items for
  every connected computer. Pushes send only what changed since the last one
  (hashes kept in `server-link.json`, 0600) and are scrubbed of keys, tokens
  and passwords first. `docker compose up -d` in `server/` keeps all state
  under `server/data/` (`postgres/`, `files/`) and publishes only the API's
  port (17640); registration can be turned off once the first account exists.
  Guide: [server/README.md](server/README.md).
- **A knowledge base the server writes and searches.** `POST /v2/knowledge/ingest`
  splits conversations, documents and notes into overlapping chunks and keeps
  them per account, deduplicated by content hash; `GET /v2/knowledge/search`
  finds them by vector when an OpenAI-compatible embedding endpoint is
  configured (`AGENTFERRY_EMBEDDING_*`) and by full-text and substring match
  when it is not. `POST /v2/knowledge/extract` lets the deployment's model
  write a document from selected conversations (`AGENTFERRY_LLM_*`). The
  client's Library tab searches the base, and every conversation's
  **Knowledge** action keeps it as it is or generates a draft.
- **Deployments that upgrade, back up and sit behind TLS.** `server/`
  `docker-compose.yml` has profiles: `core` (Postgres and the server),
  `standard` (plus the backup sidecar) and `full` (plus Caddy, TLS before
  internet exposure); images are pinned, `migrate` runs the schema one-shot,
  and `scripts/backup.sh` / `restore.sh` keep and restore a snapshot. CI runs
  the server tests against pgvector and replays golden pushes from a protocol
  1 and a protocol 2 client.
- **Projects identified by their git origin.** Two checkouts of one repository
  are one project on the Projects page: the project's key is its normalized
  `origin` remote when it has one (credentials, ports and `.git` stripped),
  the folder otherwise, and the remote is shown beside the path. Claude
  Desktop's Cowork sessions are discovered at any depth near its data folder
  instead of one fixed three-level glob, and Gemini's folder is marked with
  where it came from (`cwd_from`), including when it was only a hash. MiniMax
  Code's sessions (a folder per session under `v2/sessions/…`) are listed and
  open like every other agent's.
- **Incremental sync, deletions and compression.** A push sends only changed
  conversations; one that only grew goes as a continuation (`base_hash` +
  `parts_from`) the server appends, and a continuation of a version the server
  doesn't hold comes back in `stale` for the client to resend whole. Deleting a
  conversation or project tells the server through `removed`, which drops its
  copy and records a **tombstone** (`GET /v2/sync/tombstones`) for the
  account's other computers. Request bodies may be sent with
  `Content-Encoding: zstd`. Both are features: a server or client that didn't
  negotiate `delta` or `zstd` is never sent either. The migration runner takes
  a Postgres advisory lock, so two servers starting at once can't race the
  same migration.
- **A conversation taken from a server carries on here.** The Server page's
  session view has **Carry into an agent**: the conversation is written into
  Claude Code, Codex, Grok Build, Pi or oh-my-pi's own store on this computer
  as a new session of that agent, in the folder it ran in, and opens from the
  agent's history (`sessions.CarryArchive`, the same converter the Sessions
  page's carry uses). Saving the JSON under `server-pulls/` stays available.
- **Conversation archive on a self-hosted server.** Desktops push the sessions
  of their agents to another AgentFerry (a Remote agentferry provider) with
  `agentferry archive push`, and read back what the user's other computers
  pushed with `agentferry archive list|pull|users|rm`. The server keeps one
  folder per gateway-key user, one per agent inside it, and one JSON file per
  conversation under `<config>/agentferry/archive/<user>/<agent>/<id>.json`;
  pushes are
  content-hashed (a conversation already held is not written again), read only
  for agents allowed in Settings › Sessions, and scrubbed of API keys, tokens
  and passwords unless `--no-redact`. The server answers the archive at
  `/v1/agentferry/archive` on the gateway port with the gateway key, and reads
  every user's folder when asked from the server itself. The Library (skills,
  prompts, MCP servers) continues to flow from the server to the desktops
  through the same Remote agentferry provider — extraction of archived
  conversations into the server's Library is the next step.
- **Importing a Magpie installation.** `agentferry import magpie` (and
  **Settings › Sync › From Magpie** in the app) brings a Magpie config folder
  into AgentFerry's: providers, gateway keys, settings, the Library
  (instructions, MCP servers, skills), memory, MCP sign-ins, sync setup and
  the app sign-ins. It finds `~/.config/magpie` by itself, previews with
  `--dry-run`, and merges: entries AgentFerry doesn't have are added (by id
  for providers and keys, by key for settings), AgentFerry's own stay.
  `--replace` copies Magpie's file over where both have one, keeping the old
  file under `import-backup-<time>/`. The plugin list and its files are
  opt-in (`--plugins`). Caches, usage history, per-computer ids and
  downloaded plugin code are never imported; the source is read only.
- **A Docker stack whose data is visible.** `docker-compose.yml` keeps
  everything under `data/` beside it (`config/`, `home/`, `cache/`,
  `xdg-data/`, `state/`, and the databases' own folders), publishes only
  the app's two ports, and offers PostgreSQL/pgvector (`--profile
  knowledge`) or Qdrant (`--profile qdrant`) for the coming knowledge base.
  `.env.example` holds the settings. [docs/KNOWLEDGE-BASE.md](docs/KNOWLEDGE-BASE.md)
  records the storage comparison and the extraction plan.
- Experimental project memory layer:
  - `~/.agentferry/memory.jsonl` record store with `brief`, `decision`,
    `convention`, `preference`, `gotcha`, `task`, `reference` and `imported` kinds.
  - Deterministic project briefs (original request, files touched, open threads,
    last assistant note) with supersession history.
  - Managed-block sync into `CLAUDE.md`, `AGENTS.md`, `GEMINI.md` or a generic
    `AGENTFERRY.md`, preserving user text and line endings.
  - Cross-agent memory import (for example Codex `AGENTS.md` → Claude Code `CLAUDE.md`).
  - `agentferry sync` for the latest session + memory in one step.
  - `agentferry memory list | search | add | forget | sync`.
  - `agentferry memory engine sync | push | pull` mirrors records with the
    bundled engine's Markdown memory store. Pushed records carry `af:` tags;
    pulled engine memories become `engine:<id>` imports. `memory sync` bridges
    the current project before rendering the managed block.
- Shared library over HTTP: `agentferry serve --host 0.0.0.0 --token …` exposes
  token-protected `/api/hub/*` endpoints, and `agentferry hub push | list | pull
  | memory` moves sessions and memory between machines. Pulls write through the
  normal Claude Code/Codex native writers (or the handoff packet), so a session
  started on one computer continues on another. The dashboard accepts
  `?token=` and stores it for API calls.
- Hub as a tooling distribution center: `agentferry hub library push | list |
  pull | delete` publishes and retrieves private skill, MCP and instruction
  bundles (relative paths only, 1 MB per file, 16 MB per bundle). The server
  never executes a bundle; pulling writes into the folder the client chooses.
  `agentferry hub clients` lists the desktops seen since the server started.
- Hub pairing and device roles: `agentferry hub pair | unpair | devices`
  requests access with a one-time secret, the owner approves with
  `hub devices approve <id>`, and the desktop stores its own token at
  `~/.agentferry/hub/device.json` (0600). Device tokens are hashed at rest,
  cannot manage devices, and can be revoked. Pairing is rate limited and
  nothing syncs before approval.
- Server-side distillation: `agentferry hub distill` turns selected archived
  conversations into a `knowledge` page or `skill` bundle and publishes it to
  the library for every paired desktop. The deterministic extractor needs no
  model; an optional OpenAI-compatible endpoint
  (`AGENTFERRY_DISTILL_MODEL/URL/KEY`, defaulting to the bundled gateway)
  gives a richer write-up and falls back cleanly on failure.
- Stability around long, large-context sessions (upstream Magpie still has
  open crash reports): Electron now restarts an unexpectedly exited engine
  with backoff and reopens the gateway, records exit code/signal/uptime and
  the last output lines in `engine-crash.log`, logs main-process/renderer
  crashes to `main-crash.log`, reloads a crashed window once, and sets a
  `GOMEMLIMIT` soft heap limit (60% of RAM, 1–6 GiB) unless one is
  configured. The Docker entrypoint supervises the engine with backoff up to
  five minutes and keeps retrying, and derives `GOMEMLIMIT` from the
  container's cgroup limit. See `docs/ENGINE.md`.
- Docker deployment: multi-stage `Dockerfile` (Node + headless Go engine),
  non-root UID 10001, `tini`, `/data` volume, healthcheck, token generated on
  first boot, and `docker-compose.yml`. Ships to GHCR as multi-arch
  (`linux/amd64`, `linux/arm64`) images for NAS and server hosts.
- `docs/DOCKER.md` covering quick start, ports, volumes, client commands,
  reverse proxy/TLS, NAS permissions, updates and security.
- GitHub Actions release workflow: builds Windows NSIS, macOS x64/arm64
  dmg/zip and Linux AppImage/deb on every push to `main` (rolling
  `main-latest` prerelease) and on `v*` tags (versioned release), writes
  `SHA256SUMS.txt`, and builds the multi-arch Docker image. Signing and
  notarization are wired to optional repository secrets.
- Bundled gateway engine (`engine/`): a rebranded, local-only, headless fork of
  Magpie (MIT). Electron starts it on loopback and opens its web UI from the
  Gateway menu. It brings providers, subscriptions/accounts, routing groups,
  privacy masking, plugins, usage/cost, Library, artifacts, memory and sync.
  Telemetry and the hosted partner list are off. Artifact, library and group
  sharing are off unless `AGENTFERRY_SHARE_SITE` names a compatible
  self-hosted server; the icon proxy is used only when `AGENTFERRY_ICON_PROXY`
  is set. Plugin discovery reads public GitHub community data; there is no
  AgentFerry-hosted market. Auto-update is not wired. See
  `docs/ENGINE.md`.
- `npm run build:engine` and `npm run smoke:engine`, plus engine CI/release
  steps and `extraResources` packaging.
- `agentferry gateway …` / `agentferry engine …` pass-through to the bundled
  engine CLI, so providers, accounts, routing, usage, library, artifacts,
  `serve`, `web` and `tui` are available from the main command.
- The engine CLI gained `agentferry memory list | search | save | update | forget
  [--json]`, the bridge's write-through interface.
- Open-source templates and docs: issue/PR templates, Code of Conduct,
  `docs/MEMORY.md`, `docs/ENGINE.md`, `docs/RELEASING.md`.

### Fixed

- **One NUL byte no longer fails a whole push.** A transcript can carry
  `\u0000` (some tools write it), which Postgres's `jsonb` refuses with
  SQLSTATE 22P05 — and because a push is one transaction, every conversation
  in the batch was lost. The client drops NULs from what it sends, and the
  server scrubs them from any payload it stores, escape-aware so ordinary
  backslash text is untouched (`server/internal/store`).
- **Claude Desktop's sessions are found on every build.** Cowork keeps each
  session's Claude Code folder under `local-agent-mode-sessions/<account>/<org>/`,
  but some Desktop builds name that folder `local_<id>` and others just `<id>`
  (the metadata beside it is `local_<id>.json`). The reader asked for `local_*`
  only, so on the second kind no Desktop session was listed at all and the
  Sessions and Projects pages offered no Claude Desktop agent to pick. Both
  layouts are read now (`internal/sessions/calls.go`, `traces.go`).
- The engine memory bridge now passes the caller's environment to the engine
  process, so a test or an alternate home reads the engine config folder that
  belongs to it instead of the developer's real `~/.config/agentferry`.
- The CLI no longer fails to start on Node builds without
  `node:zlib` zstd exports; the API is probed at runtime and `fzstd` remains the
  primary decoder.
- README project-layout and test-count text now matches the repository.

### Changed

- The dashboard and desktop windows now use **A · 薄荷白**: a paper-white surface
  with pine accents and mint tints, and a deep-teal dark mode that follows the
  system appearance. The swallow app mark, platform icons, tray art and web
  favicons were regenerated in matching light-mint and deep-teal variants.
- Expanded `.gitignore` for local agent data, secrets, editor files, coverage
  and packaged installer artifacts.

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
