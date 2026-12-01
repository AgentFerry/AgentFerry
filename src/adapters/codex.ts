import path from "node:path";
import type {
  Adapter,
  AdapterContext,
  Session,
  SessionRef,
} from "../types.js";
import { agentDef } from "../registry.js";
import { codexDir } from "../paths.js";
import {
  addMessage,
  addThinking,
  addToolCall,
  addToolResult,
  collector,
  detectPaths,
  finalizeSession,
  normalizeRole,
  parseContent,
  readJsonlObjects,
  timeAt,
  type Collector,
} from "./base.js";
import { parseTime, statSafe, walkFiles } from "../util.js";

const def = agentDef("codex")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function codexRoots(ctx: AdapterContext): string[] {
  return [path.join(codexDir(ctx), "sessions")];
}

function parseArguments(value: unknown): unknown {
  if (typeof value !== "string") return value;
  try {
    return JSON.parse(value);
  } catch {
    return value;
  }
}

function addUsage(c: Collector, info: unknown) {
  const i = asObj(info);
  if (!i) return;
  const total = asObj(i.total_token_usage) ?? asObj(i.totalTokenUsage) ?? i;
  const input = Number(total.input_tokens ?? total.inputTokens ?? 0) || 0;
  const output = Number(total.output_tokens ?? total.outputTokens ?? 0) || 0;
  const cached = Number(total.cached_input_tokens ?? total.cached ?? 0) || 0;
  if (!input && !output && !cached) return;
  c.tokens ??= {};
  c.tokens.input = Math.max(c.tokens.input ?? 0, input);
  c.tokens.output = Math.max(c.tokens.output ?? 0, output);
  if (cached) c.tokens.cached = Math.max(c.tokens.cached ?? 0, cached);
}

export async function parseCodexFile(
  ctx: AdapterContext,
  file: string,
): Promise<Session> {
  const c = collector();
  let sessionId = path.basename(file).replace(/\.jsonl$/, "");
  const uuid = file.match(/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\.jsonl$/i);
  if (uuid) sessionId = uuid[1]!;
  let cwd: string | undefined;
  let model: string | undefined;
  let title: string | undefined;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let sidechain = false;
  let lastUser = "";
  let lastAssistant = "";

  const pushMessage = (role: "user" | "assistant", text: string, at?: string) => {
    const cleaned = text.trim();
    if (!cleaned) return;
    if (role === "user" && cleaned === lastUser) return;
    if (role === "assistant" && cleaned === lastAssistant) return;
    if (role === "user") lastUser = cleaned;
    else lastAssistant = cleaned;
    addMessage(c, { at }, role, cleaned);
  };

  for await (const rec of readJsonlObjects(file)) {
    const type = String(rec.type ?? "");
    const at = timeAt(rec.timestamp ?? rec.time) ?? undefined;
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    const payload = asObj(rec.payload) ?? asObj(rec.data) ?? rec;

    if (type === "session_meta") {
      sessionId = String(payload.id ?? payload.session_id ?? sessionId);
      if (typeof payload.cwd === "string") cwd = payload.cwd;
      createdAt = createdAt ?? parseTime(payload.timestamp ?? payload.created_at);
      if (typeof payload.title === "string" && payload.title) title = payload.title;
      if (payload.parent_thread_id || asObj(payload.source)?.subagent) sidechain = true;
      continue;
    }
    if (type === "turn_context") {
      if (typeof payload.cwd === "string") cwd = payload.cwd;
      if (typeof payload.model === "string") model = payload.model;
      continue;
    }
    if (type === "response_item") {
      const item = payload;
      const itemType = String(item.type ?? "");
      if (itemType === "message") {
        const role = normalizeRole(item.role);
        const parsed = parseContent(c, item.content, role, { at, sidechain });
        pushMessage(role === "assistant" ? "assistant" : "user", parsed.text, at);
      } else if (itemType === "reasoning") {
        const summary = item.summary ?? item.content;
        const text = Array.isArray(summary)
          ? summary
              .map((part) =>
                part && typeof part === "object"
                  ? String((part as Record<string, unknown>).text ?? "")
                  : String(part ?? ""),
              )
              .join("\n")
          : String(summary ?? "");
        addThinking(c, { at, sidechain }, text);
      } else if (itemType === "function_call" || itemType === "custom_tool_call") {
        addToolCall(
          c,
          { at, sidechain },
          String(item.name ?? "tool"),
          parseArguments(item.arguments ?? item.input),
          String(item.call_id ?? item.id ?? ""),
        );
      } else if (
        itemType === "function_call_output" ||
        itemType === "custom_tool_call_output"
      ) {
        addToolResult(
          c,
          { at, sidechain },
          String(item.call_id ?? item.id ?? ""),
          String(item.output ?? item.content ?? ""),
          item.status === "failed" || item.success === false,
        );
      } else if (itemType === "web_search_call") {
        addToolCall(c, { at, sidechain }, "web_search", item.action ?? item.query, String(item.id ?? ""));
      }
      continue;
    }
    if (type === "event_msg") {
      const msgType = String(payload.type ?? "");
      if (msgType === "user_message") {
        pushMessage("user", String(payload.message ?? payload.text ?? ""), at);
      } else if (msgType === "agent_message") {
        pushMessage("assistant", String(payload.message ?? payload.text ?? ""), at);
      } else if (msgType === "agent_reasoning" || msgType === "reasoning") {
        addThinking(c, { at, sidechain }, String(payload.text ?? payload.message ?? ""));
      } else if (msgType === "token_count") {
        addUsage(c, payload.info ?? payload);
      } else if (msgType === "mcp_tool_call_begin" || msgType === "exec_command_begin") {
        const name = String(payload.tool ?? payload.name ?? msgType.replace("_begin", ""));
        addToolCall(c, { at, sidechain }, name, payload.arguments ?? payload.command, String(payload.call_id ?? ""));
      } else if (msgType === "mcp_tool_call_end" || msgType === "exec_command_end") {
        addToolResult(c, { at, sidechain }, String(payload.call_id ?? ""), String(payload.output ?? payload.result ?? ""));
      }
    }
  }

  if (!cwd) cwd = path.basename(path.dirname(file)) === "sessions" ? undefined : undefined;

  return finalizeSession(ctx, {
    agent: def.id,
    externalId: sessionId,
    title,
    cwd,
    createdAt,
    updatedAt,
    model,
    sourcePath: file,
    events: c.events,
    tokens: c.tokens,
  });
}

export const codexAdapter: Adapter = {
  def,
  async detect(ctx) {
    return detectPaths(codexRoots(ctx), { match: /\.jsonl$/i, maxDepth: 6, maxFiles: 8000 });
  },
  async scan(ctx) {
    const maxBytes = ctx.config.maxFileMb * 1024 * 1024;
    const out: Session[] = [];
    for (const root of codexRoots(ctx)) {
      if (!(await statSafe(root))) continue;
      for await (const file of walkFiles(root, {
        maxDepth: 6,
        maxFiles: 12000,
        match: (name) => /\.jsonl$/i.test(name),
      })) {
        const st = await statSafe(file);
        if (!st || st.size === 0 || st.size > maxBytes) continue;
        try {
          out.push(await parseCodexFile(ctx, file));
        } catch {
          // Skip corrupt rollout.
        }
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parseCodexFile(ctx, ref.sourcePath);
  },
};
