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
  normalizeRole,
  parseContent,
  readJsonlObjects,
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

const def = agentDef("goose")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function gooseDataDirs(ctx: AdapterContext): string[] {
  const dirs = new Set<string>();
  if (ctx.env.GOOSE_PATH_ROOT) {
    dirs.add(path.join(ctx.env.GOOSE_PATH_ROOT, "data", "sessions"));
    dirs.add(path.join(ctx.env.GOOSE_PATH_ROOT, "sessions"));
  }
  dirs.add(path.join(xdgDataDir(ctx), "goose", "sessions"));
  dirs.add(path.join(ctx.home, ".local", "share", "goose", "sessions"));
  dirs.add(path.join(ctx.home, "Library", "Application Support", "Block", "goose"));
  if (ctx.env.APPDATA) dirs.add(path.join(ctx.env.APPDATA, "Block", "goose", "data", "sessions"));
  return [...dirs];
}

function gooseDbs(ctx: AdapterContext): string[] {
  const out = new Set<string>();
  for (const dir of gooseDataDirs(ctx)) {
    out.add(path.join(dir, "sessions.db"));
    out.add(path.join(dir, "sessions", "sessions.db"));
  }
  return [...out];
}

interface GooseSessionRow {
  id: string;
  name?: string;
  description?: string;
  working_dir?: string;
  created_at?: unknown;
  updated_at?: unknown;
  provider_name?: string;
  model_config_json?: string;
}

interface GooseMessageRow {
  session_id: string;
  role?: string;
  content_json?: string;
  created_timestamp?: unknown;
  id?: number;
}

async function parseGooseDb(ctx: AdapterContext, dbFile: string): Promise<Session[]> {
  const db = await openSqlite(dbFile);
  if (!db) return [];
  try {
    const sessions = await db.all<GooseSessionRow>("SELECT * FROM sessions");
    const messages = await db.all<GooseMessageRow>(
      "SELECT * FROM messages ORDER BY session_id, id",
    );
    const bySession = new Map<string, GooseMessageRow[]>();
    for (const message of messages) {
      const list = bySession.get(message.session_id) ?? [];
      list.push(message);
      bySession.set(message.session_id, list);
    }
    const out: Session[] = [];
    for (const row of sessions) {
      const c = collector();
      let model: string | undefined;
      if (row.model_config_json) {
        const config = asObj(parseJsonLoose(row.model_config_json));
        if (config) {
          model = [config.provider, config.model].filter(Boolean).join("/") || undefined;
        }
      }
      let updatedAt = parseTime(row.updated_at ?? row.created_at);
      for (const message of bySession.get(row.id) ?? []) {
        const at = parseTime(message.created_timestamp) ?? updatedAt;
        const role = normalizeRole(message.role);
        let content: unknown = message.content_json;
        if (typeof content === "string") content = parseJsonLoose(content);
        if (content == null) continue;
        const blocks = Array.isArray(content) ? content : [content];
        let text = "";
        let images = 0;
        for (const block of blocks) {
          const obj = asObj(block);
          if (!obj) {
            text += (text ? "\n" : "") + extractText(block);
            continue;
          }
          const parsed = parseContent(c, [obj], role, { at, model });
          text += parsed.text;
          images += parsed.images;
        }
        if (text.trim() || images) addMessage(c, { at, model }, role, text, images);
      }
      if (!c.events.length) continue;
      out.push(
        await finalizeSession(ctx, {
          agent: def.id,
          externalId: row.id,
          title: row.name || row.description,
          cwd: row.working_dir,
          createdAt: parseTime(row.created_at),
          updatedAt: parseTime(row.updated_at) ?? updatedAt,
          model,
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

async function parseGooseJsonl(ctx: AdapterContext, file: string): Promise<Session> {
  const c = collector();
  let id = path.basename(file, ".jsonl");
  let cwd: string | undefined;
  let title: string | undefined;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  for await (const rec of readJsonlObjects(file)) {
    if (typeof rec.id === "string" && !rec.role) {
      id = rec.id;
      cwd = typeof rec.working_dir === "string" ? rec.working_dir : cwd;
      title = typeof rec.description === "string" ? rec.description : title;
      createdAt = createdAt ?? parseTime(rec.created_at);
      updatedAt = updatedAt ?? parseTime(rec.updated_at);
      continue;
    }
    const at = timeAt(rec.created ?? rec.timestamp ?? rec.created_at);
    const role = normalizeRole(rec.role);
    const content = rec.content ?? rec.content_json;
    const parsed = parseContent(c, typeof content === "string" ? parseJsonLoose(content) : content, role, { at });
    if (parsed.text.trim() || parsed.images) addMessage(c, { at }, role, parsed.text, parsed.images);
  }
  return finalizeSession(ctx, {
    agent: def.id,
    externalId: id,
    title,
    cwd,
    createdAt,
    updatedAt,
    sourcePath: file,
    events: c.events,
  });
}

export const gooseAdapter: Adapter = {
  def,
  async detect(ctx) {
    const dbs = [];
    for (const file of gooseDbs(ctx)) if (await statSafe(file)) dbs.push(file);
    let files = dbs.length;
    for (const dir of gooseDataDirs(ctx)) {
      if (!(await statSafe(dir))) continue;
      for await (const file of walkFiles(dir, {
        maxDepth: 2,
        maxFiles: 3000,
        match: (n) => n.endsWith(".jsonl"),
      })) files++;
    }
    return { installed: dbs.length > 0 || files > 0, roots: gooseDataDirs(ctx), files };
  },
  async scan(ctx) {
    const out: Session[] = [];
    let sawDb = false;
    for (const db of gooseDbs(ctx)) {
      if (!(await statSafe(db))) continue;
      sawDb = true;
      try {
        out.push(...(await parseGooseDb(ctx, db)));
      } catch {
        // fall through to JSONL
      }
    }
    if (!sawDb || !out.length) {
      for (const dir of gooseDataDirs(ctx)) {
        if (!(await statSafe(dir))) continue;
        for await (const file of walkFiles(dir, {
          maxDepth: 2,
          maxFiles: 5000,
          match: (n) => n.endsWith(".jsonl"),
        })) {
          try {
            out.push(await parseGooseJsonl(ctx, file));
          } catch {
            // skip
          }
        }
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    if (ref.sourcePath.endsWith(".db")) {
      const sessions = await parseGooseDb(ctx, ref.sourcePath);
      return sessions.find((s) => s.externalId === ref.externalId) ?? sessions[0]!;
    }
    return parseGooseJsonl(ctx, ref.sourcePath);
  },
};

// Keep imports referenced for older Goose builds.
void addThinking;
void addToolCall;
void addToolResult;
void readJsonFile;
