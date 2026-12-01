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
  finalizeSession,
  parseContent,
  type Collector,
} from "./base.js";
import { openSqlite, blobToBytes } from "../sqlite.js";
import { localAppDataDir, xdgDataDir } from "../paths.js";
import {
  extractText,
  parseJsonLoose,
  parseTime,
  statSafe,
} from "../util.js";
import { decompressZstd } from "../zstd.js";

const def = agentDef("zed")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

export function zedDbPaths(ctx: AdapterContext): string[] {
  const out = new Set<string>();
  out.add(path.join(ctx.home, "Library", "Application Support", "Zed", "threads", "threads.db"));
  out.add(path.join(xdgDataDir(ctx), "zed", "threads", "threads.db"));
  out.add(path.join(ctx.home, ".local", "share", "zed", "threads", "threads.db"));
  out.add(path.join(localAppDataDir(ctx), "Zed", "threads", "threads.db"));
  return [...out];
}

function findMessageArray(
  value: unknown,
  depth = 0,
): unknown[] | undefined {
  if (depth > 5 || value == null) return undefined;
  if (Array.isArray(value)) {
    if (value.some((v) => looksLikeMessage(v))) return value;
    for (const item of value) {
      const found = findMessageArray(item, depth + 1);
      if (found) return found;
    }
    return undefined;
  }
  const obj = asObj(value);
  if (!obj) return undefined;
  for (const key of ["messages", "conversation", "history", "turns"]) {
    const candidate = obj[key];
    if (Array.isArray(candidate) && candidate.some((v) => looksLikeMessage(v))) return candidate;
  }
  for (const item of Object.values(obj)) {
    const found = findMessageArray(item, depth + 1);
    if (found) return found;
  }
  return undefined;
}

function looksLikeMessage(value: unknown): boolean {
  const obj = asObj(value);
  if (!obj) return false;
  if (typeof obj.role === "string") return true;
  return (
    "User" in obj ||
    "Assistant" in obj ||
    "Agent" in obj ||
    "ToolUse" in obj ||
    "ToolResult" in obj
  );
}

function zedContent(
  c: Collector,
  content: unknown,
  role: "user" | "assistant" | "system",
  at: string | undefined,
  model?: string,
): { text: string; images: number } {
  let text = "";
  let images = 0;
  if (content == null) return { text, images };
  if (typeof content === "string") return { text: content, images };
  if (Array.isArray(content)) {
    for (const item of content) {
      const r = zedContent(c, item, role, at, model);
      text += (text && r.text ? "\n" : "") + r.text;
      images += r.images;
    }
    return { text, images };
  }
  const obj = asObj(content);
  if (!obj) return { text: extractText(content), images };

  if (typeof obj.Text === "string") return { text: obj.Text, images };
  const textObj = asObj(obj.Text);
  if (textObj) return { text: extractText(textObj), images };

  const thinking = asObj(obj.Thinking) ?? asObj(obj.Reasoning);
  if (thinking) {
    addThinking(c, { at }, extractText(thinking.text ?? thinking));
    return { text, images };
  }
  if (typeof obj.Thinking === "string") {
    addThinking(c, { at }, obj.Thinking);
    return { text, images };
  }

  const toolUse = asObj(obj.ToolUse) ?? asObj(obj.ToolCall);
  if (toolUse) {
    addToolCall(
      c,
      { at },
      String(toolUse.name ?? toolUse.tool ?? "tool"),
      toolUse.input ?? toolUse.arguments,
      String(toolUse.id ?? toolUse.call_id ?? ""),
    );
    return { text, images };
  }
  const toolResult = asObj(obj.ToolResult) ?? asObj(obj.ToolResponse);
  if (toolResult) {
    addToolResult(
      c,
      { at },
      String(toolResult.tool_use_id ?? toolResult.id ?? toolResult.call_id ?? ""),
      extractText(toolResult.content ?? toolResult.output ?? toolResult),
      toolResult.is_error === true,
    );
    return { text, images };
  }
  if (obj.Image) {
    images++;
    return { text, images };
  }

  const type = String(obj.type ?? "").toLowerCase();
  if (type) {
    const parsed = parseContent(c, [obj], role, { at, model });
    return { text: parsed.text, images: parsed.images };
  }
  // A bare `{ "text": "..." }` or nested content object.
  if ("text" in obj || "content" in obj) return { text: extractText(obj), images };
  return { text: "", images };
}

