import os from "node:os";
import path from "node:path";
import { mkdtemp, writeFile } from "node:fs/promises";
import type { AdapterContext, Config } from "../src/types.js";
import { DEFAULT_CONFIG } from "../src/config.js";
import { scanAll, type ScanResult } from "../src/indexer.js";
import { editorUserDirs } from "../src/paths.js";
import { ensureDir } from "../src/util.js";

process.env.AGENTFERRY_NO_GIT = "1";

export async function tmpHome(prefix = "ferry-test-"): Promise<string> {
  return mkdtemp(path.join(os.tmpdir(), prefix));
}

export function testCtx(home: string, config: Partial<Config> = {}): AdapterContext {
  const env: Record<string, string | undefined> = {
    ...process.env,
    HOME: home,
    USERPROFILE: home,
    XDG_CONFIG_HOME: path.join(home, ".config"),
    XDG_DATA_HOME: path.join(home, ".local", "share"),
    APPDATA: path.join(home, "AppData", "Roaming"),
    LOCALAPPDATA: path.join(home, "AppData", "Local"),
    CLAUDE_CONFIG_DIR: path.join(home, ".claude"),
    CODEX_HOME: path.join(home, ".codex"),
    DSH_HOME: path.join(home, ".dsh"),
    PI_CODING_AGENT_DIR: path.join(home, ".pi", "agent"),
    QWEN_HOME: path.join(home, ".qwen"),
    KIMI_CODE_HOME: path.join(home, ".kimi-code"),
    GEMINI_DIR: path.join(home, ".gemini"),
    COPILOT_HOME: path.join(home, ".copilot"),
    OPENCODE_DATA_DIR: path.join(home, ".local", "share", "opencode"),
    CRUSH_GLOBAL_DATA: path.join(home, ".crush-data"),
    GOOSE_PATH_ROOT: path.join(home, "goose-root"),
    KIMI_SHARE_DIR: undefined,
    AGENTFERRY_HOME: path.join(home, ".agentferry"),
  };
  return {
    home,
    platform: process.platform,
    env,
    config: {
      ...DEFAULT_CONFIG,
      dataDir: path.join(home, ".agentferry"),
      ...config,
    },
    now: new Date("2026-11-30T12:00:00.000Z"),
  };
}

export async function write(file: string, content: string): Promise<void> {
  await ensureDir(path.dirname(file));
  await writeFile(file, content, "utf8");
}

export async function writeJson(file: string, value: unknown): Promise<void> {
  await write(file, JSON.stringify(value, null, 2));
}

export async function writeJsonl(file: string, rows: unknown[]): Promise<void> {
  await write(file, rows.map((row) => JSON.stringify(row)).join("\n") + "\n");
}

export async function scanAgent(ctx: AdapterContext, agent: string): Promise<ScanResult> {
  return scanAll(ctx, { agents: [agent], concurrency: 1 });
}

export function userDir(ctx: AdapterContext, app: string): string {
  const dirs = editorUserDirs(ctx, [app]);
  return dirs[0]!;
}

export async function sqlite(
  file: string,
  statements: Array<{ sql: string; params?: unknown[] }>,
): Promise<void> {
  await ensureDir(path.dirname(file));
  const mod = (await import("node:sqlite")) as unknown as {
    DatabaseSync: new (
      path: string,
    ) => {
      exec(sql: string): void;
      prepare(sql: string): { run(...params: unknown[]): unknown };
      close(): void;
    };
  };
  const db = new mod.DatabaseSync(file);
  try {
    for (const statement of statements) {
      if (statement.params) db.prepare(statement.sql).run(...statement.params);
      else db.exec(statement.sql);
    }
  } finally {
    db.close();
  }
}

/** Minimal Claude Code project store with one rich session. */
export async function setupClaude(home: string, title = "Ferry sessions") {
  const dir = path.join(home, ".claude", "projects", "D--work-demo");
  const id = "11111111-1111-4111-8111-111111111111";
  const file = path.join(dir, `${id}.jsonl`);
  await writeJsonl(file, [
    {
      type: "summary",
      summary: title,
      leafUuid: "m2",
    },
    {
      parentUuid: null,
      isSidechain: false,
      userType: "external",
      cwd: "/work/demo",
      sessionId: id,
      version: "2.1.0",
      gitBranch: "feat/demo",
      type: "user",
      message: { role: "user", content: "Please add a handoff report to the migration tool." },
      uuid: "m1",
      timestamp: "2026-11-30T09:00:00.000Z",
    },
    {
      parentUuid: "m1",
      isSidechain: false,
      userType: "external",
      cwd: "/work/demo",
      sessionId: id,
      version: "2.1.0",
      gitBranch: "feat/demo",
      type: "assistant",
      message: {
        id: "msg_1",
        type: "message",
        role: "assistant",
        model: "claude-sonnet-4-5",
        content: [
          { type: "thinking", thinking: "A loss report makes the migration honest.", signature: "sig-1" },
          { type: "text", text: "I will add a continuity report before writing anything." },
          { type: "tool_use", id: "toolu_1", name: "Read", input: { path: "src/migrate.ts" } },
        ],
        usage: { input_tokens: 120, output_tokens: 40 },
      },
      uuid: "m2",
      timestamp: "2026-11-30T09:00:05.000Z",
    },
    {
      parentUuid: "m2",
      isSidechain: false,
      userType: "external",
      cwd: "/work/demo",
      sessionId: id,
      version: "2.1.0",
      gitBranch: "feat/demo",
      type: "user",
      message: {
        role: "user",
        content: [{ type: "tool_result", tool_use_id: "toolu_1", content: "export function migrate() {}" }],
      },
      uuid: "m3",
      timestamp: "2026-11-30T09:00:06.000Z",
    },
  ]);
  return { id, file, dir };
}

/** Minimal Codex rollout with a user/assistant turn and one tool call. */
export async function setupCodex(home: string, title = "Codex rollout") {
  const id = "22222222-2222-4222-8222-222222222222";
  const file = path.join(
    home,
    ".codex",
    "sessions",
    "2026",
    "11",
    "30",
    `rollout-2026-11-30T09-00-00-${id}.jsonl`,
  );
  const lines = [
    {
      timestamp: "2026-11-30T09:00:00.000Z",
      type: "session_meta",
      payload: { id, timestamp: "2026-11-30T09:00:00.000Z", cwd: "/work/codex", cli_version: "0.55.0" },
    },
    {
      timestamp: "2026-11-30T09:00:01.000Z",
      type: "turn_context",
      payload: { cwd: "/work/codex", model: "gpt-5-codex" },
    },
    {
      timestamp: "2026-11-30T09:00:02.000Z",
      type: "response_item",
      payload: { type: "message", role: "user", content: [{ type: "input_text", text: title }] },
    },
    {
      timestamp: "2026-11-30T09:00:03.000Z",
      type: "response_item",
      payload: {
        type: "message",
        role: "assistant",
        content: [{ type: "output_text", text: "I will inspect the rollout schema." }],
      },
    },
    {
      timestamp: "2026-11-30T09:00:04.000Z",
      type: "response_item",
      payload: { type: "function_call", name: "shell", arguments: '{"command":["ls"]}', call_id: "call_1" },
    },
    {
      timestamp: "2026-11-30T09:00:05.000Z",
      type: "response_item",
      payload: { type: "function_call_output", call_id: "call_1", output: "README.md" },
    },
  ];
  await writeJsonl(file, lines);
  return { id, file };
}
