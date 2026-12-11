# AgentFerry

**A local-first library for every coding-agent conversation on your machine — and a loss-aware ferry between them.**

AgentFerry reads the session stores that Claude Code, Codex, Cursor, Gemini CLI, OpenCode, Kimi, Grok and the rest already leave on disk. It gives you one searchable library, then lets you **copy** a conversation into another agent while the original stays exactly where it was — with a continuity report that says, before anything is written, what will be kept, what will change, and what will be left behind.

It also carries **project memory**, not only transcripts, and (because it is built on the engine below) manages the models your agents use, their providers, budgets and accounts.

![AgentFerry](docs/screenshot.png)

## One app, one binary

AgentFerry is a single Go program with a Wails window — the same stack, and the same upstream engine, as [Magpie](https://github.com/yetone/magpie). There is no Electron, no bundled browser and no separate daemon:

- **window** — `agentferry`, the desktop app
- **tray** — `agentferry tray`, living in the menu bar / notification area
- **terminal** — `agentferry tui`, the whole app in a terminal
- **browser** — `agentferry web`, the same pages over loopback, or on a NAS over TLS
- **CLI** — every action the pages take, scriptable

All of them share one program, one settings file and one gateway.

## Download and run

Every `v*` tag and every push to `main` builds and publishes on [Releases](https://github.com/agentferry/agentferry/releases):

- Windows: `agentferry-windows-amd64.exe` / `agentferry-windows-arm64.exe`
- macOS: `agentferry-macos-arm64.zip` / `agentferry-macos-amd64.zip` (an `.app` bundle)
- Linux: `agentferry-linux-amd64.tar.gz` (GTK 3 and WebKitGTK 4.1)
- Docker: `ghcr.io/agentferry/agentferry:latest` for `linux/amd64` and `linux/arm64`
- Server Docker: `ghcr.io/agentferry/agentferry-server:latest` for `linux/amd64` and `linux/arm64` (the shared server in [`server/`](server/))

`main-latest` is a rolling prerelease rebuilt from the latest commit; version tags are stable. `SHA256SUMS.txt` is attached to every release. Release builds are unsigned, so Windows SmartScreen or macOS Gatekeeper may ask you to confirm — build from source if you prefer.

### macOS: “AgentFerry is damaged and can’t be opened”

The macOS builds are not signed with an Apple Developer ID and are not notarized, so Gatekeeper quarantines the download and may report the app as damaged. The zip is intact: the message means macOS refused to open an unsigned app, not that the file is corrupt.

After unzipping and moving **AgentFerry.app** to Applications, clear the quarantine flag once:

```sh
xattr -dr com.apple.quarantine /Applications/AgentFerry.app
```

Then open the app normally. Right-click → Open handles an “unidentified developer” prompt, but not the “damaged” one. To rule out a bad download first, run `shasum -a 256 agentferry-macos-arm64.zip` (or `agentferry-macos-amd64.zip`) and compare it with `SHA256SUMS.txt` from the same release. Signing and notarizing removes this step; see [docs/RELEASING.md](docs/RELEASING.md#code-signing).

### Docker / NAS — the app

```sh
mkdir -p data/config data/home data/cache data/xdg-data data/state
sudo chown -R 65532:65532 data     # Linux only
cp .env.example .env                # set TZ (and a web key if you like)
docker compose up -d
```

Open `http://<server>:17630/` for the web UI and use `http://<server>:17625/` as the model gateway. Everything the app writes lives in `data/` beside `docker-compose.yml`, one folder per thing, so a backup is that folder. Desktops push their sessions to the server's conversation archive with `agentferry archive push` and read the other machines' with `agentferry archive list|pull`; the server's Library (skills, prompts, MCP servers) is shared back through a Remote agentferry provider. PostgreSQL/pgvector and Qdrant are in the same file behind `--profile knowledge` / `--profile qdrant` for the coming knowledge base. Full guide: [docs/DOCKER.md](docs/DOCKER.md). Why the ports are `17625`/`17630` and how to change them: [docs/PORTS.md](docs/PORTS.md).

### Deploy the shared server (NAS or VPS)

Use this when several computers share one account: devices, an inbox, and projects or conversations handed from one computer to another. The service is [`server/`](server/README.md) — two containers (the server and PostgreSQL with pgvector), one published port (`17640`), and all state under `data/` beside the compose file.

It runs on any 64-bit Linux host with Docker Compose v2: a Synology or QNAP NAS with Container Manager, Unraid, or a small VPS. About 1 GB of RAM is enough.

1. **Get the deployment files.** The source archive on the [release page](https://github.com/agentferry/agentferry/releases) contains them, or clone the tag:

   ```sh
   git clone --depth 1 --branch v0.1.3 https://github.com/AgentFerry/AgentFerry.git
   cd AgentFerry/server
   ```

2. **Configure.** Copy `.env.example` and change at least the database password and the first administrator:

   ```sh
   cp .env.example .env
   mkdir -p data/postgres data/files
   sudo chown -R 10001:10001 data/files   # the server container runs as uid 10001
   ```

   In `.env`: set `POSTGRES_PASSWORD` to a long random password, `AGENTFERRY_ADMIN_USER` / `AGENTFERRY_ADMIN_PASSWORD` to the first administrator's, and `AGENTFERRY_VERSION` to the release you deploy (`0.1.3`). `.env` stays on the host and is ignored by git.

3. **Start it.** This pulls `ghcr.io/agentferry/agentferry-server:v0.1.3` (linux/amd64 and linux/arm64) and `pgvector/pgvector`, applies the schema, and creates the first administrator:

   ```sh
   docker compose pull
   docker compose up -d
   docker compose ps        # postgres and server should be healthy / running
   ```

4. **Sign in from a client.** In AgentFerry open **Server**, enter `http://<nas-address>:17640`, the administrator and its password. Registration is off by default: the administrator creates the other accounts from that page. On a NAS firewall, allow `17640` only on your LAN.

5. **Expose it on the internet (optional).** Point a DNS name at the host and use the `full` profile: Caddy obtains and renews a Let's Encrypt certificate, and the plain port stays on loopback. In `.env`:

   ```sh
   AGENTFERRY_DOMAIN=ferry.example.com
   AGENTFERRY_SERVER_BIND=127.0.0.1
   ```

   ```sh
   docker compose --profile full up -d
   ```

   The client address is then `https://ferry.example.com` (no port); ports 80 and 443 must reach the host for the certificate.

6. **Back up and upgrade.** `docker compose --profile standard up -d` adds a sidecar writing database dumps and file archives to `./backups` daily. Upgrade with:

   ```sh
   docker compose pull
   docker compose run --rm migrate
   docker compose up -d
   ```

The server has no telemetry and no hosted dependency. Nothing leaves the host except text a signed-in user explicitly sends to an embedding or model endpoint they configured. Backups and restore, the API, and profiles are documented in [`server/README.md`](server/README.md).

## What it does

**Projects.** The window opens on the folders the agents on this computer worked in — every agent's together — with the agents that ran in each and its newest conversations. A project unfolds to its recent sessions, and its newest conversation can be carried into another agent from there.

**Sessions.** One library across every agent on the machine: titles, projects, tools, tokens, cost, and full-text search. Source stores are opened read-only, and each agent's store location is resolved from a setting, its own configuration, or the platform default — the Sessions page's Storage dialog shows which, and a moved store can be pointed at by hand. What the scan learned from claude-mem, and what it left: [docs/RESEARCH-CLAUDE-MEM.md](docs/RESEARCH-CLAUDE-MEM.md).

**Ferry a conversation.** Pick a session, choose the target agent, read the continuity report, then write. Native writers create a new session with a new ID and a parent link; nothing edits or deletes the original. When a native writer is not possible the ferry falls back to an explicit handoff packet.

![Continue in another agent](docs/screenshot-ferry.png)

**Memory.** Durable project facts, decisions and conventions, kept separately from transcripts and written into the target's own memory file in a managed block. See [engine/docs/subsystems/memory.md](engine/docs/subsystems/memory.md).

**Library.** Instructions, MCP servers and skills written into every agent from one place, with one MCP router endpoint in front of them.

**Archive.** A server you run yourself keeps the conversations every computer pushes to it — one folder per user, one per agent — and gives them back to the user's other machines (`agentferry archive push|list|pull`). Private, keyed, and never published.

**Server.** For several computers, [`server/`](server/README.md) is a service of its own (a separate Go module on Postgres with pgvector). Every computer signs in to one **server account** — not any agent's — and pushes its projects and conversations there; the client's **Server** page then lists the account's devices and everything they pushed, reads a conversation whole, saves it, and hands chosen projects or conversations to chosen computers, which find them under **Inbox**. The server's library holds skills, MCP servers, prompts and knowledge documents for every connected computer. Its `docker compose up -d` keeps all state under `server/data/` and publishes only the API's port (17640).

**Gateway.** One endpoint and one picker for every agent's model: providers and their keys, routing groups, subscription accounts and their quotas, budgets and usage history. See [engine/docs/subsystems/gateway-routing.md](engine/docs/subsystems/gateway-routing.md).

**Artifacts.** Pages an agent publishes, kept locally and served by AgentFerry.

## Build from source

Go 1.26.8 or newer, and Node 22 for the small build scripts.

```sh
npm run build          # engine/bin/agentferry — the desktop app for this machine
npm start              # open it
npm run build:headless # no window, no cgo: servers, Docker, CI
```

On Windows and macOS the desktop build is pure Go. On Linux it links GTK 3 and WebKitGTK 4.1, so install `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` first. `cd engine && make dev` serves the UI from disk with live reload.

Release packaging: `node scripts/release.mjs --windows|--macos|--linux`.

## Data and privacy

AgentFerry keeps its own files in `~/.config/agentferry` (on Windows, cache under `%LOCALAPPDATA%\agentferry`; a `.portable` file beside the binary makes it portable). Provider keys, sessions and memory never leave the machine unless you point sync at your own WebDAV, S3, Azure Blob or private GitHub repository.

The web UI binds to loopback by default and asks for a key; `--lan` and TLS are explicit choices. There is no telemetry and no hosted service. Details: [docs/PRIVACY.md](docs/PRIVACY.md) and [engine/docs/reference.md](engine/docs/reference.md).

## Credits and license

AgentFerry's engine is a **vendored, rebranded fork of [Magpie](https://github.com/yetone/magpie)** (MIT), pinned in [engine/README.md](engine/README.md). Magpie's copyright and every third-party notice it carries are kept in [engine/THIRD_PARTY_NOTICES](engine/THIRD_PARTY_NOTICES). AgentFerry is not affiliated with the upstream project.

AgentFerry itself is MIT-licensed — see [LICENSE](LICENSE). Contributions are welcome; read [CONTRIBUTING.md](CONTRIBUTING.md) first.
