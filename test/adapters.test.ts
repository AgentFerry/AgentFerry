import { test } from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { zstdCompressSync } from "node:zlib";
import {
  scanAgent,
  setupClaude,
  setupCodex,
  sqlite,
  testCtx,
  tmpHome,
  userDir,
  write,
  writeJson,
  writeJsonl,
} from "./helpers.js";

function one(result: Awaited<ReturnType<typeof scanAgent>>, agent: string) {
  const session = result.sessions.find((s) => s.agent === agent);
  assert.ok(session, `expected a session for ${agent}; got ${result.sessions.map((s) => s.agent).join(", ")}`);
  return session;
}

test("claude-code adapter reads summary, thinking, tools and cwd", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const fixture = await setupClaude(home, "Ferry sessions");
  const result = await scanAgent(ctx, "claude-code");
  const session = one(result, "claude-code");
  assert.equal(session.title, "Ferry sessions");
  assert.equal(session.cwd, "/work/demo");
  assert.equal(session.model, "claude-sonnet-4-5");
  assert.equal(session.messageCount, 2);
  assert.equal(session.thinkingCount, 1);
  assert.equal(session.toolCallCount, 1);
  assert.ok(session.id.endsWith(fixture.id));
});

test("codex adapter reads rollout messages and function calls", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const fixture = await setupCodex(home, "Codex rollout");
  const result = await scanAgent(ctx, "codex");
  const session = one(result, "codex");
  assert.equal(session.title, "Codex rollout");
  assert.equal(session.cwd, "/work/codex");
  assert.equal(session.model, "gpt-5-codex");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
  assert.ok(session.id.endsWith(fixture.id));
});

test("codebuddy adapter reuses the claude-like transcript", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const file = path.join(home, ".codebuddy", "projects", "D--work-cb", "cb1.jsonl");
  await writeJsonl(file, [
    { type: "ai-title", title: "CodeBuddy export" },
    { type: "message", role: "user", content: [{ type: "text", text: "hello codebuddy" }], timestamp: 1796000000000 },
    {
      type: "message",
      role: "assistant",
      content: [
        { type: "text", text: "hi" },
        { type: "tool_use", id: "t1", name: "read", input: { path: "a.ts" } },
      ],
      timestamp: 1796000005000,
    },
    { type: "function_call_result", call_id: "t1", output: "ok", timestamp: 1796000006000 },
  ]);
  const result = await scanAgent(ctx, "codebuddy");
  const session = one(result, "codebuddy");
  assert.equal(session.title, "CodeBuddy export");
  assert.ok(session.cwd?.includes("work"));
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
});

test("workbuddy adapter reads projects/*.jsonl", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  await writeJsonl(path.join(home, ".workbuddy", "projects", "D--work-wb", "wb1.jsonl"), [
    { type: "ai-title", title: "WorkBuddy workspace" },
    { type: "message", role: "user", content: "hello workbuddy", timestamp: 1796000000000 },
    { type: "message", role: "assistant", content: "hi", timestamp: 1796000001000 },
  ]);
  const session = one(await scanAgent(ctx, "workbuddy"), "workbuddy");
  assert.equal(session.title, "WorkBuddy workspace");
  assert.equal(session.messageCount, 2);
});

test("droid adapter reads session_start + message records", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  await writeJsonl(path.join(home, ".factory", "sessions", "-work-droid", "d1.jsonl"), [
    { type: "session_start", id: "d1", title: "Droid session", cwd: "/work/droid", timestamp: 1796000000000 },
    { type: "message", message: { role: "user", content: [{ type: "text", text: "hello droid" }] }, timestamp: 1796000001000 },
    { type: "message", message: { role: "assistant", content: [{ type: "text", text: "hi" }] }, timestamp: 1796000002000 },
  ]);
  const session = one(await scanAgent(ctx, "droid"), "droid");
  assert.equal(session.title, "Droid session");
  assert.equal(session.cwd, "/work/droid");
  assert.equal(session.messageCount, 2);
});

