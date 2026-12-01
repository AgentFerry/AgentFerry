import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
import {
  addCompaction,
  addMessage,
  addThinking,
  collector,
  detectPaths,
  finalizeSession,
  normalizeRole,
  parseContent,
  readJsonlObjects,
  timeAt,
  type Collector,
} from "./base.js";
import { decodeSlug, parseTime, statSafe, walkFiles } from "../util.js";

const def = agentDef("pi")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function piRoots(ctx: AdapterContext): string[] {
  const roots = new Set<string>();
  if (ctx.env.PI_CODING_AGENT_SESSION_DIR) roots.add(ctx.env.PI_CODING_AGENT_SESSION_DIR);
  const agentDir = ctx.env.PI_CODING_AGENT_DIR ?? path.join(ctx.home, ".pi", "agent");
  roots.add(path.join(agentDir, "sessions"));
  roots.add(path.join(ctx.home, ".pi", "sessions"));
  return [...roots];
}

function addUsage(c: Collector, message: Record<string, unknown>) {
  const usage = asObj(message.usage) ?? asObj(message.tokens);
  if (!usage) return;
  const input = Number(usage.input ?? usage.input_tokens ?? usage.inputTokens ?? 0) || 0;
  const output = Number(usage.output ?? usage.output_tokens ?? usage.outputTokens ?? 0) || 0;
  const cached = Number(usage.cacheRead ?? usage.cached ?? usage.cache_read ?? 0) || 0;
  if (!input && !output && !cached) return;
  c.tokens ??= {};
  c.tokens.input = (c.tokens.input ?? 0) + input;
  c.tokens.output = (c.tokens.output ?? 0) + output;
  if (cached) c.tokens.cached = (c.tokens.cached ?? 0) + cached;
}

export async function parsePiFile(ctx: AdapterContext, file: string): Promise<Session> {
  const c = collector();
  let sessionId = path.basename(file).replace(/\.jsonl$/, "").split("_").pop() || path.basename(file, ".jsonl");
  let cwd: string | undefined;
  let model: string | undefined;
  let title: string | undefined;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let bad = 0;

  for await (const rec of readJsonlObjects(file)) {
    const type = String(rec.type ?? "");
    const at = timeAt(rec.timestamp ?? rec.time ?? rec.createdAt) ?? undefined;
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    try {
      if (type === "session") {
        sessionId = String(rec.id ?? sessionId);
        if (typeof rec.cwd === "string") cwd = rec.cwd;
        createdAt = createdAt ?? parseTime(rec.timestamp);
        if (typeof rec.title === "string" && rec.title) title = rec.title;
        continue;
      }
      if (type === "session_info") {
        const name = rec.name ?? rec.title ?? asObj(rec.data)?.name;
        if (typeof name === "string" && name.trim()) title = name.trim();
        continue;
      }
      if (type === "model_change") {
        const m = rec.model ?? rec.modelId ?? asObj(rec.data)?.model;
        if (typeof m === "string") model = m;
        else if (m && typeof m === "object") {
          const obj = m as Record<string, unknown>;
          model = [obj.provider, obj.id ?? obj.model].filter(Boolean).join("/") || model;
        }
        continue;
      }
      if (type === "thinking_level_change" || type === "label" || type === "custom") continue;
      if (type === "compaction") {
        addCompaction(c, { at }, String(rec.summary ?? rec.text ?? ""));
        continue;
      }
      if (type === "branch_summary") {
        addCompaction(c, { at }, String(rec.summary ?? rec.text ?? ""));
        continue;
      }
      if (type === "message") {
        const message = asObj(rec.message) ?? rec;
        const role = normalizeRole(message.role);
        const parsed = parseContent(c, message.content, role, {
          at,
          id: String(rec.id ?? message.id ?? ""),
          sidechain: rec.isSidechain === true,
          model,
        });
        addUsage(c, message);
        if (parsed.text.trim() || parsed.images) {
          addMessage(
            c,
            { at, id: String(rec.id ?? message.id ?? "") || undefined, model },
            role,
            parsed.text,
            parsed.images,
          );
        }
      }
    } catch {
      bad++;
    }
  }

  if (!cwd) {
    const parent = path.basename(path.dirname(file));
    if (parent && parent !== "sessions") cwd = decodeSlug(parent);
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
    warnings: bad ? [`${bad} unparseable records skipped`] : undefined,
  });
}

export const piAdapter: Adapter = {
  def,
  async detect(ctx) {
    return detectPaths(piRoots(ctx), { match: /\.jsonl$/i, maxDepth: 4, maxFiles: 8000 });
  },
  async scan(ctx) {
    const maxBytes = ctx.config.maxFileMb * 1024 * 1024;
    const out: Session[] = [];
    for (const root of piRoots(ctx)) {
      if (!(await statSafe(root))) continue;
      for await (const file of walkFiles(root, {
        maxDepth: 4,
        maxFiles: 12000,
        match: (name) => /\.jsonl$/i.test(name),
      })) {
        const st = await statSafe(file);
        if (!st || st.size === 0 || st.size > maxBytes) continue;
        try {
          out.push(await parsePiFile(ctx, file));
        } catch {
          // ignore
        }
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parsePiFile(ctx, ref.sourcePath);
  },
};
