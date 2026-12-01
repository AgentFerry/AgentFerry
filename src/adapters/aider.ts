import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
import {
  addMessage,
  collector,
  finalizeSession,
  addFileEdit,
} from "./base.js";
import {
  hashString,
  readTextFile,
  statSafe,
  walkFiles,
} from "../util.js";

const def = agentDef("aider")!;

function aiderRoots(ctx: AdapterContext): string[] {
  const roots = new Set<string>();
  for (const root of ctx.config.scanRoots) roots.add(root);
  if (ctx.env.AIDER_SCAN_ROOTS) {
    for (const root of ctx.env.AIDER_SCAN_ROOTS.split(path.delimiter)) {
      if (root.trim()) roots.add(root.trim());
    }
  }
  if (!roots.size) {
    for (const name of ["code", "projects", "src", "dev", "work", "repos", "git"]) {
      roots.add(path.join(ctx.home, name));
    }
  }
  return [...roots];
}

interface Segment {
  title?: string;
  startedAt?: string;
  lines: string[];
}

function splitSegments(text: string): Segment[] {
  const segments: Segment[] = [];
  let current: Segment = { lines: [] };
  for (const line of text.split(/\r?\n/)) {
    const header = line.match(/^#+\s*aider chat started at\s+(.+)$/i);
    if (header) {
      if (current.lines.some((l) => l.trim()) || current.title) segments.push(current);
      const startedAt = parseAiderTime(header[1] ?? "");
      current = { startedAt, lines: [] };
      continue;
    }
    current.lines.push(line);
  }
  if (current.lines.some((l) => l.trim()) || current.title) segments.push(current);
  return segments;
}

function parseAiderTime(value: string): string | undefined {
  const m = value.match(/(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})/);
  if (!m) return undefined;
  const date = new Date(
    Number(m[1]),
    Number(m[2]) - 1,
    Number(m[3]),
    Number(m[4]),
    Number(m[5]),
    Number(m[6]),
  );
  return Number.isFinite(date.getTime()) ? date.toISOString() : undefined;
}

function parseSegment(
  ctx: AdapterContext,
  file: string,
  segment: Segment,
  index: number,
  fallbackAt: string,
): Promise<Session> {
  const c = collector();
  let role: "user" | "assistant" = "assistant";
  let buffer: string[] = [];
  let title: string | undefined;
  const at = segment.startedAt ?? fallbackAt;

  const flush = () => {
    const text = buffer.join("\n").trim();
    buffer = [];
    if (!text) return;
    addMessage(c, { at }, role, text);
    if (role === "user" && !title) title = text;
  };

  for (const line of segment.lines) {
    if (line.startsWith("> ")) {
      if (role !== "user") flush();
      role = "user";
      buffer.push(line.slice(2));
      continue;
    }
    if (/^####\s*/.test(line)) {
      flush();
      role = "assistant";
      buffer.push(line.replace(/^####\s*/, ""));
      continue;
    }
    if (/^#\s/.test(line) && !buffer.length) continue;
    if (role !== "assistant") {
      flush();
      role = "assistant";
    }
    buffer.push(line);
  }
  flush();

  // Aider's diff blocks look like `#### path`; record touched files when obvious.
  for (const line of segment.lines) {
    const m = line.match(/^####\s+(.+\.(?:py|ts|tsx|js|jsx|go|rs|java|rb|php|cs|cpp|c|h|md|json|yaml|yml|toml|sh|sql))\b/);
    if (m?.[1]) addFileEdit(c, { at }, m[1]);
  }

  return finalizeSession(ctx, {
    agent: def.id,
    externalId: `${hashString(file, 10)}-${index}`,
    title,
    cwd: path.dirname(file),
    createdAt: at,
    updatedAt: fallbackAt,
    sourcePath: file,
    events: c.events,
  });
}

export async function parseAiderFile(ctx: AdapterContext, file: string): Promise<Session[]> {
  const text = await readTextFile(file, 16 * 1024 * 1024);
  if (!text) return [];
  const st = await statSafe(file);
  const mtime = st ? new Date(st.mtimeMs).toISOString() : ctx.now.toISOString();
  const segments = splitSegments(text);
  if (!segments.length) return [];
  const out: Session[] = [];
  for (let i = 0; i < segments.length; i++) {
    out.push(await parseSegment(ctx, file, segments[i]!, i, mtime));
  }
  return out;
}

async function files(ctx: AdapterContext): Promise<string[]> {
  const out: string[] = [];
  for (const root of aiderRoots(ctx)) {
    if (!(await statSafe(root))) continue;
    for await (const file of walkFiles(root, {
      maxDepth: 4,
      maxFiles: 6000,
      match: (name) => name === ".aider.chat.history.md",
    })) {
      out.push(file);
    }
  }
  return out;
}

export const aiderAdapter: Adapter = {
  def,
  async detect(ctx) {
    const found = await files(ctx);
    return {
      installed: found.length > 0,
      roots: aiderRoots(ctx),
      files: found.length,
      note: found.length ? undefined : "set scanRoots in config.json to search your code directories",
    };
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const file of await files(ctx)) {
      try {
        out.push(...(await parseAiderFile(ctx, file)));
      } catch {
        // skip
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    const sessions = await parseAiderFile(ctx, ref.sourcePath);
    return sessions.find((s) => s.externalId === ref.externalId) ?? sessions[0] !;
  },
};