test("pi adapter reads JSONL session trees", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  await writeJsonl(path.join(home, ".pi", "agent", "sessions", "--work-pi--", "2026_p1.jsonl"), [
    { type: "session", version: 3, id: "pi-1", timestamp: "2026-11-30T09:00:00.000Z", cwd: "/work/pi" },
    { type: "message", id: "m1", timestamp: "2026-11-30T09:00:01.000Z", message: { role: "user", content: [{ type: "text", text: "hello pi" }] } },
    {
      type: "message",
      id: "m2",
      timestamp: "2026-11-30T09:00:02.000Z",
      message: {
        role: "assistant",
        content: [
          { type: "thinking", thinking: "plan" },
          { type: "text", text: "hi" },
          { type: "toolCall", toolName: "read", input: { path: "x" }, toolCallId: "t1" },
        ],
      },
    },
  ]);
  const session = one(await scanAgent(ctx, "pi"), "pi");
  assert.equal(session.title, "hello pi");
  assert.equal(session.cwd, "/work/pi");
  assert.equal(session.messageCount, 2);
  assert.equal(session.thinkingCount, 1);
  assert.equal(session.toolCallCount, 1);
});

test("deepseek-harness adapter reads concatenated payloads and zstd", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const lines = [
    { type: "session", version: 4, id: "session-1", createdAt: 1796000000000, cwd: "/work/dsh" },
    { type: "session/title", seq: 1, time: 1796000001000, data: { title: "DSH session" } },
    { type: "request/header", seq: 2, time: 1796000002000, data: { header: { config: { model: "deepseek-v3" } } } },
    { type: "user/message", seq: 3, time: 1796000003000, data: { text: "hello dsh", source: { kind: "user" } } },
    {
      type: "assistant/message",
      seq: 4,
      time: 1796000004000,
      data: { text: "hi", reasoning: "thinking", usage: { input: 10, output: 5 } },
    },
    { type: "tool/call", seq: 5, time: 1796000005000, data: { name: "bash", input: { command: "ls" }, id: "c1" } },
    { type: "tool/result", seq: 6, time: 1796000006000, data: { callId: "c1", output: "ok" } },
  ];
  const text = lines.map((line) => JSON.stringify(line)).join("\n") + "\n";
  const file = path.join(home, ".dsh", "sessions", "--work-dsh--", "session-1", "session.v4.jsonl.zstd");
  await write(file, "");
  const { writeFile } = await import("node:fs/promises");
  await writeFile(file, zstdCompressSync(Buffer.from(text, "utf8")));
  const session = one(await scanAgent(ctx, "deepseek-harness"), "deepseek-harness");
  assert.equal(session.title, "DSH session");
  assert.equal(session.cwd, "/work/dsh");
  assert.equal(session.model, "deepseek-v3");
  assert.equal(session.messageCount, 2);
  assert.equal(session.thinkingCount, 1);
  assert.equal(session.toolCallCount, 1);
});

test("copilot-cli adapter dedupes toolRequests and execution_start", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const dir = path.join(home, ".copilot", "session-state", "cp1");
  await write(path.join(dir, "workspace.yaml"), "name: Copilot session\ncwd: /work/copilot\n");
  await writeJsonl(path.join(dir, "events.jsonl"), [
    { type: "session.start", timestamp: "2026-11-30T09:00:00.000Z", data: { sessionId: "cp1", context: { cwd: "/work/copilot" }, selectedModel: "claude-fable-5" } },
    { type: "user.message", timestamp: "2026-11-30T09:00:01.000Z", data: { content: "hello copilot" } },
    {
      type: "assistant.message",
      timestamp: "2026-11-30T09:00:02.000Z",
      data: {
        content: "hi",
        reasoningText: "think",
        toolRequests: [{ toolCallId: "t1", name: "read", arguments: { path: "x" } }],
      },
    },
    { type: "tool.execution_start", timestamp: "2026-11-30T09:00:03.000Z", data: { toolCallId: "t1", toolName: "read" } },
    { type: "tool.execution_complete", timestamp: "2026-11-30T09:00:04.000Z", data: { toolCallId: "t1", result: "ok", success: true } },
  ]);
  const session = one(await scanAgent(ctx, "copilot-cli"), "copilot-cli");
  assert.equal(session.title, "Copilot session");
  assert.equal(session.cwd, "/work/copilot");
  assert.equal(session.model, "claude-fable-5");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1, "tool request should not be double counted");
  assert.equal(session.thinkingCount, 1);
});

