import path from "node:path";
import type {
  Adapter,
  AdapterContext,
  AgentDefinition,
  Session,
  SessionRef,
} from "../types.js";
import {
  addCompaction,
  addFileEdit,
  addMessage,
  addThinking,
  addToolCall,
  addToolResult,
  collector,
  detectPaths,
  finalizeSession,
  idFromPath,
  normalizeRole,
  parseContent,
  readJsonlObjects,
  timeAt,
  type Collector,
} from "./base.js";
import { decodeSlug, parseTime, statSafe } from "../util.js";

export interface ClaudeLikeOptions {
  def: AgentDefinition;
  /** Resolve the directories that contain one .jsonl file per session. */
  roots: (ctx: AdapterContext) => string[] | Promise<string[]>;
  fileMatch?: RegExp;
  /** Skip sub-agent transcript trees (they get replayed into the parent). */
  skip?: (file: string) => boolean;
  /** Use the filename as the session id when no header exists. */
  filenameAsId?: boolean;
  /** Last-resort cwd when neither the records nor the parent slug carry one. */
  cwdFromFile?: (file: string) => string | undefined;
}

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function addUsage(c: Collector, usage: unknown) {
  const u = asObj(usage);
  if (!u) return;
  const input = Number(u.input_tokens ?? u.inputTokens ?? u.input ?? 0) || 0;
  const output = Number(u.output_tokens ?? u.outputTokens ?? u.output ?? 0) || 0;
  const cached =
    Number(u.cache_read_input_tokens ?? u.cached ?? u.cacheReadInputTokens ?? 0) || 0;
  if (!input && !output && !cached) return;
  c.tokens ??= {};
  c.tokens.input = (c.tokens.input ?? 0) + input;
  c.tokens.output = (c.tokens.output ?? 0) + output;
  if (cached) c.tokens.cached = (c.tokens.cached ?? 0) + cached;
}

export function parseClaudeLikeRecord(
  c: Collector,
  rec: Record<string, unknown>,
  state: {
    model?: string;
    title?: string;
    cwd?: string;
    branch?: string;
    seenFiles: Set<string>;
  },
) {
  const type = String(rec.type ?? rec.kind ?? "").toLowerCase();
  const at =
    timeAt(rec.timestamp ?? rec.time ?? rec.createdAt ?? rec.created_at ?? rec.updatedAt) ??
    undefined;
  const sidechain =
    rec.isSidechain === true || rec.sidechain === true || rec.is_sidechain === true;
  const msg = asObj(rec.message) ?? asObj(asObj(rec.data)?.message) ?? asObj(rec.data) ?? rec;
  const role = normalizeRole(msg.role ?? rec.role ?? (type === "assistant" ? "assistant" : type));
  const baseId = String(rec.uuid ?? rec.id ?? msg.id ?? "");
  const base = { at, id: baseId || undefined, sidechain };
  const model = String(msg.model ?? rec.model ?? state.model ?? "") || state.model;
  if (model) state.model = model;

  if (rec.cwd) state.cwd = String(rec.cwd);
  if (rec.gitBranch) state.branch = String(rec.gitBranch);

  if (type === "summary") {
    const summary = String(rec.summary ?? "");
    if (summary) state.title = summary;
    return;
  }
  if (type === "ai-title" || type === "ai_title" || type === "custom_title") {
    const title =
      rec.title ?? rec.aiTitle ?? rec.customTitle ?? rec.text ?? rec.summary ?? rec.data;
    if (typeof title === "string" && title.trim()) state.title = title.trim();
    return;
  }
  if (type === "session" || type === "session_start" || type === "session_meta" || type === "metadata") {
    const payload = asObj(rec.payload) ?? rec;
    if (typeof payload.cwd === "string") state.cwd = payload.cwd;
    if (typeof payload.gitBranch === "string") state.branch = payload.gitBranch;
    if (typeof payload.title === "string" && payload.title) state.title = payload.title;
    if (typeof payload.model === "string") state.model = payload.model;
    return;
  }
  if (type === "reasoning" || type === "thinking") {
    const text = rec.text ?? rec.thinking ?? asObj(rec.data)?.text ?? rec.content;
    addThinking(c, base, String(text ?? ""));
    return;
  }
  if (type === "function_call" || type === "tool_call" || type === "tool_use") {
    const name = String(rec.name ?? rec.toolName ?? rec.tool ?? "tool");
    const input = rec.arguments ?? rec.args ?? rec.input ?? rec.parameters;
    addToolCall(c, base, name, input, String(rec.call_id ?? rec.callId ?? rec.id ?? ""));
    return;
  }
  if (
    type === "function_call_result" ||
    type === "tool_result" ||
    type === "tool_result_output" ||
    type === "function_call_output"
  ) {
    const callId = String(
      rec.call_id ?? rec.callId ?? rec.tool_use_id ?? rec.toolCallId ?? rec.id ?? "",
    );
    const output =
      rec.output ?? rec.result ?? rec.content ?? rec.response ?? asObj(rec.data)?.output;
    addToolResult(c, base, callId, String(output ?? ""));
    return;
  }
  if (type === "file-history-snapshot" || type === "file_history_snapshot") {
    const snapshot = asObj(rec.snapshot) ?? rec;
    const backups = asObj(snapshot.trackedFileBackups) ?? asObj(snapshot.tracked_file_backups);
    if (backups) {
      for (const file of Object.keys(backups)) {
        if (!state.seenFiles.has(file)) {
          state.seenFiles.add(file);
          addFileEdit(c, base, file);
        }
      }
    }
    return;
  }
  if (type === "compaction" || type === "compact" || type === "summary_compaction") {
    addCompaction(c, base, String(rec.summary ?? rec.text ?? asObj(rec.data)?.summary ?? ""));
    return;
  }
  if (type === "session_end" || type === "session.end" || type === "turn_context") {
    return;
  }

  const isMessageType =
    type === "user" ||
    type === "assistant" ||
    type === "message" ||
    type === "model" ||
    type === "agent" ||
    type === "system" ||
    type === "";
  if (!isMessageType) return;

  const content = msg.content ?? msg.parts ?? rec.content ?? rec.parts;
  if (content == null) return;
  const parsed = parseContent(c, content, role, { ...base, model });
  addUsage(c, msg.usage ?? rec.usage);
  if (parsed.text.trim() || parsed.images) {
    addMessage(c, { ...base, model: parsed.model ?? model }, role, parsed.text, parsed.images);
  }
}

