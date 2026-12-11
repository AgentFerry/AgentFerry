# Memory and project continuity

A transcript is not a memory. A session record lets an agent replay what
happened; a memory record lets the next agent know what is still true.

AgentFerry keeps durable project records apart from transcripts — facts,
decisions, conventions and open questions, each with its source and scope — and
writes the project's digest into the target agent's own memory file inside a
managed block (`CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, …). The block is updated in
place; the rest of the file stays the user's.

## Where it lives

Memory is the engine's: [`internal/memory`](../engine/internal/memory/) — one
Markdown store per project with `meta.json`, a journal, dedupe and locking, a
search index, digest and prune. It is exposed to agents through an MCP server and
to the app through the Memory page and `agentferry memory …`.

Sync — WebDAV, S3, Azure Blob or a private GitHub repository — merges memory
record by record between computers
([`internal/davsync`](../engine/internal/davsync/)). Sealed backups carry it too.

## What a ferry carries

When a session is carried into another agent, the ferry can also render the
project's memory digest into the target's memory file. The continuity report
lists what the digest will contain before anything is written, and the managed
block keeps its provenance so a later sync does not make a second copy.

The long-form design — record shape, scopes, digest rules, sync and pruning —
is [engine/docs/subsystems/memory.md](../engine/docs/subsystems/memory.md).