test("gemini-cli adapter maps project hashes to cwds", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  await writeJson(path.join(home, ".gemini", "projects.json"), { "/work/gem": "h1" });
  await writeJson(path.join(home, ".gemini", "tmp", "h1", "chats", "session-1.json"), {
    sessionId: "g1",
    startTime: "2026-11-30T09:00:00.000Z",
    lastUpdated: "2026-11-30T09:01:00.000Z",
    messages: [
      { id: "m1", type: "user", content: "hello gemini", timestamp: "2026-11-30T09:00:01.000Z" },
      {
        id: "m2",
        type: "gemini",
        content: "hi",
        model: "gemini-2.5-pro",
        timestamp: "2026-11-30T09:00:02.000Z",
        thoughts: [{ subject: "Plan", description: "Inspect" }],
        toolCalls: [{ id: "c1", name: "read", args: { path: "x" }, result: "ok" }],
        tokens: { input: 10, output: 5 },
      },
    ],
  });
  const session = one(await scanAgent(ctx, "gemini-cli"), "gemini-cli");
  assert.equal(session.title, "hello gemini");
  assert.equal(session.cwd, "/work/gem");
  assert.equal(session.model, "gemini-2.5-pro");
  assert.equal(session.messageCount, 2);
  assert.equal(session.thinkingCount, 1);
  assert.equal(session.toolCallCount, 1);
});

test("qwen-code adapter reads Gemini-style parts in Claude-like JSONL", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  await writeJsonl(path.join(home, ".qwen", "projects", "-work-qwen", "chats", "q1.jsonl"), [
    { type: "user", message: { role: "user", parts: [{ text: "hello qwen" }] }, timestamp: "2026-11-30T09:00:00.000Z" },
    {
      type: "assistant",
      message: {
        role: "model",
        model: "qwen3-coder",
        parts: [{ text: "hi" }, { functionCall: { name: "read", args: { path: "x" } } }],
      },
      timestamp: "2026-11-30T09:00:01.000Z",
    },
    { type: "custom_title", title: "Qwen session" },
  ]);
  const session = one(await scanAgent(ctx, "qwen-code"), "qwen-code");
  assert.equal(session.title, "Qwen session");
  assert.equal(session.cwd, "/work/qwen");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
});

test("kimi-code adapter reads state.json + wire.jsonl", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const dir = path.join(home, ".kimi-code", "sessions", "ws", "k1");
  await writeJson(path.join(dir, "state.json"), {
    id: "k1",
    title: "Kimi session",
    cwd: "/work/kimi",
    createdAt: "2026-11-30T09:00:00.000Z",
  });
  await writeJsonl(path.join(dir, "agents", "main", "wire.jsonl"), [
    { type: "metadata", time: 1796000000000 },
    { type: "user/message", time: 1796000001000, data: { text: "hello kimi" } },
    { type: "assistant/message", time: 1796000002000, data: { text: "hi" } },
    { type: "tool/call", time: 1796000003000, data: { name: "read", input: { path: "x" }, id: "t1" } },
    { type: "tool/result", time: 1796000004000, data: { callId: "t1", output: "ok" } },
  ]);
  const session = one(await scanAgent(ctx, "kimi-code"), "kimi-code");
  assert.equal(session.title, "Kimi session");
  assert.equal(session.cwd, "/work/kimi");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
});

