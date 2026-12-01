import path from "node:path";
import type {
  Adapter,
  AdapterContext,
  AgentDefinition,
  MessageEvent,
  Session,
  SessionRef,
} from "../types.js";
import {
  addMessage,
  addToolCall,
  addToolResult,
  collector,
  detectPaths,
  finalizeSession,
  normalizeRole,
  parseContent,
  timeAt,
} from "./base.js";
import { editorUserDirs } from "../paths.js";
import {
  extractText,
  listDirNames,
  parseJsonLoose,
  parseTime,
  readJsonFile,
  readTextFile,
  statSafe,
  walkFiles,
} from "../util.js";

const EDITORS = [
  "Code",
  "Code - Insiders",
  "VSCodium",
  "Cursor",
  "Windsurf",
  "Trae",
  "Trae CN",
  "Kiro",
  "Qoder",
  "CodeBuddy",
  "Antigravity",
];

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function taskRoots(ctx: AdapterContext, extensionIds: string[], extra: string[]): string[] {
  const roots = new Set<string>();
  for (const userDir of editorUserDirs(ctx, EDITORS)) {
    for (const ext of extensionIds) {
      roots.add(path.join(userDir, "globalStorage", ext, "tasks"));
    }
  }
  for (const e of extra) roots.add(e);
  return [...roots];
}

async function expandProfiles(root: string): Promise<string[]> {
  // <user>/globalStorage/<ext>/tasks -> also <user>/profiles/<id>/globalStorage/<ext>/tasks
  const userDir = root.split(/[\\/]globalStorage[\\/]/)[0];
  if (!userDir) return [root];
  const out = [root];
  const profilesDir = path.join(userDir, "profiles");
  for (const profile of await listDirNames(profilesDir)) {
    const relative = root.slice(userDir.length + 1);
    out.push(path.join(profilesDir, profile, relative));
  }
  return out;
}

