# Capability matrix

AgentFerry’s promise is not “everything works everywhere”. This is the honest map.

**Read** — `native` = mapped from a documented/stable format; `structured` = mapped from an internal format and tested with fixtures; `experimental` = best-effort extraction from an undocumented store; `none` = detected only.

**Write** — `native` means AgentFerry can create a session that the target’s own `resume` can open. Everything else receives a handoff packet (Markdown + JSON), and Claude/Codex can also receive a one-turn session containing that packet.

| Agent | Read | Write | Resume | Thinking | Tools | Images | Approvals | Sub-agents | Status |
|---|---|---|---|---|---|---|---|---|---|
| Claude Code | native | native | ✅ | native | native | lossy | lossy | lossy | stable |
| Codex CLI | native | native | ✅ | lossy | native | none | lossy | none | stable |
| Cursor | structured | — | — | lossy | lossy | none | none | none | beta |
| CodeBuddy | structured | — | — | lossy | native | none | none | lossy | beta |
| WorkBuddy | structured | — | — | lossy | native | none | none | lossy | beta |
| Droid | structured | — | — | lossy | native | none | none | none | beta |
| DeepSeek Harness (dsh) | structured | — | — | lossy | native | none | none | none | beta |
| Pi | structured | — | — | native | native | none | none | lossy | beta |
| Qwen Code | structured | — | — | lossy | native | none | none | lossy | beta |
| Kimi Code | experimental | — | — | lossy | lossy | none | none | lossy | experimental |
| Gemini CLI | structured | — | — | lossy | native | none | none | none | stable |
| Copilot CLI | structured | — | — | lossy | native | none | none | none | beta |
| OpenCode | structured | — | — | native | native | none | none | none | stable |
| Cline | structured | — | — | lossy | native | none | none | none | stable |
| Roo Code | structured | — | — | lossy | native | none | none | none | beta |
| Continue | structured | — | — | lossy | lossy | none | none | none | beta |
| Aider | structured | — | — | lossy | lossy | none | none | none | beta |
| Goose | structured | — | — | native | native | none | none | none | beta |
| Crush | structured | — | — | lossy | native | none | none | none | beta |
| Zed | structured | — | — | lossy | native | none | none | none | beta |
| VS Code Chat | experimental | — | — | lossy | lossy | none | none | none | experimental |
| Windsurf | experimental | — | — | lossy | lossy | none | none | none | experimental |
| Trae | experimental | — | — | lossy | lossy | none | none | none | experimental |
| Qoder | experimental | — | — | lossy | lossy | none | none | none | experimental |
| Kiro | experimental | — | — | lossy | lossy | none | none | none | experimental |
| Antigravity | experimental | — | — | lossy | lossy | none | none | none | experimental |
| MiMo Code | none | — | — | unknown | unknown | unknown | unknown | unknown | detect only |
| Amp | none | — | — | unknown | unknown | unknown | unknown | unknown | detect only |
| T3 Code | none | — | — | unknown | unknown | unknown | unknown | unknown | detect only |
| Devin | none | — | — | unknown | unknown | unknown | unknown | unknown | detect only |
| Custom source | experimental | — | — | lossy | lossy | none | none | none | experimental |

## Resume commands

| Agent | Command |
|---|---|
| Claude Code | `claude --resume <uuid>` from the target working directory |
| Codex | `codex resume <uuid>` |

For handoff-only targets there is no resume command. The result contains the packet path; open it and paste/attach it in the target agent.

## What “lossy” means for each family

- **Thinking** — the text can be carried, but signatures/opaque reasoning state cannot. Codex reasoning summaries are not Anthropic thinking blocks. Pi and OpenCode store reasoning natively, but a target that does not support it still flattens.
- **Tools** — call names and inputs can be copied; tool-output truncation and error semantics vary. A tool call is not re-executed.
- **Images** — AgentFerry indexes the fact that an image existed, not the bytes. Native writers drop images. The loss report counts them.
- **Approvals** — permission/approval state is runtime state, not transcript state. It is not replayed.
- **Sub-agents** — sidechain or child sessions may be flattened or skipped. Claude Code can sometimes keep sidechain metadata; Codex has no equivalent.
- **File edits** — paths are preserved; diffs are best-effort. The receiving agent should inspect `git status` / `git diff`.

## Reading coverage notes

- **Claude Code** — `~/.claude/projects/<encoded-cwd>/<uuid>.jsonl`, including summary, thinking, tool use/results and file snapshots.
- **Codex** — `~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl`; message mirrors are deduplicated.
- **Cursor / VS Code family** — `User/workspaceStorage/*/state.vscdb` and `chatSessions/*.json`; composer JSON is internal and changes.
- **CodeBuddy / WorkBuddy** — Claude-style JSONL under `projects/`; subagent trees are skipped.
- **dsh** — `sessions/<project>/<session>/session.vN.jsonl[.zstd]`; concatenated zstd frames are decoded with `fzstd`.
- **Goose / Crush / Zed** — SQLite; Zed bodies are zstd-compressed JSON.
- **Aider** — Markdown history per repository; requires `scanRoots`.
- **Custom** — heuristic JSON/JSONL/Markdown extraction, configured in `config.json`.

If you need an agent that is not here, read [ADAPTERS.md](ADAPTERS.md). A detect-only row is an invitation, not a promise.
