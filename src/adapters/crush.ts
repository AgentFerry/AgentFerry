import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
import {
  addFileEdit,
  addMessage,
  addThinking,
  addToolCall,
  addToolResult,
  collector,
  finalizeSession,
  normalizeRole,
  parseContent,
  timeAt,
} from "./base.js";
import { openSqlite } from "../sqlite.js";
import { xdgDataDir } from "../paths.js";
import {
  extractText,
  parseJsonLoose,
  parseTime,
  readJsonFile,
  statSafe,
  walkFiles,
} from "../util.js";

const def = agentDef("crush")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

interface CrushProject {
  path: string;
  dataDir?: string;
}

function crushRegistryPaths(ctx: AdapterContext): string[] {
  const dirs = new Set<string>();
  if (ctx.env.CRUSH_GLOBAL_DATA) dirs.add(ctx.env.CRUSH_GLOBAL_DATA);
  dirs.add(path.join(xdgDataDir(ctx), "crush"));
  dirs.add(path.join(ctx.home, ".local", "share", "crush"));
  if (ctx.env.LOCALAPPDATA) dirs.add(path.join(ctx.env.LOCALAPPDATA, "crush"));
  return [...dirs].map((d) => path.join(d, "projects.json"));
}

function parseProjects(raw: unknown): CrushProject[] {
  const out: CrushProject[] = [];
  const push = (value: unknown) => {
    const obj = asObj(value);
    if (!obj) return;
    const p = obj.path ?? obj.project_path ?? obj.cwd;
    if (typeof p !== "string") return;
    out.push({
      path: p,
      dataDir: typeof obj.data_dir === "string" ? obj.data_dir : undefined,
    });
  };
  if (Array.isArray(raw)) raw.forEach(push);
  else {
    const obj = asObj(raw);
    if (obj) {
      if (Array.isArray(obj.projects)) obj.projects.forEach(push);
      else Object.values(obj).forEach(push);
    }
  }
  return out;
}

function crushDbPath(project: CrushProject): string {
  const dataDir = project.dataDir ?? ".crush";
  const dir = path.isAbsolute(dataDir) ? dataDir : path.join(project.path, dataDir);
  return path.join(dir, "crush.db");
}

function parseParts(
  c: ReturnType<typeof collector>,
  parts: unknown,
  role: ReturnType<typeof normalizeRole>,
  at: string | undefined,
  sidechain: boolean,
  model?: string,
) {
  let text = "";
  let images = 0;
  if (typeof parts === "string") {
    try {
      parts = JSON.parse(parts);
    } catch {
      return { text: parts as string, images };
    }
  }
  if (!Array.isArray(parts)) return { text: extractText(parts), images };
  for (const raw of parts) {
    const part = asObj(raw);
    if (!part) continue;
    const type = String(part.type ?? "");
    const data = part.data ?? part;
    const d = asObj(data) ?? {};
    if (type === "text" || type === "message") {
      text += (text ? "\n" : "") + extractText(d.text ?? data);
    } else if (type === "reasoning" || type === "thinking") {
      addThinking(c, { at, sidechain }, extractText(d.text ?? data));
    } else if (type === "tool_call") {
      addToolCall(
        c,
        { at, sidechain },
        String(d.name ?? d.tool ?? "tool"),
        d.input ?? d.arguments,
        String(d.id ?? d.call_id ?? ""),
      );
    } else if (type === "tool_result") {
      addToolResult(
        c,
        { at, sidechain },
        String(d.call_id ?? d.id ?? ""),
        extractText(d.output ?? d.result ?? d.content ?? data),
        d.is_error === true,
      );
    } else if (type === "image") {
      images++;
    } else if (type === "edit" || type === "write" || type === "multiedit") {
      const file = d.path ?? d.file_path ?? d.file;
      if (typeof file === "string") addFileEdit(c, { at, sidechain }, file);
    } else if (type === "finish") {
      continue;
    } else {
      const extra = parseContent(c, [part], role, { at, sidechain, model });
      text += extra.text;
      images += extra.images;
    }
  }
  return { text, images };
}

async function parseCrushDb(
  ctx: AdapterContext,
  dbFile: string,
  projectPath: string,
): Promise<Session[]> {
  const db = await openSqlite(dbFile);
  if (!db) return [];
  try {
    const sessions = await db.all<Record<string, unknown>>("SELECT * FROM sessions");
    const messages = await db.all<Record<string, unknown>>(
      "SELECT * FROM messages ORDER BY session_id, id",
    );
    const bySession = new Map<string, Record<string, unknown>[]>();
    for (const message of messages) {
      const sid = String(message.session_id ?? "");
      const list = bySession.get(sid) ?? [];
      list.push(message);
      bySession.set(sid, list);
    }
    const out: Session[] = [];
    for (const row of sessions) {
      const id = String(row.id ?? "");
      if (!id) continue;
      const parent = row.parent_session_id ? String(row.parent_session_id) : undefined;
      const c = collector();
      let model: string | undefined;
      let updatedAt = parseTime(row.updated_at ?? row.created_at);
      for (const message of bySession.get(id) ?? []) {
        const at = timeAt(message.created_at ?? message.updated_at) ?? updatedAt;
        const role = normalizeRole(message.role);
        if (typeof message.model === "string") model = String(message.model);
        const parsed = parseParts(c, message.parts, role, at, !!parent, model);
        if (parsed.text.trim() || parsed.images) {
          addMessage(c, { at, sidechain: !!parent, model }, role, parsed.text, parsed.images);
        }
      }
      if (!c.events.length) continue;
      out.push(
        await finalizeSession(ctx, {
          agent: def.id,
          externalId: id,
          title: typeof row.title === "string" ? row.title : undefined,
          cwd: projectPath,
          createdAt: parseTime(row.created_at),
          updatedAt: parseTime(row.updated_at) ?? updatedAt,
          model,
          sourcePath: dbFile,
          events: c.events,
          tokens: {
            input: Number(row.prompt_tokens ?? 0) || undefined,
            output: Number(row.completion_tokens ?? 0) || undefined,
          },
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

async function crushDbs(ctx: AdapterContext): Promise<{ db: string; project: string }[]> {
  const out = new Map<string, { db: string; project: string }>();
  for (const registry of crushRegistryPaths(ctx)) {
    const raw = await readJsonFile<unknown>(registry);
    if (!raw) continue;
    for (const project of parseProjects(raw)) {
      const db = crushDbPath(project);
      if (await statSafe(db)) out.set(db, { db, project: project.path });
    }
  }
  for (const root of ctx.config.scanRoots) {
    for await (const db of walkFiles(root, {
      maxDepth: 4,
      maxFiles: 4000,
      match: (n) => n === "crush.db",
    })) {
      if (!out.has(db)) out.set(db, { db, project: path.dirname(path.dirname(db)) });
    }
  }
  return [...out.values()];
}

export const crushAdapter: Adapter = {
  def,
  async detect(ctx) {
    const dbs = await crushDbs(ctx);
    return {
      installed: dbs.length > 0,
      roots: crushRegistryPaths(ctx),
      files: dbs.length,
      note: dbs.length ? undefined : "Crush keeps one database per project",
    };
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const { db, project } of await crushDbs(ctx)) {
      try {
        out.push(...(await parseCrushDb(ctx, db, project)));
      } catch {
        // skip
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    const project = path.dirname(path.dirname(ref.sourcePath));
    const sessions = await parseCrushDb(ctx, ref.sourcePath, project);
    return sessions.find((s) => s.externalId === ref.externalId) ?? sessions[0]!;
  },
};
