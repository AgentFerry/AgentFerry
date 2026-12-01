import path from "node:path";
import type {
  AdapterContext,
  Detection,
  FileEditEvent,
  MessageEvent,
  Role,
  Session,
  SessionEvent,
  ThinkingEvent,
  TokenUsage,
  ToolCallEvent,
  ToolResultEvent,
} from "../types.js";
import { projectFor } from "../project.js";
import { redactText } from "../redact.js";
import {
  cleanText,
  decodeSlug,
  extractText,
  hashString,
  parseTime,
  readJsonLines,
  statSafe,
  stringifyInput,
  titleFromText,
  truncate,
  walkFiles,
} from "../util.js";
import { readZstdText } from "../zstd.js";

export interface Collector {
  events: SessionEvent[];
  tokens?: TokenUsage;
  warnings: string[];
}

export function collector(): Collector {
  return { events: [], warnings: [] };
}

function nextSeq(c: Collector): number {
  return c.events.length + 1;
}

export function addMessage(
  c: Collector,
  base: { at?: string; id?: string; sidechain?: boolean; model?: string },
  role: Role,
  text: string,
  images = 0,
) {
  const cleaned = cleanText(text);
  if (!cleaned && !images) return;
  const event: MessageEvent = {
    kind: "message",
    role,
    text: cleaned || (images ? "[image]" : ""),
    images: images || undefined,
    model: base.model,
    at: base.at ?? new Date(0).toISOString(),
    id: base.id ?? `m-${nextSeq(c)}`,
    seq: nextSeq(c),
    sidechain: base.sidechain,
  };
  c.events.push(event);
}

export function addThinking(
  c: Collector,
  base: { at?: string; id?: string; sidechain?: boolean },
  text: string,
  signature?: string,
) {
  const cleaned = cleanText(text);
  if (!cleaned) return;
  const event: ThinkingEvent = {
    kind: "thinking",
    text: cleaned,
    signature,
    at: base.at ?? new Date(0).toISOString(),
    id: base.id ? `${base.id}-think` : `t-${nextSeq(c)}`,
    seq: nextSeq(c),
    sidechain: base.sidechain,
  };
  c.events.push(event);
}

export function addToolCall(
  c: Collector,
  base: { at?: string; id?: string; sidechain?: boolean },
  name: string,
  input: unknown,
  callId?: string,
  server?: string,
) {
  const event: ToolCallEvent = {
    kind: "tool_call",
    name: name || "tool",
    input,
    callId: callId || base.id || `call-${nextSeq(c)}`,
    server,
    at: base.at ?? new Date(0).toISOString(),
    id: base.id ? `${base.id}-call` : `c-${nextSeq(c)}`,
    seq: nextSeq(c),
    sidechain: base.sidechain,
  };
  c.events.push(event);
  return event;
}

export function addToolResult(
  c: Collector,
  base: { at?: string; id?: string; sidechain?: boolean },
  callId: string,
  output: string,
  isError?: boolean,
) {
  const event: ToolResultEvent = {
    kind: "tool_result",
    callId,
    output: truncate(output, 20000),
    isError,
    at: base.at ?? new Date(0).toISOString(),
    id: base.id ? `${base.id}-result` : `r-${nextSeq(c)}`,
    seq: nextSeq(c),
    sidechain: base.sidechain,
  };
  c.events.push(event);
}

export function addFileEdit(
  c: Collector,
  base: { at?: string; id?: string; sidechain?: boolean },
  file: string,
  diff?: string,
) {
  if (!file) return;
  const event: FileEditEvent = {
    kind: "file_edit",
    path: file,
    diff,
    at: base.at ?? new Date(0).toISOString(),
    id: base.id ? `${base.id}-file` : `f-${nextSeq(c)}`,
    seq: nextSeq(c),
    sidechain: base.sidechain,
  };
  c.events.push(event);
}

export function addCompaction(
  c: Collector,
  base: { at?: string; id?: string; sidechain?: boolean },
  summary: string,
) {
  if (!summary) return;
  c.events.push({
    kind: "compaction",
    summary,
    at: base.at ?? new Date(0).toISOString(),
    id: base.id ? `${base.id}-compact` : `k-${nextSeq(c)}`,
    seq: nextSeq(c),
    sidechain: base.sidechain,
  });
}

export function normalizeRole(value: unknown): Role {
  const role = String(value ?? "").toLowerCase();
  if (role === "assistant" || role === "model" || role === "ai" || role === "agent") {
    return "assistant";
  }
  if (role === "system") return "system";
  if (role === "tool" || role === "function" || role === "toolresult") return "tool";
  return "user";
}

export interface ContentParseResult {
  text: string;
  images: number;
  model?: string;
}

/**
 * Parses Anthropic-style content blocks, Gemini-style parts, OpenAI-style
 * content arrays, and the camelCase variants used by Pi/OpenCode/dsh.
 */
