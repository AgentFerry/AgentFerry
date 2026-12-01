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
  type Collector,
} from "./base.js";
import {
  extractText,
  parseTime,
  readJsonFile,
  readTextFile,
  statSafe,
  walkFiles,
} from "../util.js";

const def = agentDef("gemini-cli")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

export function geminiRoot(ctx: AdapterContext): string {
  return ctx.env.GEMINI_DIR ?? path.join(ctx.home, ".gemini");
}

export async function geminiProjectMap(ctx: AdapterContext): Promise<Map<string, string>> {
  const map = new Map<string, string>();
  const raw = await readJsonFile<unknown>(path.join(geminiRoot(ctx), "projects.json"));
  if (Array.isArray(raw)) {
    for (const entry of raw) {
      const obj = asObj(entry);
      if (obj && typeof obj.path === "string" && typeof obj.hash === "string") {
        map.set(obj.hash, obj.path);
      }
    }
  } else if (raw && typeof raw === "object") {
    const obj = raw as Record<string, unknown>;
    if (Array.isArray(obj.projects)) {
      for (const entry of obj.projects) {
        const e = asObj(entry);
        if (e && typeof e.path === "string" && typeof e.hash === "string") map.set(e.hash, e.path);
      }
    } else {
      for (const [key, value] of Object.entries(obj)) {
        if (typeof value === "string" && key.includes("/")) map.set(value, key);
        else if (typeof value === "string" && value.includes("/")) map.set(key, value);
      }
    }
  }
  return map;
}

function addUsage(c: Collector, tokens: unknown) {
  const t = asObj(tokens);
  if (!t) return;
  const input = Number(t.input ?? t.prompt ?? 0) || 0;
  const output = Number(t.output ?? t.candidates ?? 0) || 0;
  const cached = Number(t.cached ?? 0) || 0;
  if (!input && !output && !cached) return;
  c.tokens ??= {};
  c.tokens.input = (c.tokens.input ?? 0) + input;
  c.tokens.output = (c.tokens.output ?? 0) + output;
  if (cached) c.tokens.cached = (c.tokens.cached ?? 0) + cached;
}

export interface GeminiMessage {
  id?: string;
  timestamp?: string;
  type?: string;
  role?: string;
  content?: unknown;
  parts?: unknown;
  thoughts?: unknown;
  toolCalls?: unknown;
  model?: string;
  tokens?: unknown;
}

export function parseGeminiMessage(
  c: Collector,
  message: GeminiMessage,
  fallbackAt?: string,
) {
  const at = timeAt(message.timestamp) ?? fallbackAt;
  const rawType = String(message.type ?? message.role ?? "").toLowerCase();
  const role = normalizeRole(rawType === "gemini" ? "model" : rawType === "user" ? "user" : rawType);
  const content = message.content ?? message.parts;
  const thoughts = Array.isArray(message.thoughts) ? message.thoughts : [];
  for (const thought of thoughts) {
    const t = asObj(thought);
    const text = t
      ? [t.subject, t.description].filter(Boolean).join("\n")
      : String(thought ?? "");
    if (text) addThinking(c, { at }, text);
  }
  if (content != null) {
    const parsed = parseContent(c, content, role, { at, model: message.model });
    if (parsed.text.trim() || parsed.images) {
      addMessage(c, { at, model: message.model }, role, parsed.text, parsed.images);
    }
  }
  const calls = Array.isArray(message.toolCalls) ? message.toolCalls : [];
  for (const raw of calls) {
    const call = asObj(raw);
    if (!call) continue;
    const id = String(call.id ?? call.callId ?? "");
    addToolCall(c, { at }, String(call.name ?? "tool"), call.args ?? call.arguments, id);
    const result = call.result ?? call.response;
    if (result != null) {
      addToolResult(c, { at }, id, extractText(result), call.status === "error");
    }
  }
  addUsage(c, message.tokens);
}

