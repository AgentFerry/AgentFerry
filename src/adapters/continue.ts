import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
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
  timeAt,
} from "./base.js";
import {
  hashString,
  parseTime,
  readJsonFile,
  statSafe,
  walkFiles,
} from "../util.js";

const def = agentDef("continue")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function continueRoots(ctx: AdapterContext): string[] {
  return [
    ctx.env.CONTINUE_GLOBAL_DIR
      ? path.join(ctx.env.CONTINUE_GLOBAL_DIR, "sessions")
      : path.join(ctx.home, ".continue", "sessions"),
  ];
}

interface ContinueSession {
  sessionId?: string;
  title?: string;
  workspaceDirectory?: string;
  history?: Array<{
    message?: { role?: string; content?: unknown; model?: string };
  }>;
}

export async function parseContinueSession(
  ctx: AdapterContext,
  file: string,
): Promise<Session> {
  const raw = (await readJsonFile<ContinueSession>(file)) ?? {};
  const st = await statSafe(file);
  const fallbackAt = st ? new Date(st.mtimeMs).toISOString() : ctx.now.toISOString();
  const c = collector();
  let model: string | undefined;
  const history = Array.isArray(raw.history) ? raw.history : [];
  for (const item of history) {
    const message = asObj(item.message) ?? {};
    const role = normalizeRole(message.role);
    if (typeof message.model === "string") model = message.model;
    const parsed = parseContent(c, message.content, role, { at: fallbackAt, model });
    if (parsed.text.trim() || parsed.images) {
      addMessage(c, { at: fallbackAt, model }, role, parsed.text, parsed.images);
    }
  }

  return finalizeSession(ctx, {
    agent: def.id,
    externalId: String(raw.sessionId ?? path.basename(file, ".json") ?? hashString(file)),
    title: raw.title,
    cwd: raw.workspaceDirectory,
    createdAt: fallbackAt,
    updatedAt: fallbackAt,
    model,
    sourcePath: file,
    events: c.events,
  });
}

export const continueAdapter: Adapter = {
  def,
  async detect(ctx) {
    return detectPaths(continueRoots(ctx), { match: /\.json$/i, maxDepth: 2, maxFiles: 5000 });
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const root of continueRoots(ctx)) {
      if (!(await statSafe(root))) continue;
      for await (const file of walkFiles(root, {
        maxDepth: 2,
        maxFiles: 10000,
        match: (name) => name.endsWith(".json"),
      })) {
        const st = await statSafe(file);
        if (!st || st.size === 0 || st.size > 8 * 1024 * 1024) continue;
        try {
          out.push(await parseContinueSession(ctx, file));
        } catch {
          // skip
        }
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parseContinueSession(ctx, ref.sourcePath);
  },
};