export function parseContent(
  c: Collector,
  content: unknown,
  role: Role,
  base: { at?: string; id?: string; sidechain?: boolean; model?: string },
): ContentParseResult {
  let text = "";
  let images = 0;
  if (content == null) return { text, images };
  if (typeof content === "string") return { text: content, images };
  if (typeof content === "object" && !Array.isArray(content)) {
    const obj = content as Record<string, unknown>;
    if (typeof obj.text === "string" || typeof obj.content === "string") {
      return { text: extractText(obj), images };
    }
  }
  if (!Array.isArray(content)) {
    const t = extractText(content);
    return { text: t, images };
  }

  for (const raw of content) {
    if (raw == null) continue;
    if (typeof raw === "string") {
      text += (text ? "\n" : "") + raw;
      continue;
    }
    if (typeof raw !== "object") continue;
    const block = raw as Record<string, unknown>;
    const type = String(block.type ?? "").toLowerCase();
    const thought = block.thought === true || block.type === "thinking" || type === "reasoning";

    if (thought) {
      const thinkingText = extractText(
        block.thinking ?? block.text ?? block.content ?? block.reasoning ?? block,
      );
      addThinking(
        c,
        base,
        thinkingText,
        typeof block.signature === "string" ? block.signature : undefined,
      );
      continue;
    }
    if (type === "text" || type === "input_text" || type === "output_text" || type === "text_delta") {
      text += (text ? "\n" : "") + extractText(block.text ?? block);
      continue;
    }
    if (type === "image" || type === "input_image") {
      images++;
      continue;
    }
    if (type === "document" || type === "file") {
      text += "[document]";
      continue;
    }
    if (
      type === "tool_use" ||
      type === "tool_call" ||
      type === "function_call" ||
      type === "toolcall" ||
      type === "toolrequest" ||
      type === "tool"
    ) {
      const name = String(block.name ?? block.toolName ?? block.tool ?? "tool");
      const input = block.input ?? block.arguments ?? block.args ?? block.parameters;
      const callId = String(
        block.id ?? block.call_id ?? block.callId ?? block.toolCallId ?? block.tool_use_id ?? "",
      );
      addToolCall(c, base, name, input, callId || undefined);
      continue;
    }
    if (
      type === "tool_result" ||
      type === "function_call_output" ||
      type === "tool_result_output" ||
      type === "toolresponse" ||
      type === "toolresult"
    ) {
      const callId = String(
        block.tool_use_id ?? block.call_id ?? block.callId ?? block.toolCallId ?? block.id ?? "",
      );
      const output = extractText(
        block.content ?? block.output ?? block.result ?? block.response ?? block.toolResult ?? block,
      );
      addToolResult(c, base, callId, output, block.is_error === true || block.isError === true);
      continue;
    }
    // Gemini functionCall / functionResponse parts.
    if (block.functionCall && typeof block.functionCall === "object") {
      const fc = block.functionCall as Record<string, unknown>;
      addToolCall(c, base, String(fc.name ?? "tool"), fc.args, String(fc.id ?? ""));
      continue;
    }
    if (block.functionResponse && typeof block.functionResponse === "object") {
      const fr = block.functionResponse as Record<string, unknown>;
      addToolResult(c, base, String(fr.id ?? fr.name ?? ""), extractText(fr.response));
      continue;
    }
    // Goose's serde-tagged blocks: {type:"toolRequest", name, arguments, id}
    // and {type:"toolResponse", id, toolResult} are handled above by type name.
    if (block.toolRequest && typeof block.toolRequest === "object") {
      const tr = block.toolRequest as Record<string, unknown>;
      addToolCall(c, base, String(tr.name ?? "tool"), tr.arguments ?? tr.input, String(tr.id ?? ""));
      continue;
    }
    if (block.toolResponse && typeof block.toolResponse === "object") {
      const tr = block.toolResponse as Record<string, unknown>;
      addToolResult(c, base, String(tr.id ?? ""), extractText(tr.toolResult ?? tr.result ?? tr));
      continue;
    }
    // Fallback: a block with text.
    const fallback = extractText(block);
    if (fallback) text += (text ? "\n" : "") + fallback;
  }
  return { text, images };
}

export function firstUserText(events: SessionEvent[]): string | undefined {
  for (const e of events) {
    if (e.kind === "message" && e.role === "user" && !e.sidechain && e.text.trim()) {
      return e.text;
    }
  }
  return undefined;
}

export function lastAssistantText(events: SessionEvent[]): string | undefined {
  for (let i = events.length - 1; i >= 0; i--) {
    const e = events[i]!;
    if (e.kind === "message" && e.role === "assistant" && !e.sidechain && e.text.trim()) {
      return e.text;
    }
  }
  return undefined;
}

export interface SessionDraft {
  agent: string;
  externalId: string;
  title?: string;
  cwd?: string;
  branch?: string;
  createdAt?: string;
  updatedAt?: string;
  model?: string;
  sourcePath: string;
  events: SessionEvent[];
  tokens?: TokenUsage;
  warnings?: string[];
}

