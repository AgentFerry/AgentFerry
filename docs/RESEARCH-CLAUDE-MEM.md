# What AgentFerry took from claude-mem

[claude-mem](https://github.com/thedotmack/claude-mem) (Apache-2.0) is a
memory layer for coding agents: hooks installed into each agent feed a local
worker that summarizes work and serves it back through MCP. AgentFerry is a
different product — a local library of the agents' own sessions, projects and
stores, plus a self-hosted server — so this note records what its code was
worth reading for, what was taken, and what was deliberately left.

Reviewed at v17.3.2 (`19472b6abfe79a308849ae102cc9cfa4d8c25eb5`). Nothing is
vendored: the client never contacts claude-mem, its worker or cmem.ai.

## What it is made of

- `src/cli/adapters/*` — fourteen **hook payload normalizers** (Claude Code,
  Codex, Cursor, Gemini, Kimi, Kiro, Windsurf, Devin, Antigravity CLI, AtomCode,
  MiniMax Code, Muse Code, ZCode, raw). They translate what an agent sends to
  its hook into one shape; they do not read a store.
- `src/services/transcripts/*` — a watcher that tails each agent's transcript
  files and feeds the worker.
- `src/services/prompt-import/readers.ts` — the actual per-agent **store
  readers**, but only for Claude Code, Codex, Gemini CLI, Antigravity CLI and
  OpenCode.
- `src/services/work-view/session-project.mjs` — decides a session's real
  project when its cwd is a scratch folder.
- `src/integrations/*` and the per-agent top-level folders (`dsh/`, `hermes/`,
  `omp/`, `pi/`, `claude-mem-cursor/`, `openclaw/`) — hook installers and plugins
  for those agents.

Its UX is the part to leave: sign-in, a local browser tab, a worker daemon and
a hosted sync service (cmem.ai). AgentFerry keeps the history in the agents'
own stores and shows it in the app it already runs.

## The storage map it confirmed

| Agent | Where it stores conversations | Format | AgentFerry |
|---|---|---|---|
| Claude Code | `$CLAUDE_CONFIG_DIR` or `~/.claude/projects/<slug>/<session>.jsonl`; subagents under `<session>/subagents/`; long Bash output cut into `<session>/tool-results/<id>.txt` (`persistedOutputPath`) | JSONL | already read; the tool-results tail is not read yet |
| Codex CLI / Desktop | `$CODEX_HOME` or `~/.codex/sessions/YYYY/MM/DD/rollout-…-<thread>.jsonl`, `.jsonl.zst` once compressed; `archived_sessions/`; Desktop's imports marked `external-import-turn-` | JSONL / zstd | already read; imported-turn marker not special-cased |
| DeepSeek Harness | `$DSH_HOME` or `~/.dsh/sessions/<project>/<id>/session[.vN].jsonl[.zstd]` — a zstd file is **concatenated, independently decodable frames** | JSONL / zstd frames | already read, frames included |
| OpenCode | `$XDG_DATA_HOME/opencode/opencode.db` (or `~/.local/share/opencode/opencode.db`); V1 `message`/`part`, V2 `session_v2`/`session_message`/`session_part`, `fork_session_id`, `synthetic`/`ignored` parts, WAL | SQLite | already read (V1 and V2) |
| Gemini CLI | `~/.gemini/tmp/<project>/chats/session-*.json`, project names in `~/.gemini/projects.json` | JSON | already read |
| Antigravity CLI | `~/.gemini/antigravity-cli/history.jsonl` — typed prompts only | JSONL | already read |
| Cursor | `~/.cursor/projects/<workspace-slug>/agent-transcripts/<uuid>/<uuid>.jsonl`; the slug replaces every non-alphanumeric run with `-` | JSONL | already read |
| Kiro, Windsurf, AtomCode, MiniMax Code, Muse Code | hook-only in claude-mem; no store reader | — | nothing to take |

The slug rule, the OpenCode V2 table names, the `.jsonl.zst` suffix and the
DSH frame layout were checked against AgentFerry's readers; all of them were
already right.

## Techniques worth taking

1. **A session's real project from the git repo its tool calls touched.** When
   the cwd is an agent scratch folder (Codex Desktop's
   `~/Documents/Codex/<date>/<slug>`, a temp folder) or outside any repository,
   claude-mem walks the absolute paths named in the session's tool calls,
   finds the nearest `.git`, and attributes the session to the most-touched
   repository (`session-project.mjs`). AgentFerry currently groups by cwd, so
   those sessions land in a scratch folder or are dropped. This is the next
   thing to build.
2. **Read the cut tail of Claude Code's Bash output.** Claude Code writes the
   whole output to `tool-results/<id>.txt` and leaves only the head in the
   transcript; claude-mem replaces the cut with the file's tail
   (`claude-code-persisted-output.ts`). AgentFerry's transcript view can do the
   same, so a test summary or the final error is visible.
3. **Backward, chunked transcript reads.** Its parser walks a JSONL transcript
   from the end in growing chunks (256 KB up to 64 MB), never holding the file
   in one string — a 2 GB session otherwise overflows the runtime
   (`transcript-parser.ts`). AgentFerry already tails large files (`tail.go`,
   `whole.go`); this is a reminder of the failure mode, not a port.
4. **The prefix lists that separate a typed prompt from injected text**
   (`# AGENTS.md`, `<environment_context`, `<user_instructions`, …;
   `codex-rollout.ts`) and Codex Desktop's `external-import-turn-` marker for a
   conversation copied in from another agent. Useful when a title or a "what
   the user said" view must not show agent-injected text.

## Deliberately not taken

- The hook installers, worker daemon and MCP memory server: AgentFerry reads
  the stores, so it needs nothing installed into an agent.
- The browser/sign-in flow, the hosted sync and its accounts: the app and its
  own server are the whole product.
- Its observation/summary schema and vector store: a different feature
  (memory), already served by AgentFerry's own Memory and Knowledge pages.
- Its UI and localization structure.

## Store-location resolution

The point of reading claude-mem was to make AgentFerry's scan complete. A
store is resolved per agent, in this order, and the resolution is shown to the
user rather than guessed silently:

1. a folder the user named for that agent (the Sessions page's Storage
   dialog, stored in `settings.json`'s `sessionStores`);
2. the agent's own configuration — its env variable (`CLAUDE_CONFIG_DIR`,
   `CODEX_HOME`, `DSH_HOME`, …), then its config file when one names a folder;
3. the platform's default (`~/.claude`, `~/.codex`, `~/.dsh`,
   `$XDG_DATA_HOME/opencode`, `%APPDATA%`, …), plus every additional home a
   profile or second account writes to.

The Sessions page's Storage button opens, for the current agent, the folders in
effect, why each was chosen (setting, variable, another account, also read,
default), and whether it exists; a folder can be added or replaced by hand there
for an agent whose store moved somewhere AgentFerry cannot infer, and "Use the
folders it finds" puts the agent's own resolution back. The same resolver is
what each reader calls, so a named folder is the folder the listing reads.