test("opencode adapter reads session/message/part JSON stores", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const root = path.join(home, ".local", "share", "opencode", "storage");
  await writeJson(path.join(root, "session", "proj", "s1.json"), {
    id: "s1",
    directory: "/work/oc",
    title: "OpenCode session",
    time: { created: 1796000000000, updated: 1796000009000 },
  });
  await writeJson(path.join(root, "message", "s1", "m1.json"), {
    id: "m1",
    sessionID: "s1",
    role: "user",
    time: { created: 1796000001000 },
  });
  await writeJson(path.join(root, "part", "m1", "p1.json"), { id: "p1", messageID: "m1", type: "text", text: "hello oc" });
  await writeJson(path.join(root, "message", "s1", "m2.json"), {
    id: "m2",
    sessionID: "s1",
    role: "assistant",
    time: { created: 1796000002000 },
    modelID: "claude-sonnet-4-5",
    providerID: "anthropic",
  });
  await writeJson(path.join(root, "part", "m2", "p2.json"), { id: "p2", messageID: "m2", type: "text", text: "hi" });
  await writeJson(path.join(root, "part", "m2", "p3.json"), {
    id: "p3",
    messageID: "m2",
    type: "tool",
    tool: "read",
    callID: "c1",
    state: { status: "completed", input: { path: "x" }, output: "ok" },
  });
  const session = one(await scanAgent(ctx, "opencode"), "opencode");
  assert.equal(session.title, "OpenCode session");
  assert.equal(session.cwd, "/work/oc");
  assert.equal(session.model, "anthropic/claude-sonnet-4-5");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
});

test("cline adapter reads task history and environment cwd", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const task = path.join(
    userDir(ctx, "Code"),
    "globalStorage",
    "saoudrizwan.claude-dev",
    "tasks",
    "1759000000000",
  );
  await writeJson(path.join(task, "api_conversation_history.json"), [
    { role: "user", content: [{ type: "text", text: "Fix the CI cache" }] },
    {
      role: "assistant",
      content: [
        { type: "text", text: "I will inspect it." },
        { type: "tool_use", id: "t1", name: "read", input: { path: "ci.yml" } },
      ],
    },
  ]);
  await writeJson(path.join(task, "ui_messages.json"), [
    {
      ts: 1796000000000,
      type: "say",
      say: "text",
      text: "# Current Working Directory (/work/cline)\nSome environment details",
    },
    {
      ts: 1796000005000,
      type: "say",
      say: "api_req_started",
      text: '{"tokensIn":10,"tokensOut":5,"cacheReads":2,"modelId":"claude-sonnet-4-5"}',
    },
  ]);
  const session = one(await scanAgent(ctx, "cline"), "cline");
  assert.equal(session.title, "Fix the CI cache");
  assert.equal(session.cwd, "/work/cline");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
  assert.equal(session.tokens?.input, 10);
});

test("continue adapter reads sessions/*.json", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  await writeJson(path.join(home, ".continue", "sessions", "c1.json"), {
    sessionId: "c1",
    title: "Continue session",
    workspaceDirectory: "/work/continue",
    history: [
      { message: { role: "user", content: "hello continue" } },
      { message: { role: "assistant", content: [{ type: "text", text: "hi" }] } },
    ],
  });
  const session = one(await scanAgent(ctx, "continue"), "continue");
  assert.equal(session.title, "Continue session");
  assert.equal(session.cwd, "/work/continue");
  assert.equal(session.messageCount, 2);
});

test("aider adapter splits markdown chat history", async () => {
  const home = await tmpHome();
  const repo = path.join(home, "projects", "repo");
  const ctx = testCtx(home, { scanRoots: [path.join(home, "projects")] });
  await write(
    path.join(repo, ".aider.chat.history.md"),
    [
      "# aider chat started at 2026-11-30 09:00:00",
      "",
      "> Fix the cache bug",
      "",
      "I will inspect the cache.",
      "#### src/cache.ts",
      "",
    ].join("\n"),
  );
  const session = one(await scanAgent(ctx, "aider"), "aider");
  assert.match(session.title, /Fix the cache bug/);
  assert.equal(session.cwd, repo);
  assert.ok(session.messageCount >= 2);
  assert.equal(session.fileEditCount, 1);
});

