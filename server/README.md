# AgentFerry server

The server several AgentFerry computers share. One **server account** — not
any agent's sign-in — signs in every computer that uses it; each computer is a
**device**, and what one device pushes (its projects, the conversations in
them, the library) can be handed to another device by the user, from the
client.

This folder is a product of its own. It does not include the desktop's agent
scanning or window; the desktop app stays the client, and talks to this server
over `/v2`. The server serves a browser console of its own for reading and
administering what it holds. It is built on a heavier stack than the client on
purpose: Postgres with pgvector, SQL migrations applied by the binary,
accounts and per-device tokens, an inbox of deliveries, and a library — so the
knowledge base can live beside the conversations and the vector backend can
change without moving the metadata.

## Run it

```sh
cp .env.example .env        # change POSTGRES_PASSWORD
docker compose up -d --build
```

The release workflow publishes the same image as
`ghcr.io/agentferry/agentferry-server:v<version>` (and `:latest`). Without
`--build`, compose pulls that image instead of building it.

Everything it keeps is under `./data` beside `docker-compose.yml`:

| folder              | holds                                             |
| ------------------- | ------------------------------------------------- |
| `./data/postgres`   | the database (accounts, devices, projects, sessions, deliveries, library, knowledge chunks) |
| `./data/files`      | files the database points at (open-source checkouts, extracted knowledge documents) |

Only the API's port is published (`17640` by default). Postgres is reachable
only from the compose network. The port is AgentFerry's own — not Magpie's
`3425` and not one common software takes; change it with
`AGENTFERRY_SERVER_PORT` (host) and `AGENTFERRY_SERVER_ADDR` (inside). The
policy and the reasoning are in [PORTS.md](../docs/PORTS.md).

On the first start the binary creates the schema itself and the first
administrator from `AGENTFERRY_ADMIN_USER` / `AGENTFERRY_ADMIN_PASSWORD`.
`AGENTFERRY_REGISTRATION` is `off` by default: accounts are made by an
administrator, from the client's Server page or `POST /v2/admin/accounts`.
Set it to `on` only while you want anyone who can reach the server to make
their own account.

Put TLS in front before exposing it to the internet: terminate it in a reverse
proxy and bind `AGENTFERRY_SERVER_BIND=127.0.0.1`, or give the server a
certificate with `AGENTFERRY_TLS_CERT` / `AGENTFERRY_TLS_KEY`.

## Web console

Open the server's address in a browser (`http://127.0.0.1:17640/`) for a
console that talks to the same `/v2` API:

- **Overview** — what the account holds: computers, conversations, projects,
  stored bytes, recent pushes, and where a local-only action has to happen.
- **Projects / Conversations** — browse every computer's copies, read one
  conversation, and open the **merged timeline**: shared messages once, then
  each computer's own continuation, marked with its name.
- **Computers** — what each device pushed and when; revoke one, or sign this
  browser out.
- **Not stored** — the dead letters a push left behind.
- **Library / Knowledge** — the account's shared items and the searchable
  knowledge base.
- **Accounts** (administrators) — create accounts, reset passwords, promote,
  disable, read another account's data, and read its audit trail.

The browser signs in as an account and becomes a device named after itself;
the token lives in `sessionStorage` and is revoked on sign out. The page is
plain HTML/CSS/JS compiled into the binary — no build step, no external
assets, a strict CSP, and every value inserted as text, never as HTML.

What it cannot do is local by design: scanning this computer's agent folders,
pushing conversations, and carrying one into an agent all happen in the
AgentFerry desktop app, which holds the files. The console says so rather
than offering buttons that would fail.

### Profiles

The compose file grows in steps; only the API's port is ever published.

| command | brings up |
| --- | --- |
| `docker compose up -d --build` | core: Postgres and the server |
| `docker compose --profile standard up -d` | core plus a backup sidecar writing `./backups` every `AGENTFERRY_BACKUP_SECONDS` and keeping `AGENTFERRY_BACKUP_KEEP_DAYS` of them |
| `docker compose --profile full up -d` | standard plus Caddy, which gets a certificate for `AGENTFERRY_DOMAIN` and serves the server at `https://AGENTFERRY_DOMAIN` (80/443); keep `AGENTFERRY_SERVER_BIND=127.0.0.1` |

Images are pinned to fixed tags (`pgvector/pgvector:1.0.0-pg17`,
`caddy:2.11.9-alpine`), so an upgrade is always a deliberate
`docker compose pull`, never a moving tag changing under a running
deployment.

### Upgrading

```sh
docker compose pull                    # fixed tags only: this is the upgrade
docker compose run --rm migrate        # applies the schema; safe when current
docker compose up -d
```

`migrate` is the same image with `-migrate-only`: it applies the embedded
migrations (and makes the first administrator, if none exists) and exits. The
server also migrates on start; running the one-shot first makes a failed
upgrade visible before the old container is replaced.

