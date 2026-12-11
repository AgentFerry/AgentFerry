# Run AgentFerry in Docker (NAS, home server, VPS)

The image is the **same program as the desktop app, built headless** (`nogui`): the web UI, the model gateway, the session library and the sync engine, with no window. Every desktop keeps its own local app and points its agents at the container if you want one shared gateway and one shared backup target.

For the separate service that several computers sign in to — one server account, projects and conversations pushed from each computer and handed between them — see [`server/README.md`](../server/README.md). It is its own module, image and compose file; this page does not cover it.

```text
 Laptop A (desktop) ─┐                     ┌─ Claude Code
 Laptop B (desktop) ─┼── container (NAS) ──┼─ Codex
 NAS / VPS          ─┘   web UI · gateway   └─ Cursor
```

## Quick start

Everything the stack keeps goes into `data/` beside `docker-compose.yml`,
one folder per thing. Create them first, and on Linux hand them to the
container's user (uid/gid 65532; Docker Desktop on Windows and macOS does
not need this):

```sh
mkdir -p data/config data/home data/cache data/xdg-data data/state
sudo chown -R 65532:65532 data     # Linux only
cp .env.example .env                # then set TZ and, if you like, a web key
docker compose up -d
```

To run a copy built from this checkout instead of the published image:

```sh
docker build -t agentferry:local .
echo AGENTFERRY_IMAGE=agentferry:local >> .env
docker compose up -d
```

Then open:

- **Web UI** — `http://<server>:17630/`
- **Gateway** — `http://<server>:17625/` (OpenAI, Anthropic and Gemini protocols)

The app generates a web key on first run and prints the signed-in link in its logs:

```sh
docker compose logs agentferry | grep -i "http"
```

To keep one key across restarts, set `AGENTFERRY_WEB_KEY` in `.env`
(16+ letters, digits, `-`, `.`, `_`, `~`); otherwise a new key is made each
start and printed in the logs.

To back up, stop the stack and copy `data/`; to move the server, copy the
folder beside `docker-compose.yml` to the new host.

## Bring a Magpie installation over

If the same server (or the desktop the container replaces) ran Magpie, its
providers, gateway keys, settings, library and memory can be imported
instead of being added again. Mount its config folder read-only and run the
importer inside the container:

```sh
docker run --rm -it \
  -v "$PWD/data/config:/config/agentferry" \
  -v /path/to/magpie:/magpie:ro \
  --entrypoint /agentferry ghcr.io/agentferry/agentferry:latest \
  import magpie --from /magpie
```

It runs as the image's user (65532), so `data/config` must be writable by
it, as the quick start's `chown` makes it. On Linux, add
`--user "$(id -u):$(id -g)"` and the mounted files are the user's own.

Add `--dry-run` first to see exactly what would be added; `--replace` copies
Magpie's file over AgentFerry's where both have one (the replaced file is
kept under `data/config/import-backup-<time>/`). Providers, gateway keys and
settings are merged: Magpie's entries AgentFerry doesn't have are added, and
AgentFerry's own stay. Caches, usage history, per-computer ids and plugin
code are never imported (`--plugins` opts the plugin list and its files in).
Restart the container afterwards.

On a desktop, the same command works without Docker:

```sh
agentferry import magpie --dry-run
agentferry import magpie
```


## Desktops connect to this server

The server is not a replacement for the desktop app; it is the shared point the desktops' agents use. Two channels:

**The gateway (port 17625)** — models, the MCP router, and the server's skills and prompts:

1. On the server, open **Settings › Network and sharing** and issue a **gateway key** on the **Keys** page (or run `agentferry gateway key add` in the container). A key can be given budgets and allowlisted addresses.
2. On a desktop, **Providers → Add provider → Remote agentferry**: address `http://<server>:17625` (or `https://…` with TLS) and the key.
3. Tick **Use its skills and prompts** and **Add its MCP servers to the Library** to pull the server's library into that desktop, and **Connect new agents to this remote** so newly installed agents are wired to it. The feature is per provider and can be turned off again.

**The web UI (port 17630)** — the server's own pages: open the link from the logs in a browser, or open it on a desktop as a **Remote agentferry** window (its own key stays on that desktop).

Skills, MCP definitions and instructions are shared from the server's Library to the desktop's agents. Conversations travel the other way: each desktop pushes its sessions to the server's archive, and every other desktop with a key for the same user reads them back (below). The memory store still syncs separately (WebDAV, S3, Azure Blob or a private GitHub repository); moving it through the server is the next step.

## Conversations: the archive

The server holds the conversations its desktops push to it, one folder for each user, one inside it for each agent, one JSON file for each conversation:

```text
/config/agentferry/archive/<user>/<agent>/<session-id>.json
```

The **user** is the name of the gateway key the push came with, so name each key for the person it is for (e.g. `xiaohong`); every computer of that person that uses the key pushes into the same folder.

On a desktop, with the server added as a Remote agentferry provider:

```sh
agentferry archive push                     # what changed since the last push
agentferry archive push --days 30 --agent claude
agentferry archive push --all --dry-run     # say what would be sent
agentferry archive list                     # what the server holds for this key
agentferry archive pull claude:<id>         # one conversation, as JSON
agentferry archive pull claude:<id> --out ./archive
agentferry archive users                    # folders and sizes
agentferry archive rm claude:<id>
```

- Only agents allowed under **Settings › Sessions** are read, and only their conversations (never the agent's files) are opened.
- Secrets (API keys, tokens, passwords) are scrubbed before a push; `--no-redact` keeps them as written.
- A push is idempotent: the server compares a content hash and writes nothing for a conversation it already holds.
- With several Remote agentferry providers, name one with `--remote <id>`; `agentferry archive status` shows them.

On the server itself, with no key, `agentferry archive list` and `agentferry archive pull …` read every user's folder (`docker compose exec agentferry agentferry archive users`).

The next step on this foundation is extraction: choosing archived conversations in the server, having the server's gateway model distill them into memory entries and skill drafts, and reviewing those into the server's Library — private, never published, and then pulled by every desktop through the same Remote agentferry provider.

## What lives where

Everything the app writes is under `data/`, one folder per thing:

```text
data/
├── config/            /config/agentferry: settings, providers, library, memory,
│   ├── archive/       usage; conversations desktops pushed, <user>/<agent>/<id>.json
│   └── runtimes/      Bun and other runtimes plugins need
├── home/              /config/home: sign-ins the agents keep (~/.codex, ~/.claude, …)
├── cache/             /config/cache: the model catalog and caches, safe to delete
├── xdg-data/          /config/data: the rest of XDG_DATA_HOME
├── state/             /config/state: the rest of XDG_STATE_HOME
├── postgres/          PostgreSQL's data, with the knowledge profile
└── qdrant/            Qdrant's storage and snapshots, with the qdrant profile
```

Only the app publishes ports; the databases are reached by service name on
the compose network. Their data folders exist only when their profile has
been started.

Back up `data/`, or use the app's own sealed backup (`Settings › Backup`,
`agentferry backup`).

## Knowledge base storage

The knowledge base that will distill archived conversations is not wired in
yet. Its storage is chosen and prepared in `docker-compose.yml`:

```sh
docker compose --profile knowledge up -d   # PostgreSQL + pgvector (recommended)
docker compose --profile qdrant up -d      # Qdrant, one container
```

Set `POSTGRES_PASSWORD` and `AGENTFERRY_DATABASE_URL` (or `QDRANT_API_KEY`
and `AGENTFERRY_VECTOR_URL`) in `.env`. Both stores keep their data in
`data/`, and neither exposes a port. The comparison and the sizing numbers
are in [KNOWLEDGE-BASE.md](KNOWLEDGE-BASE.md).

## Ports

| Port | Purpose |
| --- | --- |
| `17630` | the web UI (the desktop window's pages) |
| `17625` | the model gateway |

Change them in `.env` (`AGENTFERRY_GATEWAY_PORT`, `AGENTFERRY_WEB_PORT`);
inside the container the gateway listens on `AGENTFERRY_ADDR=0.0.0.0:17625`
and the web UI is started with `serve --web=0.0.0.0:17630`.

These defaults are AgentFerry's own, deliberately not Magpie's `3425` and not
a port common software takes; [PORTS.md](PORTS.md) records the full policy,
the reasoning and every place a change has to be made.

## Security

- Do not expose the web UI or the gateway to the internet without TLS. Use `agentferry web --tls-cert <file> --tls-key <file>` behind a reverse proxy, or keep the ports on a private network/VPN.
- The gateway has its own keys (`agentferry gateway key …` / the Keys page). LAN access can be limited per key with budgets and allowlists.
- Provider keys and sign-ins stay in the `/config` volume. There is no telemetry and no hosted service.

## Sync between machines

The app's sync — WebDAV, S3, Azure Blob or a private GitHub repository (`Settings › Sync`, or `agentferry webdav|s3|azure|github …`) — keeps settings, the Library, memory, profiles and usage the same on every machine and the container. Conversations are not part of that bundle: they travel through the server's archive, pushed and pulled by the desktops (`agentferry archive …`). See [engine/docs/subsystems/sync-backup.md](../engine/docs/subsystems/sync-backup.md).
