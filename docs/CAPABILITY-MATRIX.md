# Capability matrix

AgentFerry's promise is not “everything works everywhere”. The engine decides
what a particular session can do from its source format and the target's
installed version, and the Sessions page shows the options before anything is
written.

## Reading

Every supported agent is **read**, not just detected. How faithfully a store is
mapped depends on the format:

- **native** — a documented, stable format (Claude Code JSONL, Codex rollouts);
- **structured** — an internal format mapped and tested with fixtures
  (OpenCode, Kimi, Grok, Antigravity, …);
- **experimental** — best-effort extraction from an undocumented store (for
  example a VS Code database).

Corrupt or partially written files are tolerated: a session that cannot be
fully decoded is still listed, with what could be read.

## Carrying

| Direction | What happens |
| --- | --- |
| Claude Code, Codex, OpenCode, Grok Build, Pi, oh-my-pi, Raft, Cindy, Qoder → each other | A new native session is written (new ID, parent link); the source is untouched |
| Pi → oh-my-pi | oh-my-pi reads Pi's session file as it is (`omp --fork`); nothing is converted |
| Anything else | An explicit handoff packet (Markdown + JSON) is written for the target to read |

A ferry is a **copy**, not a move: runtime state (approvals, background tasks,
terminal buffers) is not part of a transcript and cannot be carried. The
continuity report says what the copy keeps and what it leaves behind.

## Memory and library

Memory and library writes are per agent: an agent that reads `CLAUDE.md` gets
the managed block there; one that reads `AGENTS.md` or `GEMINI.md` gets it
there. The Library page lists which agents take instructions, MCP servers and
skills, and writes only to those an agent actually reads.

## The exact, current answer

The engine is the source of truth. `agentferry ls` lists the agents on this
machine and their settings; the Sessions page shows each session's carry
options; [engine/docs/subsystems/](../engine/docs/subsystems/) documents the
formats per agent.
