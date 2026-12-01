import path from "node:path";
import { fileURLToPath } from "node:url";
import type {
  Adapter,
  AdapterContext,
  AgentDefinition,
  Session,
  SessionRef,
} from "../types.js";
import {
  addMessage,
  addThinking,
  addToolCall,
  addToolResult,
  collector,
  finalizeSession,
  normalizeRole,
  type Collector,
} from "./base.js";
import { openSqlite, blobToBytes } from "../sqlite.js";
import { editorUserDirs } from "../paths.js";
import {
  extractText,
  hashString,
  listDirNames,
  listFiles,
  parseJsonLoose,
  parseTime,
  readJsonFile,
  statSafe,
  walkFiles,
} from "../util.js";

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function decodeDbValue(value: unknown): string | null {
  if (typeof value === "string") return value;
  const bytes = blobToBytes(value);
  if (bytes) return Buffer.from(bytes).toString("utf8");
  return null;
}

function folderFromWorkspace(raw: unknown): string | undefined {
  const obj = asObj(raw);
  if (!obj) return undefined;
  const folder = obj.folder ?? obj.workspace;
  if (typeof folder !== "string") return undefined;
  if (folder.startsWith("file://")) {
    try {
      return fileURLToPath(folder);
    } catch {
      let decoded = decodeURIComponent(folder.replace(/^file:\/\//, ""));
      if (/^\/[A-Za-z]:/.test(decoded)) decoded = decoded.slice(1);
      return decoded;
    }
  }
  return folder;
}

function bubbleAt(value: unknown): string | undefined {
  const obj = asObj(value);
  if (!obj) return undefined;
  return parseTime(
    obj.timestamp ?? obj.createdAt ?? obj.time ?? obj.ts ?? obj.created_at,
  );
}

function addBubble(c: Collector, raw: unknown, fallbackAt?: string) {
  const obj = asObj(raw);
  if (!obj) {
    const text = extractText(raw);
    if (text) addMessage(c, { at: fallbackAt }, "assistant", text);
    return;
  }
  const at = bubbleAt(obj) ?? fallbackAt;
  const rawType = obj.type ?? obj.role ?? obj.speaker ?? obj.author;
  let role = normalizeRole(rawType);
  if (rawType === 1 || rawType === "1") role = "user";
  if (rawType === 2 || rawType === "2") role = "assistant";
  if (rawType === "ai" || rawType === "bot") role = "assistant";
  if (rawType === "human") role = "user";

  const tool = asObj(obj.toolCall) ?? asObj(obj.tool);
  if (tool) {
    addToolCall(
      c,
      { at },
      String(tool.name ?? tool.toolName ?? "tool"),
      tool.arguments ?? tool.input,
      String(tool.id ?? tool.callId ?? ""),
    );
    return;
  }
  const text = extractText(
    obj.text ?? obj.richText ?? obj.content ?? obj.message ?? obj.value ?? obj.markdown,
  );
  if (!text.trim() && !obj.codeBlocks) return;
  const images = Array.isArray(obj.images) ? obj.images.length : 0;
  addMessage(c, { at }, role, text, images);
}

interface Draft {
  externalId: string;
  title?: string;
  cwd?: string;
  createdAt?: string;
  updatedAt?: string;
  model?: string;
  events: ReturnType<typeof collector>["events"];
  sourcePath: string;
}

function parseComposer(
  c: Collector,
  obj: Record<string, unknown>,
  key: string,
  cwd: string | undefined,
  sourcePath: string,
  index: number,
): Draft | null {
  const conversation =
    (Array.isArray(obj.conversation) && obj.conversation) ||
    (Array.isArray(obj.bubbles) && obj.bubbles) ||
    (Array.isArray(obj.messages) && obj.messages) ||
    undefined;
  if (!conversation) return null;
  let title: string | undefined;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let model: string | undefined;
  for (const bubble of conversation) {
    addBubble(c, bubble);
    const b = asObj(bubble);
    if (b) {
      if (!title && (b.type === 1 || b.type === "1" || b.type === "user")) {
        title = extractText(b.text ?? b.content ?? "");
      }
      if (typeof b.modelName === "string") model = b.modelName;
      createdAt = createdAt ?? bubbleAt(b);
      updatedAt = bubbleAt(b) ?? updatedAt;
    }
  }
  if (!c.events.length) return null;
  const name = obj.name ?? obj.title ?? obj.chatTitle;
  if (typeof name === "string" && name.trim()) title = name;
  const config = asObj(obj.modelConfig);
  if (config && typeof config.modelName === "string") model = config.modelName;
  const externalId = String(
    obj.composerId ??
      obj.composerId2 ??
      obj.conversationId ??
      obj.tabId ??
      obj.id ??
      `${key}-${index}-${hashString(JSON.stringify(conversation).slice(0, 200))}`,
  );
  return {
    externalId,
    title,
    cwd,
    createdAt: parseTime(obj.createdAt ?? obj.created_at) ?? createdAt,
    updatedAt: parseTime(obj.lastUpdatedAt ?? obj.updatedAt) ?? updatedAt,
    model,
    events: c.events,
    sourcePath,
  };
}

function extractChatValue(
  value: unknown,
  key: string,
  cwd: string | undefined,
  sourcePath: string,
  drafts: Draft[],
  depth = 0,
) {
  if (depth > 4 || value == null) return;
  if (Array.isArray(value)) {
    value.forEach((v, i) => {
      const obj = asObj(v);
      if (obj && (obj.conversation || obj.bubbles || obj.messages || obj.composerId)) {
        const c = collector();
        const draft = parseComposer(c, obj, key, cwd, sourcePath, i);
        if (draft) drafts.push(draft);
      } else {
        extractChatValue(v, key, cwd, sourcePath, drafts, depth + 1);
      }
    });
    return;
  }
  const obj = asObj(value);
  if (!obj) return;

  let parsedAny = false;
  if (Array.isArray(obj.allComposers)) {
    obj.allComposers.forEach((composer, i) => {
      const co = asObj(composer);
      if (!co) return;
      const c = collector();
      const draft = parseComposer(c, co, key, cwd, sourcePath, i);
      if (draft) drafts.push(draft);
    });
    parsedAny = true;
  }
  if (Array.isArray(obj.tabs)) {
    obj.tabs.forEach((tab, i) => {
      const t = asObj(tab);
      if (!t) return;
      const conversations = Array.isArray(t.conversations)
        ? t.conversations
        : [t];
      conversations.forEach((conversation, j) => {
        const co = asObj(conversation);
        if (!co) return;
        const c = collector();
        const draft = parseComposer(c, co, key, cwd, sourcePath, i * 100 + j);
        if (draft) drafts.push(draft);
      });
    });
    parsedAny = true;
  }
  if (Array.isArray(obj.conversations)) {
    obj.conversations.forEach((conversation, i) => {
      const co = asObj(conversation);
      if (!co) return;
      const c = collector();
      const draft = parseComposer(c, co, key, cwd, sourcePath, i);
      if (draft) drafts.push(draft);
    });
    parsedAny = true;
  }
  if (parsedAny) return;
  if (obj.conversation || obj.bubbles || obj.messages || obj.composerId) {
    const c = collector();
    const draft = parseComposer(c, obj, key, cwd, sourcePath, 0);
    if (draft) drafts.push(draft);
    return;
  }
  for (const item of Object.values(obj)) {
    extractChatValue(item, key, cwd, sourcePath, drafts, depth + 1);
  }
}

async function parseStateDb(
  dbFile: string,
  cwd: string | undefined,
  drafts: Draft[],
) {
  const db = await openSqlite(dbFile);
  if (!db) return;
  try {
    const rows = await db.all<Record<string, unknown>>("SELECT key, value FROM ItemTable");
    for (const row of rows) {
      const key = String(row.key ?? "");
      if (!/chat|composer|conversation|aichat|cascade|agent/i.test(key)) continue;
      const text = decodeDbValue(row.value);
      if (!text || text.length < 2 || text.length > 64 * 1024 * 1024) continue;
      if (!text.trim().startsWith("{") && !text.trim().startsWith("[")) continue;
      const value = parseJsonLoose(text);
      if (value) extractChatValue(value, key, cwd, dbFile, drafts);
    }
  } catch {
    // Different VS Code builds keep different tables/keys.
  } finally {
    db.close();
  }
}

async function parseChatSessionFile(
  file: string,
  cwd: string | undefined,
  drafts: Draft[],
) {
  const raw = await readJsonFile<Record<string, unknown>>(file);
  if (!raw) return;
  const c = collector();
  const requests = Array.isArray(raw.requests) ? raw.requests : [];
  let title: string | undefined;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let model: string | undefined;
  for (const request of requests) {
    const r = asObj(request);
    if (!r) continue;
    const at = parseTime(r.timestamp);
    createdAt = createdAt ?? at;
    updatedAt = at ?? updatedAt;
    const message = asObj(r.message);
    const userText = extractText(message?.text ?? r.message ?? r.prompt);
    if (userText) {
      addMessage(c, { at }, "user", userText);
      title = title ?? userText;
    }
    const responses = Array.isArray(r.response) ? r.response : [];
    for (const response of responses) {
      const text = extractText(response);
      if (text) addMessage(c, { at }, "assistant", text);
      const ro = asObj(response);
      if (ro && typeof ro.modelId === "string") model = ro.modelId;
    }
  }
  if (!c.events.length) return;
  const fileTitle = raw.chatTitle ?? raw.title ?? raw.customTitle;
  if (typeof fileTitle === "string" && fileTitle.trim()) title = fileTitle;
  drafts.push({
    externalId: String(
      raw.sessionId ?? raw.chatId ?? raw.id ?? path.basename(file, ".json"),
    ),
    title,
    cwd,
    createdAt,
    updatedAt,
    model,
    events: c.events,
    sourcePath: file,
  });
}

async function expandUserDirs(userDir: string): Promise<string[]> {
  const out = new Set<string>([userDir]);
  for (const profile of await listDirNames(path.join(userDir, "profiles"))) {
    out.add(path.join(userDir, "profiles", profile));
  }
  return [...out];
}

async function collectDrafts(ctx: AdapterContext, apps: string[]): Promise<Draft[]> {
  const drafts: Draft[] = [];
  for (const userDir of editorUserDirs(ctx, apps)) {
    if (!(await statSafe(userDir))) continue;
    for (const dir of await expandUserDirs(userDir)) {
      for (const dbName of ["globalStorage", "workspaceStorage"]) {
        const base = path.join(dir, dbName);
        if (!(await statSafe(base))) continue;
        if (dbName === "globalStorage") {
          const db = path.join(base, "state.vscdb");
          if (await statSafe(db)) await parseStateDb(db, undefined, drafts);
          for (const chatDir of ["emptyWindowChatSessions", "chatSessions"]) {
            const full = path.join(base, chatDir);
            for (const file of await listFiles(full)) {
              if (file.endsWith(".json")) await parseChatSessionFile(path.join(full, file), undefined, drafts);
            }
          }
        } else {
          for (const ws of await listDirNames(base)) {
            const wsDir = path.join(base, ws);
            const workspace = await readJsonFile<unknown>(path.join(wsDir, "workspace.json"));
            const cwd = folderFromWorkspace(workspace);
            const db = path.join(wsDir, "state.vscdb");
            if (await statSafe(db)) await parseStateDb(db, cwd, drafts);
            const chatDir = path.join(wsDir, "chatSessions");
            for (const file of await listFiles(chatDir)) {
              if (file.endsWith(".json")) await parseChatSessionFile(path.join(chatDir, file), cwd, drafts);
            }
          }
        }
      }
    }
  }
  return drafts;
}

function dedupe(drafts: Draft[]): Draft[] {
  const map = new Map<string, Draft>();
  for (const draft of drafts) {
    const prev = map.get(draft.externalId);
    if (!prev || draft.events.length > prev.events.length) map.set(draft.externalId, draft);
    else if (
      draft.events.length === prev.events.length &&
      (draft.updatedAt ?? "") > (prev.updatedAt ?? "")
    ) {
      map.set(draft.externalId, draft);
    }
  }
  return [...map.values()];
}

export function createVscodeAdapter(def: AgentDefinition, apps: string[]): Adapter {
  async function loadDrafts(ctx: AdapterContext): Promise<Draft[]> {
    return dedupe(await collectDrafts(ctx, apps));
  }
  async function toSessions(ctx: AdapterContext, drafts: Draft[]): Promise<Session[]> {
    const out: Session[] = [];
    for (const draft of drafts) {
      out.push(
        await finalizeSession(ctx, {
          agent: def.id,
          externalId: draft.externalId,
          title: draft.title,
          cwd: draft.cwd,
          createdAt: draft.createdAt,
          updatedAt: draft.updatedAt,
          model: draft.model,
          sourcePath: draft.sourcePath,
          events: draft.events,
        }),
      );
    }
    return out;
  }
  return {
    def,
    async detect(ctx) {
      const userDirs = editorUserDirs(ctx, apps);
      let installed = false;
      let files = 0;
      for (const dir of userDirs) {
        if (!(await statSafe(dir))) continue;
        installed = true;
        for (const sub of ["globalStorage/state.vscdb", "workspaceStorage"]) {
          if (await statSafe(path.join(dir, sub))) files++;
        }
      }
      return { installed, roots: userDirs, files };
    },
    async scan(ctx) {
      return toSessions(ctx, await loadDrafts(ctx));
    },
    async load(ctx, ref: SessionRef) {
      const drafts = await loadDrafts(ctx);
      const draft = drafts.find((d) => d.externalId === ref.externalId);
      if (!draft) throw new Error("session no longer available in the editor store");
      return (await toSessions(ctx, [draft]))[0]!;
    },
  };
}

// Re-exported for tests.
export const __vscodeInternals = {
  folderFromWorkspace,
  extractChatValue,
  parseStateDb,
};
