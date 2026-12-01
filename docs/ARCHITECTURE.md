# Architecture

AgentFerry is a local service with three responsibilities:

1. **Read** every agent session store on the machine without modifying it.
2. **Normalize** each store into one canonical event stream and index it for search.
3. **Write** a copy into another agent — natively when the target supports it, or as a handoff packet when it does not.

The desktop shell and the browser dashboard are clients of the same local HTTP API.

```text
┌────────────────────┐        ┌──────────────────────┐
│ Electron main      │        │ browser              │
│ (thin shell)       │        │ `agentferry serve`   │
└─────────┬──────────┘        └──────────┬───────────┘
          │                              │
          └──────────────┬───────────────┘
                         │ 127.0.0.1, Host-checked
                ┌────────▼─────────┐
                │ HTTP API         │
                └────────┬─────────┘
                         │
          ┌──────────────┼────────────────┐
          │              │                │
   ┌──────▼──────┐ ┌─────▼──────┐ ┌───────▼────────┐
   │ adapters    │ │ store +    │ │ migration      │
   │ (read-only) │ │ search     │ │ writers        │
   └──────┬──────┘ └─────┬──────┘ └───────┬────────┘
          │              │                │
          └──────────────┴────────────────┘
                         │
                canonical Session model
```

## Goals and non-goals

**Goals**

- One local library for every agent the user already runs.
- Search across projects and agents without a cloud service.
- A copy that the target agent can actually resume, when that is possible.
- An explicit continuity report before any write.
- An adapter contract small enough for the community to extend.

**Non-goals for v0.1**

- Lossless bidirectional migration for every pair.
- Team sync, audit, access control, encryption-at-rest.
- Reimplementing each agent’s tool runtime or model routing.
- Editing an existing session in place. A ferry always creates a new session.

## Canonical model

`src/types.ts` is the contract. A session is metadata plus an ordered event stream:

```ts
interface Session {
  id: string;              // "<agent>:<externalId>"
  agent: string;
  externalId: string;
  title: string;
  cwd?: string;
  project: { name; path; remote?; branch? };
  createdAt: string;       // ISO-8601
  updatedAt: string;
  model?: string;
  sourcePath: string;
  events: SessionEvent[];
  tokens?: { input?; output?; cached? };
  searchText?: string;     // derived, redacted, never returned to clients
}
```

Event kinds:

| Kind | Meaning |
|---|---|
| `message` | user / assistant / system / tool text, plus image count |
| `thinking` | reasoning body and optional vendor signature |
| `tool_call` | call id, tool name, structured input, optional MCP server |
| `tool_result` | call id, output, error flag |
| `file_edit` | path and optional diff |
| `approval` | action and decision |
| `subagent` | child session / sidechain link |
| `compaction` | summary of replaced context |

Every event has `id`, `seq`, `at`, and optional `sidechain`. Ordering is `seq`; time is informational.

### Why not store every native field?

Because no target would understand them. The canonical model keeps the semantics that can be replayed or summarized. Vendor-only data (signatures, opaque IDs, internal states) is preserved only when it is portable and useful.

## Adapter contract

```ts
interface Adapter {
  def: AgentDefinition;
  detect(ctx: AdapterContext): Promise<Detection>;
  scan(ctx: AdapterContext): Promise<Session[]>;
  load(ctx: AdapterContext, ref: SessionRef): Promise<Session>;
}
```

`detect` is cheap and answers “is this store here, and how many files do I see?”. `scan` parses metadata and events. `load` re-reads one session for the detail view and migration.

Adapters are registered in `src/adapters/index.ts`. An agent may have only one adapter in v0.1; families with shared formats use a factory:

- `claude-like.ts` — Claude Code, CodeBuddy, WorkBuddy, Droid, Qwen (Claude/Gemini hybrids)
- `vscode.ts` — Cursor, VS Code Chat, Windsurf, Trae, Qoder, Kiro, Antigravity
- `cline.ts` — Cline and Roo Code
- `gemini.ts` — Gemini CLI and legacy Qwen `tmp/` checkpoints

### Capability matrix

Each agent publishes what it can do:

```ts
interface Capabilities {
  read: "native" | "structured" | "experimental" | "none";
  write: "native" | "none";
  resume: boolean;
  thinking: "native" | "lossy" | "none" | "unknown";
  tools: "native" | "lossy" | "none" | "unknown";
  images: "native" | "lossy" | "none" | "unknown";
  approvals: "native" | "lossy" | "none" | "unknown";
  subagents: "native" | "lossy" | "none" | "unknown";
  liveHooks: boolean;
}
```

The declaration is used for two things: the UI matrix and the loss report. It must be conservative. If a format changes and a field disappears, lower the capability rather than silently dropping data.

## Scan pipeline

