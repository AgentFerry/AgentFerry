import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import {
  addMessage,
  collector,
  finalizeSession,
  normalizeRole,
  parseContent,
  readJsonlObjects,
} from "./base.js";
import { parseClaudeLikeRecord } from "./claude-like.js";
import {
  expandHome,
  hashString,
  parseJsonLoose,
  readTextFile,
  statSafe,
  walkFiles,
} from "../util.js";

/**
 * Escape hatch for agents we have not mapped yet. Users can point at any
 * JSON/JSONL/Markdown store from config.json; parsing is deliberately generic.
 */
export const customAdapter: Adapter = {
  def: {
    id: "custom",
    name: "Custom sources",
    vendor: "Your config",
    kind: "cli",
    color: "#94a3b8",
    status: "experimental",
    capabilities: {
      read: "experimental",
      write: "none",
      resume: false,
      thinking: "lossy",
      tools: "lossy",
      images: "none",
      approvals: "none",
      subagents: "none",
      liveHooks: false,
    },
    roots: ["config.json → customSources"],
  },
  async detect(ctx) {
    const sources = ctx.config.customSources ?? [];
    const existing: string[] = [];
    for (const source of sources) {
      const p = expandHome(source.path, ctx.home);
      if (await statSafe(p)) existing.push(p);
    }
    return { installed: existing.length > 0, roots: existing, files: existing.length };
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const source of ctx.config.customSources ?? []) {
      const root = expandHome(source.path, ctx.home);
      const st = await statSafe(root);
      if (!st) continue;
      const files: string[] = [];
      if (st.isFile()) files.push(root);
      else {
        for await (const file of walkFiles(root, {
          maxDepth: 4,
          maxFiles: 3000,
          match: (n) => /\.(json|jsonl|md|txt)$/i.test(n),
        })) files.push(file);
      }
      for (const file of files) {
        try {
          out.push(await parseCustomFile(ctx, file, source.id, source.name, source.format));
        } catch {
          // skip
        }
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    const id = ref.agent;
    const source = (ctx.config.customSources ?? []).find((s) => s.id === id);
    return parseCustomFile(
      ctx,
      ref.sourcePath,
      id,
      source?.name ?? id,
      source?.format,
    );
  },
};

async function parseCustomFile(
  ctx: AdapterContext,
  file: string,
  agent: string,
  name: string,
  format?: "jsonl" | "json" | "markdown",
): Promise<Session> {
  const c = collector();
  const ext = path.extname(file).toLowerCase();
  let cwd: string | undefined;
  const state = { model: undefined as string | undefined, title: undefined as string | undefined, cwd: undefined as string | undefined, branch: undefined as string | undefined, seenFiles: new Set<string>() };

  if (format === "markdown" || format === "jsonl" || (!format && ext === ".jsonl")) {
    if (ext === ".md" || ext === ".txt" || format === "markdown") {
      const text = await readTextFile(file, 8 * 1024 * 1024);
      if (text) addMessage(c, {}, "user", text);
    } else {
      for await (const rec of readJsonlObjects(file)) {
        const msg = rec.message;
        if (msg && typeof msg === "object") {
          const m = msg as Record<string, unknown>;
          const role = normalizeRole(m.role ?? rec.role);
          const content = m.content ?? rec.content ?? m.text;
          const parsed = parseContent(c, content, role, {});
          if (parsed.text.trim()) addMessage(c, {}, role, parsed.text, parsed.images);
        } else {
          parseClaudeLikeRecord(c, rec, state);
        }
        if (typeof rec.cwd === "string") cwd = rec.cwd;
        if (typeof rec.model === "string") state.model = rec.model;
      }
    }
  } else {
    const text = await readTextFile(file, 16 * 1024 * 1024);
    const raw = text ? parseJsonLoose(text) : null;
    const obj = raw && typeof raw === "object" && !Array.isArray(raw) ? (raw as Record<string, unknown>) : null;
    if (obj) {
      if (typeof obj.cwd === "string") cwd = obj.cwd;
      if (typeof obj.title === "string") state.title = obj.title;
      const list = [obj.messages, obj.history, obj.conversation, obj.turns].find(Array.isArray);
      if (Array.isArray(list)) {
        for (const item of list) {
          const m = item && typeof item === "object" ? (item as Record<string, unknown>) : {};
          const role = normalizeRole(m.role ?? m.type);
          const parsed = parseContent(c, m.content ?? m.text ?? m.message, role, {});
          if (parsed.text.trim()) addMessage(c, {}, role, parsed.text, parsed.images);
        }
      }
    }
  }

  const st = await statSafe(file);
  const at = st ? new Date(st.mtimeMs).toISOString() : ctx.now.toISOString();
  return finalizeSession(ctx, {
    agent,
    externalId: hashString(file, 12),
    title: state.title ?? `${name} · ${path.basename(file)}`,
    cwd: cwd ?? state.cwd,
    createdAt: at,
    updatedAt: at,
    model: state.model,
    sourcePath: file,
    events: c.events,
  });
}