function cwdFromText(text: string): string | undefined {
  const patterns = [
    /Current Working Directory\s*\(([^)]+)\)/i,
    /Current Working Directory[:\s]+([^\n<]+)/i,
    /Working directory[:\s]+([^\n<]+)/i,
    /cwd[:\s]+([^\n<]+)/i,
  ];
  for (const re of patterns) {
    const m = text.match(re);
    if (m?.[1]) {
      const value = m[1].trim().replace(/[`"']/g, "");
      if (value && value.length < 400) return value;
    }
  }
  return undefined;
}

interface UiMessage {
  ts?: number;
  type?: string;
  say?: string;
  ask?: string;
  text?: string;
}

export async function parseClineTask(
  ctx: AdapterContext,
  taskDir: string,
  def: AgentDefinition,
): Promise<Session> {
  const id = path.basename(taskDir);
  const dirTime = parseTime(Number(id)) ?? undefined;
  const history = await readJsonFile<unknown>(path.join(taskDir, "api_conversation_history.json"));
  const rawUi = await readJsonFile<unknown>(path.join(taskDir, "ui_messages.json"));
  const ui: UiMessage[] = Array.isArray(rawUi) ? (rawUi as UiMessage[]) : [];
  const metadata =
    (await readJsonFile<Record<string, unknown>>(path.join(taskDir, "task_metadata.json"))) ?? {};
  const c = collector();
  let title: string | undefined;
  let cwd: string | undefined;
  let model: string | undefined;
  let createdAt = dirTime;
  let updatedAt = dirTime;
  let bad = 0;

  for (const message of ui) {
    const at = parseTime(message.ts);
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    if (!cwd && message.text) cwd = cwdFromText(message.text);
    if (message.say === "api_req_started" && message.text) {
      const info = asObj(parseJsonLoose(message.text));
      if (info) {
        const input = Number(info.tokensIn ?? 0) || 0;
        const output = Number(info.tokensOut ?? 0) || 0;
        const cached = Number(info.cacheReads ?? 0) || 0;
        if (input || output) {
          c.tokens ??= {};
          c.tokens.input = (c.tokens.input ?? 0) + input;
          c.tokens.output = (c.tokens.output ?? 0) + output;
          if (cached) c.tokens.cached = (c.tokens.cached ?? 0) + cached;
        }
        if (typeof info.modelId === "string") model = info.modelId;
      }
    }
    if (message.say === "tool" && message.text) {
      const info = asObj(parseJsonLoose(message.text));
      if (info) {
        const tool = String(info.tool ?? info.name ?? "tool");
        const callId = String(info.toolId ?? info.id ?? "");
        addToolCall(c, { at }, tool, info, callId);
        if (info.result != null) addToolResult(c, { at }, callId, extractText(info.result));
      }
    }
  }

  if (Array.isArray(history)) {
    for (const raw of history) {
      const msg = asObj(raw);
      if (!msg) continue;
      try {
        const role = normalizeRole(msg.role);
        const parsed = parseContent(c, msg.content, role, { at: dirTime });
        if (parsed.text.trim() || parsed.images) {
          addMessage(c, { at: dirTime }, role, parsed.text, parsed.images);
        }
      } catch {
        bad++;
      }
    }
  } else {
    for (const message of ui) {
      const at = parseTime(message.ts);
      const text = message.text ?? "";
      if (!text) continue;
      if (message.say === "task") {
        title = title ?? text;
        addMessage(c, { at }, "user", text);
      } else if (message.say === "user_feedback") {
        addMessage(c, { at }, "user", text);
      } else if (
        message.say === "text" ||
        message.say === "completion_result" ||
        message.ask === "completion_result"
      ) {
        addMessage(c, { at }, "assistant", text);
      }
    }
  }

  if (!title) {
    const metaTitle = metadata.title ?? metadata.task;
    if (typeof metaTitle === "string") title = metaTitle;
  }
  if (!title) {
    const first = c.events.find(
      (e): e is MessageEvent => e.kind === "message" && e.role === "user" && !!e.text,
    );
    title = first?.text;
  }
  if (!cwd && typeof metadata.cwd === "string") cwd = metadata.cwd;
  if (!cwd) {
    for (const message of ui) {
      if (message.text) {
        cwd = cwdFromText(message.text);
        if (cwd) break;
      }
    }
  }

  return finalizeSession(ctx, {
    agent: def.id,
    externalId: id,
    title,
    cwd,
    createdAt,
    updatedAt,
    model,
    sourcePath: taskDir,
    events: c.events,
    tokens: c.tokens,
    warnings: bad ? [`${bad} unparseable messages skipped`] : undefined,
  });
}

export function createClineLikeAdapter(
  def: AgentDefinition,
  extensionIds: string[],
  extraRootDirs: (ctx: AdapterContext) => string[] = () => [],
): Adapter {
  const roots = (ctx: AdapterContext) =>
    taskRoots(ctx, extensionIds, extraRootDirs(ctx));
  async function allTaskDirs(ctx: AdapterContext): Promise<string[]> {
    const dirs = new Set<string>();
    for (const base of roots(ctx)) {
      for (const root of await expandProfiles(base)) {
        if (!(await statSafe(root))) continue;
        for (const name of await listDirNames(root)) {
          const dir = path.join(root, name);
          if (
            (await statSafe(path.join(dir, "api_conversation_history.json"))) ||
            (await statSafe(path.join(dir, "ui_messages.json")))
          ) {
            dirs.add(dir);
          }
        }
        // Some Cline builds nest tasks one level deeper.
        for await (const file of walkFiles(root, {
          maxDepth: 2,
          maxFiles: 5000,
          match: (n) => n === "api_conversation_history.json",
        })) {
          dirs.add(path.dirname(file));
        }
      }
    }
    return [...dirs];
  }

  return {
    def,
    async detect(ctx) {
      const dirs = await allTaskDirs(ctx);
      const existing: string[] = [];
      for (const root of roots(ctx)) {
        if (await statSafe(root)) existing.push(root);
      }
      return {
        installed: existing.length > 0 || dirs.length > 0,
        roots: existing,
        files: dirs.length,
      };
    },
    async scan(ctx) {
      const out: Session[] = [];
      for (const dir of await allTaskDirs(ctx)) {
        try {
          out.push(await parseClineTask(ctx, dir, def));
        } catch {
          // skip
        }
      }
      return out;
    },
    async load(ctx, ref: SessionRef) {
      return parseClineTask(ctx, ref.sourcePath, def);
    },
  };
}