function processZedMessage(
  c: Collector,
  raw: unknown,
  at: string | undefined,
  model?: string,
) {
  const obj = asObj(raw);
  if (!obj) return;
  let role: "user" | "assistant" | "system" = "assistant";
  let payload: unknown = obj;
  if (obj.User != null) {
    role = "user";
    payload = obj.User;
  } else if (obj.Assistant != null) {
    role = "assistant";
    payload = obj.Assistant;
  } else if (obj.Agent != null) {
    role = "assistant";
    payload = obj.Agent;
  } else if (typeof obj.role === "string") {
    role =
      obj.role === "user" ? "user" : obj.role === "system" ? "system" : "assistant";
  } else if (obj.ToolUse || obj.ToolResult) {
    zedContent(c, obj, "assistant", at, model);
    return;
  }

  const payloadObj = asObj(payload);
  if (!payloadObj) {
    const text = extractText(payload);
    if (text) addMessage(c, { at, model }, role, text);
    return;
  }
  if (payloadObj.ToolUse || payloadObj.ToolResult) {
    zedContent(c, payloadObj, "assistant", at, model);
    return;
  }
  const content = payloadObj.content ?? payloadObj.message ?? payloadObj.text ?? payloadObj;
  const parsed = zedContent(c, content, role, at, model);
  if (parsed.text.trim() || parsed.images) {
    addMessage(c, { at, model }, role, parsed.text, parsed.images);
  }
}

export async function parseZedDb(ctx: AdapterContext, dbFile: string): Promise<Session[]> {
  const db = await openSqlite(dbFile);
  if (!db) return [];
  try {
    const rows = await db.all<Record<string, unknown>>("SELECT * FROM threads");
    const out: Session[] = [];
    for (const row of rows) {
      const data = row.data;
      const bytes = blobToBytes(data);
      let jsonText: string | undefined;
      if (bytes) {
        jsonText =
          String(row.data_type ?? "") === "zstd"
            ? decompressZstd(bytes)
            : Buffer.from(bytes).toString("utf8");
      } else if (typeof data === "string") {
        jsonText = data;
      }
      if (!jsonText) continue;
      let parsed: unknown;
      try {
        parsed = JSON.parse(jsonText);
      } catch {
        continue;
      }
      const root = asObj(parsed);
      const thread = asObj(root?.thread) ?? root;
      if (!thread) continue;
      const messages = findMessageArray(thread);
      if (!messages?.length) continue;
      const c = collector();
      const at = parseTime(thread.updated_at ?? row.updated_at) ?? undefined;
      for (const message of messages) processZedMessage(c, message, at);
      if (!c.events.length) continue;
      let folder = thread.folder_paths ?? row.folder_paths;
      if (typeof folder === "string") folder = parseJsonLoose(folder);
      const cwd = Array.isArray(folder) && typeof folder[0] === "string" ? folder[0] : undefined;
      const summary = thread.summary ?? row.summary;
      if (typeof summary === "string" && summary && !messages.length) {
        addCompaction(c, { at }, summary);
      }
      out.push(
        await finalizeSession(ctx, {
          agent: def.id,
          externalId: String(row.id ?? thread.id ?? "zed-thread"),
          title:
            (typeof thread.title === "string" && thread.title) ||
            (typeof summary === "string" ? summary : undefined) ||
            undefined,
          cwd,
          createdAt: parseTime(thread.created_at ?? row.created_at),
          updatedAt: at,
          model: typeof thread.model === "string" ? thread.model : undefined,
          sourcePath: dbFile,
          events: c.events,
        }),
      );
    }
    return out;
  } catch {
    return [];
  } finally {
    db.close();
  }
}

export const zedAdapter: Adapter = {
  def,
  async detect(ctx) {
    const dbs = [];
    for (const file of zedDbPaths(ctx)) if (await statSafe(file)) dbs.push(file);
    return { installed: dbs.length > 0, roots: zedDbPaths(ctx), files: dbs.length };
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const db of zedDbPaths(ctx)) {
      if (!(await statSafe(db))) continue;
      try {
        out.push(...(await parseZedDb(ctx, db)));
      } catch {
        // skip
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    const sessions = await parseZedDb(ctx, ref.sourcePath);
    return sessions.find((s) => s.externalId === ref.externalId) ?? sessions[0]!;
  },
};