### Backups

Everything that is state lives under `./data`, so a backup is the database
plus `./data/files`. Either:

- let the **backup profile** do it: `docker compose --profile standard up -d`
  writes `backups/db-<stamp>.dump` (custom-format `pg_dump`) and
  `backups/files-<stamp>.tgz` into `./backups`;
- or run one now: `scripts/backup.sh`.

Restore with `scripts/restore.sh backups/db-<stamp>.dump
backups/files-<stamp>.tgz`; it stops the server, asks for confirmation,
replaces the database and files, and starts the server again.


## Knowledge base

Conversations and documents a client hands over are split into overlapping
chunks and kept per account (`POST /v2/knowledge/ingest`,
`GET /v2/knowledge/search?q=…`). Sending the same text again stores nothing:
a chunk is identified by the hash of its text. The client's Server page
searches the knowledge base from its **Library** tab, and every conversation
has a **Knowledge** action: keep it as it is, or let the server's model write
one document from it that the user reviews and saves to the library.

Both model calls are optional and off by default:

| variable | what it is |
| --- | --- |
| `AGENTFERRY_EMBEDDING_URL`, `_MODEL`, `_KEY` | an OpenAI-compatible `/embeddings` endpoint; with it, search compares vectors (the model must return 1536 dimensions) |
| `AGENTFERRY_LLM_URL`, `_MODEL`, `_KEY` | an OpenAI-compatible `/chat/completions` endpoint; with it, **Write a document** works |

With no endpoint configured, the knowledge base still stores and searches by
words, and extraction says no model is configured. Nothing leaves the server
except the text the signed-in user explicitly sends to the endpoint they
configured; there is no telemetry.

## Administrators

The first administrator is made on the first start from
`AGENTFERRY_ADMIN_USER` and `AGENTFERRY_ADMIN_PASSWORD` in `.env`. Once any
administrator exists the variables are ignored, so they are not a second way
in. An administrator's token calls the `/v2/admin` routes below; every admin
read and change is written to `audit_events` and answered by
`GET /v2/admin/audit`. An administrator cannot demote or disable themself, and
the last administrator cannot be removed.

## Connect a client

In AgentFerry, open **Server** (the server rack in the sidebar) and type the
address this service is published at, the account and the password. The first
computer can create the account from that page; every other computer signs in
to it. The page lists the account's **devices** and everything they pushed:

- **Projects** — expand one to read its conversations whole, save one as
  JSON, or share it.
- **Share** — pick the computers that should receive a project or a
  conversation. They find it under **Inbox**, save it under
  `<config>/agentferry/server-pulls/`, and mark it done.
- **Library** — the skills, MCP servers, prompts and knowledge documents kept
  on the server, saveable as JSON.
- **Push this computer** — send what changed since the last push (or
  everything), scrubbed of keys, tokens and passwords first.

The client keeps its device token in `<config>/agentferry/server-link.json`,
readable by its owner alone. Nothing else on the client reads it.

## Without Docker

```sh
go build -o agentferry-server ./cmd/agentferry-server
AGENTFERRY_DATABASE_URL='postgres://agentferry:agentferry@127.0.0.1:5432/agentferry?sslmode=disable' \
AGENTFERRY_DATA_DIR=./data ./agentferry-server
```

On Windows, `make build-windows` links the app icon, version and a DPI-aware
manifest into `agentferry-server.exe` (go-winres, from `build/windows`); a
plain `go build` there shows the generic Go icon. `make build` is the same
build for the host platform.

The database must have the `vector` extension available (`pgvector/pgvector`
image, or `CREATE EXTENSION vector` as a superuser once).

## API, `/v2`

Accounts and devices (no token needed to sign in):

| route                      | does                                                        |
| -------------------------- | ----------------------------------------------------------- |
| `POST /v2/accounts/register` | `{username,password,display_name,device:{name,platform}}` → account, device, **token shown once** |
| `POST /v2/accounts/login`  | the same, for an existing account                           |
| `GET /v2/me`               | this device and its account                                 |
| `GET /v2/devices`          | every device of the account                                 |
| `DELETE /v2/devices/{id}`  | revoke another device's sign-in                             |
| `GET /v2/info`             | the service, its version, protocol 2, `features`, `min_client_version`, and whether registration is on |

Everything below needs `Authorization: Bearer <device token>`.

