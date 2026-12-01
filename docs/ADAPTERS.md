# Adapter guide

An adapter turns one agent’s on-disk session store into AgentFerry’s canonical events. It never writes to the source.

The reference implementation is `src/adapters/codex.ts` (a complete parser for a JSONL rollout) and `src/adapters/pi.ts` (a session tree). The factory implementations show how to share a format across agents.

---

## 1. The contract

```ts
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";

export const myAdapter: Adapter = {
  def: agentDef("my-agent")!,

  async detect(ctx) {
    return detectPaths(roots(ctx), {
      match: /\.jsonl$/i,
      maxDepth: 5,
    });
  },

  async scan(ctx) {
    const out: Session[] = [];
    for (const file of await files(ctx)) {
      try {
        out.push(await parseSession(ctx, file));
      } catch {
        // One corrupt session must not hide the other 500.
      }
    }
    return out;
  },

  async load(ctx, ref: SessionRef) {
    return parseSession(ctx, ref.sourcePath);
  },
};
```

Register it in `src/adapters/index.ts` and add a definition to `src/registry.ts`:

```ts
{
  id: "my-agent",
  name: "My Agent",
  vendor: "Vendor",
  kind: "cli",
  color: "#22c55e",
  status: "experimental",
  capabilities: caps({ thinking: "lossy", tools: "native" }),
  roots: ["~/.my-agent/sessions"],
}
```

An agent appears in `doctor`, the Agents view and the migration target list based on this definition. Do not claim native write unless a writer exists.

---

## 2. Parsing a session

Use the helpers in `src/adapters/base.ts`:

```ts
const c = collector(); // events + tokens + warnings

addMessage(c, { at, id, model }, "user", text, images);
addThinking(c, { at }, thinkingText, signature);
addToolCall(c, { at }, name, input, callId, mcpServer);
addToolResult(c, { at }, callId, output, isError);
addFileEdit(c, { at }, path, diff);
addCompaction(c, { at }, summary);

const session = await finalizeSession(ctx, {
  agent: def.id,
  externalId,       // store id, or hash of the source path
  title,            // optional; otherwise first user message
  cwd,              // header is authoritative
  branch,
  model,
  sourcePath: file,
  events: c.events,
  tokens: c.tokens,
  warnings: c.warnings,
});
```

`finalizeSession` computes `id`, project/git info, counts and the redacted `searchText`. It also normalizes event ordering.

### Field rules

- **externalId** must be stable across scans. Prefer the store’s session id. If none exists, use `hashString(file, 12)`.
- **cwd** comes from the session header, not the directory slug. Slugs are lossy; decode only as a fallback.
- **timestamps** may be seconds or milliseconds; `parseTime` handles both. Fall back to file mtime, not `now`.
- **messages** may be strings, Anthropic blocks, Gemini parts, OpenAI content arrays, or camelCase tool calls. `parseContent` handles the common shapes.
- **sub-agents** must be skipped or marked `sidechain`. Do not count a sub-agent transcript as a separate top-level conversation unless the store genuinely treats it that way.
- **duplicates** happen when a native message is mirrored in an event log. Deduplicate by call id or by comparing the last same-role text.
- **partial writes** are normal. Skip unparseable lines; never throw the whole scan.

### Database-backed adapters

Use `openSqlite(file)` from `src/sqlite.ts`. It prefers `node:sqlite` (WAL-aware) and falls back to `sql.js` for runtimes without it. Open read-only. Never run `UPDATE`, `DELETE` or migrations.

If the runtime falls back to `sql.js`, it sees only the main database file; recent rows still in `-wal` may be missed until the owning agent checkpoints or closes the database. `node:sqlite` (Node 22.5+ / current Electron) avoids this.

For Zed, `src/adapters/zed.ts` decompresses a zstd blob with `decompressZstd` and walks the `SerializedThread` JSON conservatively.

For dsh, `src/adapters/dsh.ts` picks the newest `session.vN.jsonl[.zstd]` generation per directory and uses `fzstd` because the file is a concatenation of independent frames.

### VS Code-family adapters

`src/adapters/vscode.ts` is a shared extractor for `state.vscdb` and `chatSessions/*.json`. Add an app name to the config rather than copying the parser:

```ts
export const cursorAdapter = createVscodeAdapter(agentDef("cursor")!, ["Cursor"]);
```

The store is internal and version-sensitive. Keep the capability read level at `experimental` unless you have tested multiple releases.

---

## 3. Capability declarations

Be pessimistic:

| Field | Meaning |
|---|---|
| `read` | `native`, `structured`, `experimental`, `none` |
| `write` | `native` only if a writer can produce a resumable session |
| `resume` | target supports opening the written session |
| `thinking` | `native`, `lossy`, `none` |
| `tools` | `native`, `lossy`, `none` |
| `images` | almost always `none`; AgentFerry indexes their existence, not bytes |
| `approvals` | runtime state; usually `none` |
| `subagents` | `lossy` unless the target has a real equivalent |
| `liveHooks` | official hooks/events exist (preferred over parsing) |

The loss report uses these fields. Overstating a capability is a bug, not marketing.

---

## 4. Store map