test("goose adapter reads the SQLite session store", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const db = path.join(home, "goose-root", "data", "sessions", "sessions.db");
  await sqlite(db, [
    {
      sql: "CREATE TABLE sessions (id TEXT PRIMARY KEY, name TEXT, description TEXT, working_dir TEXT, created_at TEXT, updated_at TEXT, provider_name TEXT, model_config_json TEXT)",
    },
    {
      sql: "CREATE TABLE messages (id INTEGER PRIMARY KEY AUTOINCREMENT, session_id TEXT, role TEXT, content_json TEXT, created_timestamp TEXT)",
    },
    {
      sql: "INSERT INTO sessions VALUES (?,?,?,?,?,?,?,?)",
      params: [
        "g1",
        "Goose session",
        null,
        "/work/goose",
        "2026-11-30T09:00:00.000Z",
        "2026-11-30T09:01:00.000Z",
        "anthropic",
        '{"provider":"anthropic","model":"claude-sonnet-4-5"}',
      ],
    },
    {
      sql: "INSERT INTO messages (session_id, role, content_json, created_timestamp) VALUES (?,?,?,?)",
      params: ["g1", "user", '[{"type":"text","text":"hello goose"}]', "2026-11-30T09:00:01.000Z"],
    },
    {
      sql: "INSERT INTO messages (session_id, role, content_json, created_timestamp) VALUES (?,?,?,?)",
      params: [
        "g1",
        "assistant",
        '[{"type":"text","text":"hi"},{"type":"toolRequest","id":"t1","name":"read","arguments":{"path":"x"}}]',
        "2026-11-30T09:00:02.000Z",
      ],
    },
  ]);
  const session = one(await scanAgent(ctx, "goose"), "goose");
  assert.equal(session.title, "Goose session");
  assert.equal(session.cwd, "/work/goose");
  assert.equal(session.model, "anthropic/claude-sonnet-4-5");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
});

test("crush adapter reads per-project SQLite databases", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const project = path.join(home, "projects", "crush-app");
  const db = path.join(project, ".crush", "crush.db");
  await writeJson(path.join(home, ".crush-data", "projects.json"), {
    projects: [{ path: project, data_dir: ".crush" }],
  });
  await sqlite(db, [
    {
      sql: "CREATE TABLE sessions (id TEXT PRIMARY KEY, parent_session_id TEXT, title TEXT, message_count INTEGER, prompt_tokens INTEGER, completion_tokens INTEGER, cost REAL, updated_at INTEGER, created_at INTEGER)",
    },
    {
      sql: "CREATE TABLE messages (id TEXT PRIMARY KEY, session_id TEXT, role TEXT, parts TEXT, model TEXT, created_at INTEGER, updated_at INTEGER)",
    },
    {
      sql: "INSERT INTO sessions VALUES (?,?,?,?,?,?,?,?,?)",
      params: ["s1", null, "Crush session", 2, 10, 5, 0.01, 1796000009, 1796000000],
    },
    {
      sql: "INSERT INTO messages VALUES (?,?,?,?,?,?,?)",
      params: [
        "m1",
        "s1",
        "user",
        JSON.stringify([{ type: "text", data: { text: "hello crush" } }]),
        null,
        1796000001,
        1796000001,
      ],
    },
    {
      sql: "INSERT INTO messages VALUES (?,?,?,?,?,?,?)",
      params: [
        "m2",
        "s1",
        "assistant",
        JSON.stringify([
          { type: "text", data: { text: "hi" } },
          { type: "tool_call", data: { name: "read", input: { path: "x" }, id: "c1" } },
          { type: "tool_result", data: { call_id: "c1", output: "ok" } },
        ]),
        "claude-sonnet-4-5",
        1796000002,
        1796000002,
      ],
    },
  ]);
  const session = one(await scanAgent(ctx, "crush"), "crush");
  assert.equal(session.title, "Crush session");
  assert.equal(session.cwd, project);
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
});