export async function parseClaudeLikeFile(
  ctx: AdapterContext,
  file: string,
  opts: ClaudeLikeOptions,
): Promise<Session> {
  const c = collector();
  const stem = path.basename(file).replace(/\.jsonl$/, "");
  const state = { title: undefined as string | undefined, cwd: undefined as string | undefined, branch: undefined as string | undefined, model: undefined as string | undefined, seenFiles: new Set<string>() };
  let sessionId = opts.filenameAsId !== false ? stem : "";
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let bad = 0;

  for await (const rec of readJsonlObjects(file)) {
    const type = String(rec.type ?? "").toLowerCase();
    if (type === "session" || type === "session_start" || type === "session_meta") {
      const payload = asObj(rec.payload) ?? rec;
      sessionId =
        String(payload.id ?? payload.sessionId ?? rec.sessionId ?? sessionId) || sessionId;
      createdAt = createdAt ?? parseTime(payload.timestamp ?? rec.timestamp ?? payload.createdAt);
      const cwd = payload.cwd ?? rec.cwd;
      if (typeof cwd === "string") state.cwd = cwd;
    }
    const at = timeAt(rec.timestamp ?? rec.time ?? rec.createdAt ?? rec.updatedAt);
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    try {
      parseClaudeLikeRecord(c, rec, state);
    } catch {
      bad++;
    }
  }

  if (!state.cwd) {
    state.cwd = opts.cwdFromFile?.(file);
  }
  if (!state.cwd) {
    const parent = path.basename(path.dirname(file));
    if (parent && parent !== "projects" && parent !== "sessions" && parent !== "chats") {
      state.cwd = decodeSlug(parent);
    }
  }
  if (!sessionId) {
    const header = c.events.find((e) => e.kind === "message");
    sessionId = header ? idFromPath(file) : path.basename(file, ".jsonl");
  }

  return finalizeSession(ctx, {
    agent: opts.def.id,
    externalId: sessionId,
    title: state.title,
    cwd: state.cwd,
    branch: state.branch,
    createdAt,
    updatedAt,
    model: state.model,
    sourcePath: file,
    events: c.events,
    tokens: c.tokens,
    warnings: bad ? [`${bad} unparseable records skipped`] : undefined,
  });
}

export function createClaudeLikeAdapter(opts: ClaudeLikeOptions): Adapter {
  const fileRe = opts.fileMatch ?? /\.jsonl$/i;
  return {
    def: opts.def,
    async detect(ctx) {
      const roots = (await opts.roots(ctx)).filter(Boolean);
      return detectPaths(roots, { match: fileRe, maxDepth: 6, maxFiles: 8000 });
    },
    async scan(ctx) {
      const roots = (await opts.roots(ctx)).filter(Boolean);
      const maxBytes = ctx.config.maxFileMb * 1024 * 1024;
      const files = new Set<string>();
      for (const root of roots) {
        const st = await statSafe(root);
        if (!st) continue;
        if (st.isFile() && fileRe.test(root)) files.add(root);
        if (st.isDirectory()) {
          for await (const f of walkJsonl(root, fileRe, maxBytes)) files.add(f);
        }
      }
      const out: Session[] = [];
      for (const file of files) {
        if (opts.skip?.(file)) continue;
        const st = await statSafe(file);
        if (!st || st.size === 0 || st.size > maxBytes) continue;
        try {
          out.push(await parseClaudeLikeFile(ctx, file, opts));
        } catch {
          // One corrupt transcript should not lose the other 500.
        }
      }
      return out;
    },
    async load(ctx, ref: SessionRef) {
      return parseClaudeLikeFile(ctx, ref.sourcePath, opts);
    },
  };
}

async function* walkJsonl(root: string, match: RegExp, maxBytes: number) {
  const { walkFiles } = await import("../util.js");
  for await (const file of walkFiles(root, {
    maxDepth: 6,
    maxFiles: 12000,
    match: (name) => match.test(name),
  })) {
    const st = await statSafe(file);
    if (st && st.size > 0 && st.size <= maxBytes) yield file;
  }
}

export function skipSubagentTrees(file: string): boolean {
  const normalized = file.replace(/\\/g, "/");
  return normalized.includes("/subagents/") || normalized.includes("/agents/agent-");
}