export async function parseGeminiFile(
  ctx: AdapterContext,
  file: string,
  agentId: string,
  projectMap?: Map<string, string>,
): Promise<Session> {
  const c = collector();
  const text = await readTextFile(file, ctx.config.maxFileMb * 1024 * 1024);
  if (text == null) throw new Error("unreadable");
  const stem = path.basename(file).replace(/\.(jsonl|json)$/i, "");
  let sessionId = stem;
  let cwd: string | undefined;
  let model: string | undefined;
  let title: string | undefined;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let messages: GeminiMessage[] = [];

  if (file.endsWith(".jsonl")) {
    const records: Record<string, unknown>[] = [];
    for (const line of text.split(/\r?\n/)) {
      if (!line.trim().startsWith("{")) continue;
      try {
        records.push(JSON.parse(line) as Record<string, unknown>);
      } catch {
        // partial tail
      }
    }
    const header = records.find((r) => typeof r.sessionId === "string" || Array.isArray(r.messages));
    if (header) {
      sessionId = String(header.sessionId ?? sessionId);
      createdAt = parseTime(header.startTime);
      updatedAt = parseTime(header.lastUpdated);
      if (Array.isArray(header.messages)) messages = header.messages as GeminiMessage[];
    }
    if (!messages.length) messages = records as GeminiMessage[];
  } else {
    const raw = asObj(JSON.parse(text));
    if (!raw) throw new Error("bad json");
    sessionId = String(raw.sessionId ?? raw.id ?? sessionId);
    createdAt = parseTime(raw.startTime ?? raw.createdAt);
    updatedAt = parseTime(raw.lastUpdated ?? raw.updatedAt);
    cwd = typeof raw.cwd === "string" ? raw.cwd : undefined;
    if (Array.isArray(raw.messages)) messages = raw.messages as GeminiMessage[];
    else if (Array.isArray(raw.history)) messages = raw.history as GeminiMessage[];
  }

  for (const message of messages) {
    if (!message || typeof message !== "object") continue;
    const wrapped = asObj((message as Record<string, unknown>).message);
    const msg = (wrapped ?? message) as GeminiMessage;
    parseGeminiMessage(c, msg, undefined);
    if (msg.model) model = msg.model;
    const at = timeAt(msg.timestamp);
    if (at) updatedAt = at;
  }

  if (!cwd) {
    const projectDir = path.dirname(path.dirname(file));
    const hash = path.basename(projectDir);
    cwd = projectMap?.get(hash);
    if (!cwd) {
      const rootFile = await readTextFile(path.join(projectDir, ".project_root"), 10000);
      if (rootFile) cwd = rootFile.trim();
    }
  }

  return finalizeSession(ctx, {
    agent: agentId,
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

function geminiRoots(ctx: AdapterContext): string[] {
  return [path.join(geminiRoot(ctx), "tmp"), path.join(geminiRoot(ctx), "projects")];
}

async function geminiFiles(root: string): Promise<string[]> {
  const files: string[] = [];
  if (!(await statSafe(root))) return files;
  for await (const file of walkFiles(root, {
    maxDepth: 6,
    maxFiles: 10000,
    match: (name) => /\.(json|jsonl)$/i.test(name),
  })) {
    if (/[\\/]chats[\\/]/.test(file) || /session-.*\.jsonl?$/i.test(file)) files.push(file);
  }
  return files;
}

export const geminiAdapter: Adapter = {
  def,
  async detect(ctx) {
    return detectPaths(geminiRoots(ctx), {
      match: /\.(json|jsonl)$/i,
      maxDepth: 6,
      maxFiles: 8000,
    });
  },
  async scan(ctx) {
    const map = await geminiProjectMap(ctx);
    const out: Session[] = [];
    for (const root of geminiRoots(ctx)) {
      for (const file of await geminiFiles(root)) {
        const st = await statSafe(file);
        if (!st || st.size === 0 || st.size > ctx.config.maxFileMb * 1024 * 1024) continue;
        try {
          out.push(await parseGeminiFile(ctx, file, def.id, map));
        } catch {
          // skip
        }
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parseGeminiFile(ctx, ref.sourcePath, def.id, await geminiProjectMap(ctx));
  },
};
