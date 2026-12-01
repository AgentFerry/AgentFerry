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
  parseContent,
  readCompressedJsonl,
  timeAt,
  type Collector,
} from "./base.js";
import { extractText, parseTime, statSafe, walkFiles } from "../util.js";

const def = agentDef("deepseek-harness")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function dshHome(ctx: AdapterContext): string {
  return ctx.env.DSH_HOME ?? path.join(ctx.home, ".dsh");
}

function versionOf(file: string): number {
  const m = path.basename(file).match(/session\.v(\d+)\.jsonl/);
  return m ? Number(m[1]) : 0;
}

function addUsage(c: Collector, usage: unknown) {
  const u = asObj(usage);
  if (!u) return;
  const input = Number(u.input ?? u.input_tokens ?? u.prompt_tokens ?? 0) || 0;
  const output = Number(u.output ?? u.output_tokens ?? u.completion_tokens ?? 0) || 0;
  const cached = Number(u.cached ?? u.cached_tokens ?? u.cache_read ?? 0) || 0;
  if (!input && !output && !cached) return;
  c.tokens ??= {};
  c.tokens.input = (c.tokens.input ?? 0) + input;
  c.tokens.output = (c.tokens.output ?? 0) + output;
  if (cached) c.tokens.cached = (c.tokens.cached ?? 0) + cached;
}

export async function parseDshFile(ctx: AdapterContext, file: string): Promise<Session> {
  const c = collector();
  let sessionId = path.basename(path.dirname(file)) || "dsh-session";
  let cwd: string | undefined;
  let model: string | undefined;
  let title: string | undefined;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let bad = 0;

  const records = await readCompressedJsonl(file);
  for (const rec of records) {
    const type = String(rec.type ?? "");
    const data = asObj(rec.data) ?? rec;
    const at = timeAt(rec.time ?? rec.timestamp ?? rec.createdAt) ?? undefined;
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    try {
      if (type === "session") {
        sessionId = String(rec.id ?? sessionId);
        if (typeof rec.cwd === "string") cwd = rec.cwd;
        createdAt = createdAt ?? parseTime(rec.createdAt);
        if (typeof rec.title === "string" && rec.title) title = rec.title;
        continue;
      }
      if (type === "session/title") {
        const t = data.title ?? data.text ?? rec.title;
        if (typeof t === "string" && t.trim()) title = t.trim();
        continue;
      }
      if (type === "request/header") {
        const header = asObj(data.header) ?? data;
        const config = asObj(header.config) ?? header;
        const m = config.model ?? header.model ?? config.modelId;
        if (typeof m === "string") model = m;
        continue;
      }
      if (type === "user/message") {
        const source = asObj(data.source);
        if (source && source.kind && source.kind !== "user") continue;
        const content = data.content ?? data.parts ?? data.message ?? data.text;
        const role = "user" as const;
        if (typeof content === "string") {
          addMessage(c, { at }, role, content);
        } else {
          const parsed = parseContent(c, content, role, { at });
          addMessage(c, { at }, role, parsed.text, parsed.images);
        }
        continue;
      }
      if (type === "assistant/message") {
        const reasoning = data.reasoning ?? data.reasoningText;
        if (typeof reasoning === "string") addThinking(c, { at }, reasoning);
        const content = data.content ?? data.parts ?? data.text ?? data.message;
        if (typeof content === "string") {
          addMessage(c, { at, model }, "assistant", content);
        } else {
          const parsed = parseContent(c, content, "assistant", { at, model });
          addMessage(c, { at, model }, "assistant", parsed.text, parsed.images);
        }
        addUsage(c, data.usage ?? data.tokens);
        continue;
      }
      if (type === "assistant/chunk" || type === "text-chunks" || type === "assistant/attempt") {
        continue;
      }
      if (type === "tool/call" || type === "tool/call/start") {
        addToolCall(
          c,
          { at },
          String(data.name ?? data.toolName ?? data.tool ?? "tool"),
          data.input ?? data.arguments ?? data.args,
          String(data.id ?? data.callId ?? data.call_id ?? ""),
        );
        continue;
      }
      if (type === "tool/result") {
        const output = data.output ?? data.result ?? data.content ?? data.message;
        addToolResult(
          c,
          { at },
          String(data.callId ?? data.call_id ?? data.toolCallId ?? data.id ?? ""),
          typeof output === "string" ? output : extractText(output),
          data.isError === true || data.is_error === true,
        );
        continue;
      }      if (type === "compaction" || type === "session/compaction") {
        addCompaction(c, { at }, String(data.summary ?? data.text ?? ""));
      }
    } catch {
      bad++;
    }
  }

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
    warnings: bad ? [`${bad} unparseable events skipped`] : undefined,
  });
}

/** Picks the newest generation per session directory. */
async function discoverDshFiles(root: string): Promise<string[]> {
  const best = new Map<string, string>();
  for await (const file of walkFiles(root, {
    maxDepth: 6,
    maxFiles: 20000,
    match: (name) => /^session(\.v\d+)?\.jsonl(\.zstd|\.zst)?$/.test(name),
  })) {
    const dir = path.dirname(file);
    const current = best.get(dir);
    if (!current) {
      best.set(dir, file);
      continue;
    }
    const v = versionOf(file);
    const cv = versionOf(current);
    if (v > cv || (v === cv && /\.zst/.test(file) && !/\.zst/.test(current))) {
      best.set(dir, file);
    }
  }
  return [...best.values()];
}

export const dshAdapter: Adapter = {
  def,
  async detect(ctx) {
    return detectPaths([path.join(dshHome(ctx), "sessions")], {
      match: /^session(\.v\d+)?\.jsonl(\.zstd|\.zst)?$/,
      maxDepth: 6,
      maxFiles: 8000,
    });
  },
  async scan(ctx) {
    const root = path.join(dshHome(ctx), "sessions");
    if (!(await statSafe(root))) return [];
    const out: Session[] = [];
    for (const file of await discoverDshFiles(root)) {
      const st = await statSafe(file);
      if (!st || st.size > ctx.config.maxFileMb * 1024 * 1024) continue;
      try {
        out.push(await parseDshFile(ctx, file));
      } catch {
        // skip
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parseDshFile(ctx, ref.sourcePath);
  },
};
