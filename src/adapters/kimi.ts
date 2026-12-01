import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
import {
  addCompaction,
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
} from "./base.js";
import {
  decodeSlug,
  parseTime,
  readJsonFile,
  statSafe,
  walkFiles,
} from "../util.js";

const def = agentDef("kimi-code")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function kimiRoots(ctx: AdapterContext): string[] {
  const roots = new Set<string>();
  if (ctx.env.KIMI_CODE_HOME) roots.add(ctx.env.KIMI_CODE_HOME);
  roots.add(path.join(ctx.home, ".kimi-code"));
  if (ctx.env.KIMI_SHARE_DIR) roots.add(ctx.env.KIMI_SHARE_DIR);
  roots.add(path.join(ctx.home, ".kimi"));
  return [...roots];
}

function isSubagentState(file: string) {
  return file.replace(/\\/g, "/").includes("/agents/");
}

async function parseWire(
  file: string,
  ctx: AdapterContext,
  externalId: string,
  meta: { title?: string; cwd?: string; model?: string; createdAt?: string },
): Promise<Session> {
  const c = collector();
  let title = meta.title;
  let cwd = meta.cwd;
  let model = meta.model;
  let createdAt = meta.createdAt;
  let updatedAt: string | undefined;
  let bad = 0;

  for await (const raw of readJsonlObjects(file)) {
    const rec = asObj(raw.event) ?? raw;
    const type = String(rec.type ?? "");
    const lower = type.toLowerCase();
    const data = asObj(rec.data) ?? rec;
    const at = timeAt(rec.time ?? rec.timestamp ?? rec.createdAt) ?? undefined;
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    try {
      if (lower === "metadata" || lower === "session" || lower === "session_start") {
        const id = rec.sessionId ?? rec.id ?? data.sessionId ?? data.id;
        if (typeof id === "string" && id) {
          // Directory name is authoritative, but keep a header id as fallback.
        }
        if (typeof data.cwd === "string") cwd = data.cwd;
        if (typeof data.model === "string") model = data.model;
        if (typeof data.title === "string" && data.title) title = data.title;
        continue;
      }
      if (lower.includes("title")) {
        const t = rec.title ?? data.title ?? rec.text ?? data.text;
        if (typeof t === "string" && t.trim()) title = t.trim();
        continue;
      }
      if (lower.includes("reasoning") || lower.includes("thinking")) {
        addThinking(c, { at }, String(rec.text ?? data.text ?? data.reasoning ?? ""));
        continue;
      }
      if (lower.includes("tool") && (lower.includes("call") || lower.includes("invoke"))) {
        addToolCall(
          c,
          { at },
          String(data.name ?? data.toolName ?? rec.name ?? "tool"),
          data.arguments ?? data.args ?? data.input ?? rec.arguments,
          String(data.callId ?? data.call_id ?? data.toolCallId ?? rec.id ?? ""),
        );
        continue;
      }
      if (lower.includes("tool") && (lower.includes("result") || lower.includes("output"))) {
        addToolResult(
          c,
          { at },
          String(data.callId ?? data.call_id ?? data.toolCallId ?? rec.id ?? ""),
          String(data.output ?? data.result ?? data.content ?? ""),
          data.isError === true || data.is_error === true,
        );
        continue;
      }
      if (lower.includes("compact")) {
        addCompaction(c, { at }, String(data.summary ?? data.text ?? ""));
        continue;
      }
      if (lower === "message" || lower.includes("message")) {
        const msg = asObj(rec.message) ?? asObj(data.message) ?? data;
        let role = normalizeRole(msg.role ?? rec.role);
        if (!msg.role && !rec.role) {
          if (/assistant|model|agent/.test(lower)) role = "assistant";
          else if (/user|human/.test(lower)) role = "user";
        }
        const content = msg.content ?? msg.parts ?? rec.content ?? rec.text ?? msg.text;
        if (content == null) continue;
        const parsed = parseContent(c, content, role, { at, model });
        if (parsed.text.trim() || parsed.images) {
          addMessage(c, { at, model }, role, parsed.text, parsed.images);
        }
      }
    } catch {
      bad++;
    }
  }

  return finalizeSession(ctx, {
    agent: def.id,
    externalId,
    title,
    cwd,
    createdAt,
    updatedAt,
    model,
    sourcePath: file,
    events: c.events,
    warnings: bad ? [`${bad} unparseable wire records skipped`] : undefined,
  });
}

export async function parseKimiSession(
  ctx: AdapterContext,
  wireFile: string,
): Promise<Session> {
  const dir = path.dirname(wireFile);
  const sessionDir = path.basename(path.dirname(dir)) === "agents" ? path.dirname(path.dirname(dir)) : dir;
  const statePath = path.join(sessionDir, "state.json");
  const state = (await readJsonFile<Record<string, unknown>>(statePath)) ?? {};
  const externalId = String(state.id ?? state.sessionId ?? path.basename(sessionDir));
  const cwd = typeof state.cwd === "string" ? state.cwd : undefined;
  return parseWire(wireFile, ctx, externalId, {
    title: typeof state.title === "string" ? state.title : undefined,
    cwd,
    model: typeof state.model === "string" ? state.model : undefined,
    createdAt: parseTime(state.createdAt ?? state.created_at),
  });
}

async function discover(ctx: AdapterContext): Promise<{ wire: string; state?: string }[]> {
  const found = new Map<string, { wire: string; state?: string }>();
  for (const root of kimiRoots(ctx)) {
    if (!(await statSafe(root))) continue;
    for await (const file of walkFiles(root, {
      maxDepth: 6,
      maxFiles: 20000,
      match: (name) => name === "state.json" || name === "wire.jsonl",
    })) {
      if (isSubagentState(file)) continue;
      if (path.basename(file) === "state.json") {
        const dir = path.dirname(file);
        const wire = path.join(dir, "agents", "main", "wire.jsonl");
        if (await statSafe(wire)) found.set(wire, { wire, state: file });
      } else {
        const entry = found.get(file) ?? { wire: file };
        found.set(file, entry);
      }
    }
  }
  return [...found.values()];
}

export const kimiAdapter: Adapter = {
  def,
  async detect(ctx) {
    const roots = kimiRoots(ctx);
    const out = await detectPaths(roots, {
      match: /^(state\.json|wire\.jsonl)$/,
      maxDepth: 6,
      maxFiles: 8000,
    });
    return out;
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const entry of await discover(ctx)) {
      const st = await statSafe(entry.wire);
      if (!st || st.size > ctx.config.maxFileMb * 1024 * 1024) continue;
      try {
        out.push(await parseKimiSession(ctx, entry.wire));
      } catch {
        // skip
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parseKimiSession(ctx, ref.sourcePath);
  },
};