| Agent | Default store | Notes / override |
|---|---|---|
| Claude Code | `~/.claude/projects/<slug>/<uuid>.jsonl` | `CLAUDE_CONFIG_DIR` |
| Codex | `~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl` | `CODEX_HOME`; dedupe `response_item` vs `event_msg` |
| Cursor | `.../Cursor/User/{workspaceStorage,globalStorage}/state.vscdb`, `chatSessions/*.json` | app data on each OS |
| CodeBuddy | `~/.codebuddy/projects/**/*.jsonl` | `CODEBUDDY_CONFIG_DIR`; skip `subagents/` |
| WorkBuddy | `~/.workbuddy/projects/**/*.jsonl` | `WORKBUDDY_CONFIG_DIR` / `WORKBUDDY_HOME`; also `~/.workbuddy-ai` |
| Droid | `~/.factory/sessions/**/*.jsonl` | `FACTORY_DIR` / `FACTORY_HOME_OVERRIDE` |
| DeepSeek Harness | `~/.dsh/sessions/**/session.vN.jsonl[.zstd]` | `DSH_HOME`; concatenated zstd frames |
| Pi | `~/.pi/agent/sessions/**/*.jsonl` | `PI_CODING_AGENT_DIR`, `PI_CODING_AGENT_SESSION_DIR` |
| Qwen Code | `~/.qwen/projects/*/chats/*.jsonl`; legacy `~/.qwen/tmp/*/chats/*` | `QWEN_HOME` |
| Kimi Code | `~/.kimi-code/sessions/*/*/state.json` + `agents/main/wire.jsonl` | `KIMI_CODE_HOME`; legacy `~/.kimi` |
| Gemini CLI | `~/.gemini/tmp/*/chats/*.json` + `projects.json` | `GEMINI_DIR` |
| Copilot CLI | `~/.copilot/session-state/*/events.jsonl` + `workspace.yaml` | `COPILOT_HOME`; dedupe tool requests |
| OpenCode | `<data>/opencode/storage/{session,message,part}` | `OPENCODE_DATA_DIR`, XDG |
| Cline | `<editor>/User/globalStorage/saoudrizwan.claude-dev/tasks/<id>/` | plus `~/.cline/data/tasks` |
| Roo Code | `<editor>/User/globalStorage/rooveterinaryinc.roo-cline/tasks/<id>/` | same shape as Cline |
| Continue | `~/.continue/sessions/*.json` | `CONTINUE_GLOBAL_DIR` |
| Aider | `<scanRoot>/.aider.chat.history.md` | configure `scanRoots` |
| Goose | `$GOOSE_PATH_ROOT/data/sessions/sessions.db`; XDG `goose/sessions/sessions.db` | legacy JSONL fallback |
| Crush | `<project>/.crush/crush.db` | registry at `crush/projects.json` |
| Zed | `.../Zed/threads/threads.db` | zstd JSON blob, SQLite |
| VS Code Chat | `.../Code/User/workspaceStorage/*/chatSessions/*.json` | also globalStorage |
| Windsurf | `.../Windsurf/User/workspaceStorage` | experimental |
| Trae | `.../Trae/User/workspaceStorage` | experimental |
| Qoder | `.../Qoder/User/workspaceStorage` | experimental |
| Kiro | `.../Kiro/User/workspaceStorage` | experimental |
| Antigravity | `.../Antigravity/User/workspaceStorage` | experimental |
| MiMo / Amp / T3 / Devin | detection only | adapter not mapped yet |

Environment variables take precedence over the default home path. On Windows the VS Code-family root is `%APPDATA%\<App>\User`; macOS uses `~/Library/Application Support/<App>/User`; Linux uses `$XDG_CONFIG_HOME/<App>/User`.

---

## 5. Adding a native writer

Only after the target format is verified against a real installation:

1. Create the target session with a **new UUID** and a new file.
2. Write `0600`; never open the source.
3. Keep a parent/provenance link in AgentFerry’s `MigrationLink`, not necessarily in the target transcript.
4. Return a `WriteResult` with `mode: "native"`, target id, path and the exact resume command.
5. Add a round-trip test: write → parse with the target adapter → assert message/tool counts and source hash unchanged.
6. Update `docs/CAPABILITY-MATRIX.md`, README and the registry.
7. If the target format is undocumented, state “best-effort” in the note and UI.

---

## 6. Tests

Every adapter contribution needs a fixture. The test harness creates an isolated home and writes the native store into it:

```ts
const home = await tmpHome();
const ctx = testCtx(home);
await writeJsonl(path.join(home, ".my-agent", "sessions", "s1.jsonl"), [...]);
const result = await scanAgent(ctx, "my-agent");
const session = result.sessions[0]!;
assert.equal(session.title, "Expected title");
assert.equal(session.messageCount, 2);
assert.equal(session.toolCallCount, 1);
```

`test/helpers.ts` provides `tmpHome`, `testCtx`, `write`, `writeJson`, `writeJsonl`, `sqlite`, `userDir`, `setupClaude` and `setupCodex`.

Test:

- the happy path;
- a partial last line;
- a missing cwd;
- a sub-agent directory being skipped;
- deduplication if the store mirrors events;
- SQLite WAL / zstd if applicable.

Run:

```bash
npm test
```

---

## 7. Custom sources (no code)

`~/.agentferry/config.json`:

```json
{
  "customSources": [
    {
      "id": "my-agent",
      "name": "My Agent",
      "path": "~/.my-agent/sessions",
      "format": "jsonl"
    }
  ]
}
```

Formats: `jsonl`, `json`, `markdown`. The parser is heuristic: messages are looked up under `messages`, `history`, `conversation` or `turns` (JSON), or parsed as Claude-like records (JSONL). It is explicitly experimental and should not be used to claim native support.

---

## 8. Pull-request checklist

- [ ] Adapter registered in `src/adapters/index.ts`.
- [ ] Definition and honest capabilities in `src/registry.ts`.
- [ ] Store paths documented above.
- [ ] Fixture test added and passing.
- [ ] `npm run typecheck && npm test` clean.
- [ ] No source writes, no telemetry, no network calls.
- [ ] README / capability matrix updated if coverage changed.
- [ ] If a writer: round-trip test and “best-effort” note.
