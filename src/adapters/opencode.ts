import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
import {
  addMessage,
  addThinking,
  addToolCall,
  addToolResult,
  collector,
  finalizeSession,
  parseContent,
  timeAt,
  type Collector,
} from "./base.js";
import {
  listDirNames,
  listFiles,
  parseTime,
  readJsonFile,
  statSafe,
  walkFiles,
} from "../util.js";

const def = agentDef("opencode")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

export function opencodeRoots(ctx: AdapterContext): string[] {
  const roots = new Set<string>();
  if (ctx.env.OPENCODE_DATA_DIR) roots.add(ctx.env.OPENCODE_DATA_DIR);
  const xdg = ctx.env.XDG_DATA_HOME ?? path.join(ctx.home, ".local", "share");
  roots.add(path.join(xdg, "opencode"));
  roots.add(path.join(ctx.home, ".local", "share", "opencode"));
  roots.add(path.join(ctx.home, "Library", "Application Support", "opencode"));
  if (ctx.env.APPDATA) roots.add(path.join(ctx.env.APPDATA, "opencode"));
  if (ctx.env.LOCALAPPDATA) roots.add(path.join(ctx.env.LOCALAPPDATA, "opencode"));
  return [...roots];
}

function addUsage(c: Collector, tokens: unknown) {
  const t = asObj(tokens);
  if (!t) return;
  const input = Number(t.input ?? 0) || 0;
  const output = Number(t.output ?? 0) || 0;
  const cache = asObj(t.cache);
  const cached = Number(cache?.read ?? t.cached ?? 0) || 0;
  if (!input && !output && !cached) return;
  c.tokens ??= {};
  c.tokens.input = (c.tokens.input ?? 0) + input;
  c.tokens.output = (c.tokens.output ?? 0) + output;
  if (cached) c.tokens.cached = (c.tokens.cached ?? 0) + cached;
}

interface OpenCodeSessionFile {
  id?: string;
  directory?: string;
  title?: string;
  parentID?: string;
  time?: { created?: number; updated?: number };
}

export async function parseOpenCodeSession(
  ctx: AdapterContext,
  file: string,
): Promise<Session> {
  const raw = (await readJsonFile<OpenCodeSessionFile>(file)) ?? {};
  const storageDir = path.dirname(path.dirname(path.dirname(file)));
  const externalId = String(raw.id ?? path.basename(file, ".json"));
  const sessionDir = path.join(storageDir, "message", externalId);
  const c = collector();
  let model: string | undefined;
  let updatedAt = parseTime(raw.time?.updated) ?? parseTime(raw.time?.created);
  let createdAt = parseTime(raw.time?.created) ?? updatedAt;

  const messageIds = (await listFiles(sessionDir)).filter((n) => n.endsWith(".json")).sort();
  for (const messageFile of messageIds) {
    const message = (await readJsonFile<Record<string, unknown>>(
      path.join(sessionDir, messageFile),
    )) ?? {};
    const roleRaw = String(message.role ?? "user");
    const role = roleRaw === "assistant" ? "assistant" : roleRaw === "system" ? "system" : "user";
    const at = parseTime((asObj(message.time) as { created?: number } | undefined)?.created);
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    if (typeof message.modelID === "string") {
      model = [message.providerID, message.modelID].filter(Boolean).join("/");
    }
    addUsage(c, message.tokens);
    const messageId = String(message.id ?? path.basename(messageFile, ".json"));
    const partDir = path.join(storageDir, "part", messageId);
    const parts = (await listFiles(partDir)).filter((n) => n.endsWith(".json")).sort();
    let text = "";
    let images = 0;
    if (!parts.length) {
      const content = message.content ?? message.text ?? message.summary;
      if (content != null) {
        const parsed = parseContent(c, content, role, { at, model });
        text += parsed.text;
        images += parsed.images;
      }
    }
    for (const partFile of parts) {
      const part = (await readJsonFile<Record<string, unknown>>(
        path.join(partDir, partFile),
      )) ?? {};
      const type = String(part.type ?? "");
      if (type === "text") {
        text += (text ? "\n" : "") + String(part.text ?? "");
      } else if (type === "reasoning") {
        addThinking(c, { at }, String(part.text ?? ""));
      } else if (type === "tool") {
        const state = asObj(part.state) ?? {};
        const callId = String(part.callID ?? part.id ?? "");
        addToolCall(
          c,
          { at },
          String(part.tool ?? "tool"),
          state.input ?? part.input,
          callId,
        );
        if (state.output != null) {
          addToolResult(
            c,
            { at },
            callId,
            String(state.output),
            state.status === "error",
          );
        }
      } else if (type === "file") {
        addMessage(c, { at, model }, role, "[file]", 1);
      }
    }
    if (text.trim() || images) {
      addMessage(c, { at, model }, role, text, images);
    }
  }

  return finalizeSession(ctx, {
    agent: def.id,
    externalId,
    title: raw.title,
    cwd: raw.directory,
    createdAt,
    updatedAt,
    model,
    sourcePath: file,
    events: c.events,
    tokens: c.tokens,
  });
}

async function sessionFiles(ctx: AdapterContext): Promise<string[]> {
  const files: string[] = [];
  for (const root of opencodeRoots(ctx)) {
    const sessionRoot = path.join(root, "storage", "session");
    if (!(await statSafe(sessionRoot))) continue;
    for await (const file of walkFiles(sessionRoot, {
      maxDepth: 4,
      maxFiles: 15000,
      match: (name) => name.endsWith(".json"),
    })) files.push(file);
  }
  return [...new Set(files)];
}

export const opencodeAdapter: Adapter = {
  def,
  async detect(ctx) {
    const roots = opencodeRoots(ctx)
      .map((r) => path.join(r, "storage", "session"))
      .filter(Boolean);
    let installed = false;
    let count = 0;
    for (const root of roots) {
      if (!(await statSafe(root))) continue;
      installed = true;
      for await (const file of walkFiles(root, {
        maxDepth: 4,
        maxFiles: 15000,
        match: (name) => name.endsWith(".json"),
      })) {
        count++;
      }
      break;
    }
    return { installed, roots, files: count };
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const file of await sessionFiles(ctx)) {
      const st = await statSafe(file);
      if (!st || st.size > 4 * 1024 * 1024) continue;
      try {
        out.push(await parseOpenCodeSession(ctx, file));
      } catch {
        // skip
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parseOpenCodeSession(ctx, ref.sourcePath);
  },
};