| route                                | does                                                  |
| ------------------------------------ | ----------------------------------------------------- |
| `POST /v2/sync/push`                 | upsert this device's projects and sessions (metadata + the conversation as the client read it); `removed: [{kind, key}]` deletes and leaves a tombstone |
| `GET /v2/sync/projects`              | the account's projects, across devices                |
| `GET /v2/sync/sessions`              | sessions, by `device`, `agent`, `project`, `limit`    |
| `GET /v2/sync/sessions/{agent}/{key}` | one session with its payload                         |
| `GET /v2/sync/sessions/{agent}/{key}/timeline` | that conversation merged across every device: shared parts once, then each device's branch |
| `GET /v2/sync/tombstones`            | what was removed from the account's devices (`since`, RFC 3339) |
| `GET /v2/sync/failures`              | items a push carried that the server would not store, newest first (`limit`) |
| `POST /v2/sync/share`                | the user's action: share projects, sessions or library items from one device to others (`target_devices`, none = all) |
| `GET /v2/sync/inbox`                 | deliveries this device has not taken (`include_acked=1` for all) |
| `POST /v2/sync/inbox/{id}/ack`       | mark one taken                                        |
| `PUT /v2/library/items`              | upsert a skill, MCP server, prompt or knowledge item  |
| `GET /v2/library/items`              | list (`kind=skill`, …)                                |
| `GET /v2/library/items/{id}`         | one item with its payload                             |
| `DELETE /v2/library/items/{id}`      | remove one                                            |

Administrators only (`admin` on the account):

| route                                     | does                                            |
| ----------------------------------------- | ----------------------------------------------- |
| `GET /v2/admin/accounts`                  | every account, with device counts               |
| `POST /v2/admin/accounts`                 | create an account (`username`, `password`, `display_name`, `admin`) |
| `POST /v2/admin/accounts/{id}/password`   | set an account's password                       |
| `POST /v2/admin/accounts/{id}/admin`      | promote or demote (`admin: true|false`)         |
| `POST /v2/admin/accounts/{id}/disabled`   | disable or enable (`disabled: true|false`)      |
| `GET /v2/admin/accounts/{id}/projects`    | that account's projects (audited)               |
| `GET /v2/admin/accounts/{id}/sessions`    | that account's sessions, by `device`, `agent`, `project`, `limit` (audited) |
| `GET /v2/admin/accounts/{id}/audit`       | that account's audit trail, newest first (`limit`, default 100) |

`GET /healthz` answers without a token.
`GET /` serves the web console; its files are `GET /ui/app.css`,
`GET /ui/app.js` and `GET /ui/mark.svg`, and nothing else below `/ui/`.

### Incremental pushes

A push sends only conversations whose hash changed since this device last
pushed them. A conversation that only grew can be sent as a **continuation**:
`base_hash` names the version the server is expected to hold and
`parts_from` says how many of its parts the payload's parts follow. The server
appends them; if it holds a different version it answers the session's
`agent:key` in `stale`, and the client sends it whole on the next attempt.
Clients that negotiated the `delta` feature are the only ones expected to send
`base_hash`/`parts_from`.

A body may be sent with `Content-Encoding: zstd` when the client negotiated the
`zstd` feature. The decompressed size is held to the same limit as a plain
one. Deletions go in the same push as `removed` (`kind` `project` or `session`,
a session key as `agent:key`); the server drops its copy and records a
tombstone, which `GET /v2/sync/tombstones` hands to the account's other
computers.

### Repeating a push

`POST /v2/sync/push` is safe to repeat. A client sends
`X-AgentFerry-Request-Id` (or `Idempotency-Key`); the server keeps the first
answer under that id for 7 days and hands it back byte for byte when the same
id and the same body return, so a laptop that slept through the answer does
not push twice. The same id with a different body is `409` with
`code: idempotency_mismatch`. Every answer also carries the id in
`X-AgentFerry-Request-Id`.

One unusable item does not lose a batch: projects, sessions and removals are
checked one by one, the bad ones are dropped, and the answer lists them in
`failed` (`kind`, `agent`, `key`, `reason`). They are also written to
`push_failures` and readable at `GET /v2/sync/failures`; the payload is not
kept there, because the computer that sent it still has it.

Errors carry more than a sentence: `{"error": …, "code": …, "request_id": …,
"retryable": …}`. Older clients still read `error`; newer ones branch on
`code` and only repeat a call when `retryable` is true (429, 5xx) after the
usual backoff.

### One conversation on several computers

Each push is stored per device, so a conversation continued on a laptop and a
desktop is two rows, not one. `GET /v2/sync/sessions/{agent}/{key}/timeline`
reads all of them for display: the parts every copy holds in the same place
are shown once (`shared`), then each device's remaining parts follow, each
labelled with its `device`. It also reports each copy (`copies`: parts, last
time, hash, whether it was `cut`) and whether the copies `diverged` or are
`complete`. The title is the newest copy's that has one.

The merge is an answer, not a write. No copy is changed or overwritten, so a
client that later reads or carries a single copy still gets what that
computer actually pushed. Parts are compared by meaning, not bytes, so JSON
key order does not make two copies look different.

## What is not here yet

The open-source library sync (repositories → local library) is next; the
Library API and the client's Server page are in place. External identity
(OIDC/Casdoor) is not wired: accounts are the server's own, with Argon2id
passwords and one token per device.