function buildSearchText(session: Omit<Session, "searchText">): string {
  const chunks: string[] = [session.title, session.cwd ?? "", session.model ?? ""];
  for (const e of session.events) {
    if (e.sidechain) continue;
    if (e.kind === "message") chunks.push(e.text);
    else if (e.kind === "thinking") chunks.push(e.text);
    else if (e.kind === "tool_call") chunks.push(`${e.name} ${stringifyInput(e.input)}`);
    else if (e.kind === "tool_result") chunks.push(e.output);
    else if (e.kind === "compaction") chunks.push(e.summary);
    else if (e.kind === "file_edit") chunks.push(e.path);
  }
  return truncate(chunks.filter(Boolean).join("\n"), 14000);
}

export async function finalizeSession(
  ctx: AdapterContext,
  draft: SessionDraft,
): Promise<Session> {
  const sorted = draft.events
    .slice()
    .sort((a, b) => a.seq - b.seq)
    .map((e, i) => ({ ...e, seq: i + 1 }));
  const fallbackAt = ctx.now.toISOString();
  for (const e of sorted) {
    if (!e.at || e.at.startsWith("1970-")) e.at = fallbackAt;
  }
  const firstAt = sorted[0]?.at ?? draft.createdAt ?? fallbackAt;
  const lastAt = sorted[sorted.length - 1]?.at ?? draft.updatedAt ?? firstAt;
  const titleSource = draft.title?.trim() || firstUserText(sorted) || draft.externalId;
  const rawTitle = titleFromText(titleSource, `Session ${draft.externalId.slice(0, 8)}`);
  const title = ctx.config.redact ? redactText(rawTitle).text : rawTitle;
  const project = projectFor(draft.cwd, draft.branch);
  const bytes = (await statSafe(draft.sourcePath))?.size ?? 0;
  const session: Session = {
    id: `${draft.agent}:${draft.externalId}`,
    agent: draft.agent,
    externalId: draft.externalId,
    title,
    cwd: draft.cwd,
    project,
    createdAt: draft.createdAt ?? firstAt,
    updatedAt: draft.updatedAt ?? lastAt,
    model: draft.model,
    sourcePath: draft.sourcePath,
    events: sorted,
    tokens: draft.tokens,
    warnings: draft.warnings?.length ? draft.warnings.slice(0, 8) : undefined,
  };
  let searchText = buildSearchText(session);
  if (ctx.config.redact) searchText = redactText(searchText).text;
  session.searchText = searchText;
  return session;
}

export function sessionMetaFrom(session: Session) {
  const messages = session.events.filter((e) => e.kind === "message");
  const toolCalls = session.events.filter((e) => e.kind === "tool_call");
  const thinking = session.events.filter((e) => e.kind === "thinking");
  const images = messages.reduce((n, e) => n + (e.kind === "message" ? e.images ?? 0 : 0), 0);
  const fileEdits = session.events.filter((e) => e.kind === "file_edit");
  return {
    id: session.id,
    agent: session.agent,
    externalId: session.externalId,
    title: session.title,
    cwd: session.cwd,
    project: session.project,
    createdAt: session.createdAt,
    updatedAt: session.updatedAt,
    model: session.model,
    sourcePath: session.sourcePath,
    bytes: 0,
    messageCount: messages.length,
    toolCallCount: toolCalls.length,
    thinkingCount: thinking.length,
    imageCount: images,
    fileEditCount: fileEdits.length,
    tokens: session.tokens,
    searchText: session.searchText ?? "",
    warnings: session.warnings,
  };
}

export async function detectPaths(
  roots: string[],
  opts: { match?: RegExp; maxDepth?: number; maxFiles?: number } = {},
): Promise<Detection> {
  const existing: string[] = [];
  let files = 0;
  for (const root of roots) {
    const st = await statSafe(root);
    if (!st) continue;
    if (st.isFile()) {
      existing.push(root);
      files++;
      continue;
    }
    if (!st.isDirectory()) continue;
    existing.push(root);
    for await (const file of walkFiles(root, {
      maxDepth: opts.maxDepth ?? 5,
      maxFiles: opts.maxFiles ?? 3000,
      match: (name) => (opts.match ? opts.match.test(name) : true),
    })) {
      files++;
    }
  }
  return { installed: existing.length > 0, roots: existing, files };
}

export function timeAt(value: unknown): string | undefined {
  return parseTime(value);
}

export function idFromPath(file: string, prefix = "s"): string {
  return `${prefix}-${hashString(file, 12)}`;
}

export function cwdFromSlug(dir: string): string | undefined {
  const name = path.basename(dir);
  if (!name) return undefined;
  return decodeSlug(name);
}

export function readJsonlObjects(file: string, maxBytes?: number) {
  return readJsonLines(file, maxBytes);
}

export async function readCompressedJsonl(file: string): Promise<Record<string, unknown>[]> {
  if (file.endsWith(".zstd") || file.endsWith(".zst")) {
    const text = await readZstdText(file);
    if (!text) return [];
    return text
      .split(/\r?\n/)
      .filter((line) => line.trim().startsWith("{"))
      .flatMap((line) => {
        try {
          return [JSON.parse(line) as Record<string, unknown>];
        } catch {
          return [];
        }
      });
  }
  const out: Record<string, unknown>[] = [];
  for await (const obj of readJsonLines(file)) out.push(obj);
  return out;
}

export function messageEventText(e: SessionEvent): string {
  return e.kind === "message" ? e.text : "";
}
