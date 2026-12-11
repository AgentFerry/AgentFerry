# Conversation archive

The conversations a user's computers push to the agentferry they run
themselves, so one account's agents can read what was said on another
machine. It is one half of the platform a self-hosted agentferry is: skills,
the Library, memory and MCP flow *to* a desktop through the Remote
agentferry provider, and conversations flow *to* the server through the
archive. (The request archive in `gateway/archive.go` is a different thing:
request bodies kept for debugging, not user conversations.)

## Layout

One folder for each user, one inside it for each agent, one JSON file for
each conversation
([internal/archive/archive.go](../../internal/archive/archive.go)):

```text
<settings.Dir()>/archive/<user>/<agent>/<session-id>.json
```

So `~/.config/agentferry/archive/...` on a desktop, and
`/config/agentferry/archive/...` in Docker. `settings.Dir()` already carries
the `agentferry` folder; the archive is one folder inside it, beside
`memory/`, `library/` and `providers.json`.

A file is the `archive.Session` envelope: who pushed it, its agent and id,
title, project folder, start and last time, the user's turns, whether the
transcript was cut, the hash, whether redaction ran, and the parts in order
(`sessions.Part`: role, kind, name, text, model, cut). The conversation is
stored as the pushing agentferry read it.

## Who the archive belongs to

- **Push needs a gateway key.** The user is the key's name (or its id when
  unnamed); the client cannot choose another user. A request from a browser
  page is refused even with a key. A local, keyless push is refused too:
  only a user's own key files under their folder.
- **Reads.** With a key, a client reads only its own folder. On the server's
  own computer without a key, listing shows every user (`"all": true`) and a
  session id is resolved across users; a remote caller without a key gets
  401. Deleting needs a key.

## Not storing the same thing twice

`archive.Sum` hashes the envelope's identity and content (user, agent, id,
title, times, turns, cut, parts). A push whose hash equals the stored file's
is answered `added: false` and writes nothing, so a desktop can push on a
schedule without growing the archive or burning disk. Writes go through
`edit.WriteAtomic` and land 0600.

## Names

A user, agent or session id becomes a folder or file name through
`safeName`: path separators, `:`, `*`, `?`, quotes, `<`, `>` and control
characters become `_`, leading and trailing dots and spaces are trimmed,
`.`, `..` and empty are refused, Windows reserved names (CON, NUL, …) get a
`_` prefix, and a changed name gains `-<8 hex>` of a hash of the original so
two ids cannot collide once sanitized. `RelPath` refuses anything that would
leave the archive root.

## The API

Registered by `gateway/conversation_archive.go`, all under the gateway port
and its key model:

| Route | Method | What it does |
| --- | --- | --- |
| `/v1/agentferry/archive` | GET | the users endpoint (same as `/users`) |
| `/v1/agentferry/archive/users` | GET | each user's folders, sizes and latest time |
| `/v1/agentferry/archive/session` | POST | push one session (32 MiB bound) |
| `/v1/agentferry/archive/sessions` | GET | list, `?agent=` and `?limit=` |
| `/v1/agentferry/archive/session/{agent}/{id}` | GET, DELETE | one session |

Every route is in `readonly_test.go`'s refused list and in
`key_surface_test.go`'s key routes, so a new route must be classified
exactly once.

## From a desktop

`agentferry archive push|list|pull|rm|users|status`
([internal/cli/archive_cli.go](../../internal/cli/archive_cli.go)) uses the
Remote agentferry provider (`archiveclient` over `provider.RemoteSend`), the
same provider that brings the server's skills, Library and MCP. `push` walks
the local agent stores read-only, scrubs title and parts by default
(`--no-redact` turns that off), skips what it already pushed by content hash
(state in `<settings.Dir()>/archive-push.json`), and prints one line per
session; `--dry-run` says what it would do. `pull` mirrors the archive back
under a folder using the same `<user>/<agent>/<id>.json` layout.

The client is careful about whose sessions it reads: on Windows the agent
stores resolve from `USERPROFILE`, so a test that sets only `HOME` will
still see the real ones.

## Tests

`internal/archive/archive_test.go` (folders kept, idempotent save, list /
users / find / delete, names cannot leave the root),
`internal/gateway/conversation_archive_test.go` (one user per key, dedup,
local read-all, browser and keyless push refused, delete scoped to the
owner), `internal/archiveclient/remote_test.go` (signed calls against a stub
server).

## Later

The archive is the raw material for the step after this: extracting common
knowledge and skills from long conversations (the server's memdistill and
gateway can do the model work), reviewing what was extracted, and publishing
it into the server's Library and memory, so the same account's other
computers get it through the provider without anything leaving the user's
own infrastructure.