test("zed adapter decodes zstd thread blobs", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const db = path.join(home, ".local", "share", "zed", "threads", "threads.db");
  const thread = {
    thread: {
      title: "Zed thread",
      folder_paths: ["/work/zed"],
      messages: [
        { User: { content: [{ Text: "hello zed" }] } },
        {
          Assistant: {
            content: [
              { Text: "hi" },
              { ToolUse: { id: "t1", name: "read", input: { path: "x" } } },
            ],
          },
        },
      ],
    },
  };
  const blob = zstdCompressSync(Buffer.from(JSON.stringify(thread), "utf8"));
  await sqlite(db, [
    {
      sql: "CREATE TABLE threads (id TEXT PRIMARY KEY, summary TEXT, updated_at INTEGER, created_at INTEGER, data_type TEXT, data BLOB, parent_id TEXT, folder_paths TEXT)",
    },
    {
      sql: "INSERT INTO threads VALUES (?,?,?,?,?,?,?,?)",
      params: ["t1", "Zed thread", 1796000002000, 1796000000000, "zstd", blob, null, '["/work/zed"]'],
    },
  ]);
  const session = one(await scanAgent(ctx, "zed"), "zed");
  assert.equal(session.title, "Zed thread");
  assert.equal(session.cwd, "/work/zed");
  assert.equal(session.messageCount, 2);
  assert.equal(session.toolCallCount, 1);
});

test("cursor adapter reads composer data from state.vscdb", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const user = userDir(ctx, "Cursor");
  const ws = path.join(user, "workspaceStorage", "ws1");
  const cwd = path.join(home, "cursor-project");
  await writeJson(path.join(ws, "workspace.json"), { folder: pathToFileURL(cwd).href });
  await sqlite(path.join(ws, "state.vscdb"), [
    { sql: "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)" },
    {
      sql: "INSERT INTO ItemTable VALUES (?,?)",
      params: [
        "composerData",
        JSON.stringify({
          allComposers: [
            {
              composerId: "c1",
              name: "Cursor composer",
              createdAt: 1796000000000,
              lastUpdatedAt: 1796000001000,
              conversation: [
                { type: 1, text: "hello cursor" },
                { type: 2, text: "hi" },
              ],
            },
          ],
        }),
      ],
    },
  ]);
  const session = one(await scanAgent(ctx, "cursor"), "cursor");
  assert.equal(session.title, "Cursor composer");
  assert.equal(session.cwd, cwd);
  assert.equal(session.messageCount, 2);
});

test("vscode-chat adapter reads chatSessions JSON", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const user = userDir(ctx, "Code");
  const ws = path.join(user, "workspaceStorage", "ws1");
  const cwd = path.join(home, "vscode-project");
  await writeJson(path.join(ws, "workspace.json"), { folder: pathToFileURL(cwd).href });
  await writeJson(path.join(ws, "chatSessions", "chat1.json"), {
    sessionId: "chat1",
    chatTitle: "VS Code chat",
    requests: [
      {
        message: { text: "hello vscode" },
        response: [{ value: "hi" }],
        timestamp: 1796000000000,
      },
    ],
  });
  const session = one(await scanAgent(ctx, "vscode-chat"), "vscode-chat");
  assert.equal(session.title, "VS Code chat");
  assert.equal(session.cwd, cwd);
  assert.equal(session.messageCount, 2);
});

test("custom sources are indexed without a bespoke adapter", async () => {
  const home = await tmpHome();
  const file = path.join(home, "custom", "session.json");
  await writeJson(file, {
    title: "Custom session",
    cwd: "/work/custom",
    messages: [
      { role: "user", content: "hello custom" },
      { role: "assistant", content: "hi" },
    ],
  });
  const ctx = testCtx(home, {
    customSources: [{ id: "myagent", name: "My Agent", path: file, format: "json" }],
  });
  const result = await scanAgent(ctx, "custom");
  assert.equal(result.sessions.length, 1);
  assert.equal(result.sessions[0]!.agent, "myagent");
  assert.equal(result.sessions[0]!.title, "Custom session");
  assert.equal(result.sessions[0]!.messageCount, 2);
});