1. Load `~/.agentferry/config.json`, resolve `AGENTFERRY_HOME`, disabled agents and custom sources.
2. Build an `AdapterContext` with `home`, `platform`, `env`, `config`, `now`.
3. Run adapters with bounded concurrency (default 3), each isolated in `try/catch`.
4. For each parsed session, compute project info (`git remote`, branch), counts, and a capped `searchText` (14k chars).
5. Redact strings before they enter `searchText` or any exported artifact.
6. Deduplicate by `id`; prefer the newest/largest record.
7. Atomically replace `index.json` and keep existing provenance links.

Adapters must tolerate:

- files being appended while read (partial last line),
- malformed JSONL lines,
- missing cwd (decode project slug as a fallback, but header is authoritative),
- sub-agent transcript trees (skip or mark `sidechain`),
- duplicate message records between a native message and an event mirror (Codex, Copilot).

## Index and search

`index.json` contains session metadata and redacted search text, not full transcripts. The detail view parses the source on demand.

Search is BM25-ish scoring over title + search text:

- Latin tokens with light separator splitting;
- CJK runs indexed as unigrams and bigrams;
- title matches boosted;
- exact phrase bonus;
- snippets built around the first matching token.

This keeps scanning and search dependency-free. A SQLite FTS5 backend is a planned option, not a requirement.

## Migration pipeline

```text
source id
   │
   ├─ store.find(id)            → SessionMeta
   ├─ adapter.load(...)         → Session (full events)
   ├─ redact if configured
   ├─ analyzeLoss(session, target, mode)
   │
   ├─ mode = native?  ──► writer target (Claude / Codex)
   │                         └─ create new UUID, new file, 0600
   │
   └─ mode = handoff? ──► buildHandoff()
                             ├─ packet .md + .json
                             └─ one-turn session for Claude/Codex (optional)
   │
   ├─ record MigrationLink in index.json
   └─ return resume command + target path + loss report
```

### Fork semantics

A ferry is a **fork**, not a move:

- source file is opened read-only;
- target receives a new session id;
- provenance is stored in AgentFerry’s index, not injected into the target transcript;
- the UI shows outgoing/incoming links.

The test suite hashes the source before and after a native ferry to enforce this invariant.

### Native writers

**Claude Code** (`src/writers/claude-code.ts`)

- directory: `~/.claude/projects/<encoded-cwd>/`
- file: `<new-uuid>.jsonl`
- summary line + chained `parentUuid` records
- user messages, assistant text, signed thinking blocks, `tool_use`, `tool_result`
- unsigned thinking is omitted (not replayable)
- resume: `claude --resume <uuid>` from the target cwd

**Codex** (`src/writers/codex.ts`)

- directory: `~/.codex/sessions/YYYY/MM/DD/`
- file: `rollout-<timestamp>-<uuid>.jsonl`
- `session_meta`, `turn_context`, `response_item` messages, reasoning summaries, `function_call`, `function_call_output`, mirrored `event_msg` user/agent messages
- resume: `codex resume <uuid>`

Both writers are marked best-effort because the formats are internal. The capability matrix and README say so.

### Handoff fallback

`buildHandoff` produces:

- provenance (agent, project, branch, model, source path);
- original request;
- files touched;
- open threads extracted from recent text (TODO / next steps / Chinese equivalents);
- a recent-event transcript within a 26k character budget;
- explicit instructions for the receiving agent (“inspect the repository before editing”).

It writes Markdown + a machine-readable JSON packet. For Claude/Codex it can additionally create a one-turn native session containing the packet, so the user still has something to `resume`.

## Loss scoring

The score is a weighted share of event families that survive with meaning intact. It is a communication device, not a theorem.

- messages are the baseline;
- tools/results are weighted next;
- thinking, images, file edits, approvals and sub-agents carry smaller weights;
- native support gets full credit, “lossy” partial credit, “none” zero;
- handoff mode discounts messages by the fraction that fits in the packet and marks tools/results as summaries.

Every report lists `preserved`, `lossy`, `lost`, and notes. The UI shows it before the confirm button.

## Security boundary

- The service binds to `127.0.0.1` and checks the `Host` header.
- The desktop shell loads only the local URL; external links open in the system browser.
- No telemetry, no remote fonts, no external scripts.
- Agent stores are opened read-only; SQLite readers do not write.
- Redaction runs before index/export/migration, but it is pattern-based and can miss secrets. See [PRIVACY.md](PRIVACY.md).

## Extension points

1. **New adapter** — implement the interface, add fixture tests, declare honest capabilities.
2. **New writer** — only after the target format is verified against a real installation; add a round-trip test.
3. **Custom source** — configuration-only heuristic reader for long-tail agents.
4. **Hooks** — planned: prefer official event hooks for live sync; file parsing remains the backfill path.
5. **FTS5 / embeddings** — optional index backends behind the same query API.

## Failure modes to design for

- A store is locked or being written: read-only open, tolerate partial lines, skip.
- A format version changes: lower the capability, keep the adapter from crashing.
- A target writer is wrong: never touch the source; return a clear error; handoff remains available.
- Index is stale or deleted: `scan` rebuilds it; provenance links are lost only if `index.json` is deleted.
- A secret slips through redaction: local-only by default; users can delete `~/.agentferry` and handoff files.
