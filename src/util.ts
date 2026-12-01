import { createHash } from "node:crypto";
import { createReadStream } from "node:fs";
import {
  access,
  mkdir,
  readFile,
  readdir,
  rename,
  stat,
  writeFile,
} from "node:fs/promises";
import { createInterface } from "node:readline";
import path from "node:path";

export async function pathExists(p: string): Promise<boolean> {
  try {
    await access(p);
    return true;
  } catch {
    return false;
  }
}

export async function statSafe(p: string) {
  try {
    return await stat(p);
  } catch {
    return null;
  }
}

export async function readJsonFile<T = unknown>(p: string): Promise<T | null> {
  try {
    const raw = await readFile(p, "utf8");
    return JSON.parse(raw) as T;
  } catch {
    return null;
  }
}

export async function readTextFile(p: string, maxBytes = 64 * 1024 * 1024) {
  const st = await statSafe(p);
  if (!st || !st.isFile() || st.size > maxBytes) return null;
  try {
    return await readFile(p, "utf8");
  } catch {
    return null;
  }
}

/** Streams a JSONL file, skipping malformed/partial lines instead of failing. */
export async function* readJsonLines(
  file: string,
  maxBytes = 128 * 1024 * 1024,
): AsyncGenerator<Record<string, unknown>> {
  const st = await statSafe(file);
  if (!st || !st.isFile() || st.size > maxBytes) return;
  const stream = createReadStream(file, { encoding: "utf8" });
  const rl = createInterface({ input: stream, crlfDelay: Infinity });
  try {
    for await (const line of rl) {
      const trimmed = line.trim();
      if (!trimmed || trimmed[0] !== "{" && trimmed[0] !== "[") continue;
      try {
        const parsed = JSON.parse(trimmed);
        if (parsed && typeof parsed === "object") {
          yield parsed as Record<string, unknown>;
        }
      } catch {
        // A session being written right now can end in a partial line.
      }
    }
  } finally {
    rl.close();
    stream.destroy();
  }
}

export function parseJsonLoose(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

export interface WalkOptions {
  maxDepth?: number;
  maxFiles?: number;
  ignore?: Set<string>;
  match?: (name: string) => boolean;
}

const DEFAULT_IGNORE = new Set([
  "node_modules",
  ".git",
  "dist",
  "build",
  "release",
  ".next",
  ".cache",
  "target",
  "vendor",
  "__pycache__",
]);

/** Breadth-limited recursive file walk that never throws on permissions. */
export async function* walkFiles(
  root: string,
  opts: WalkOptions = {},
): AsyncGenerator<string> {
  const maxDepth = opts.maxDepth ?? 6;
  const maxFiles = opts.maxFiles ?? 20000;
  const ignore = opts.ignore ?? DEFAULT_IGNORE;
  const queue: Array<{ dir: string; depth: number }> = [{ dir: root, depth: 0 }];
  let count = 0;
  while (queue.length) {
    const { dir, depth } = queue.shift()!;
    let entries;
    try {
      entries = await readdir(dir, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (depth < maxDepth && !ignore.has(entry.name)) {
          queue.push({ dir: full, depth: depth + 1 });
        }
      } else if (entry.isFile()) {
        if (!opts.match || opts.match(entry.name)) {
          yield full;
          if (++count >= maxFiles) return;
        }
      }
    }
  }
}

export async function listDirNames(dir: string): Promise<string[]> {
  try {
    const entries = await readdir(dir, { withFileTypes: true });
    return entries.filter((e) => e.isDirectory()).map((e) => e.name);
  } catch {
    return [];
  }
}

export async function listFiles(dir: string): Promise<string[]> {
  try {
    const entries = await readdir(dir, { withFileTypes: true });
    return entries.filter((e) => e.isFile()).map((e) => e.name);
  } catch {
    return [];
  }
}

export function nowIso(): string {
  return new Date().toISOString();
}

export function parseTime(value: unknown): string | undefined {
  if (value == null) return undefined;
  let n: number | undefined;
  if (typeof value === "number") n = value;
  else if (typeof value === "string") {
    const trimmed = value.trim();
    if (!trimmed) return undefined;
    if (/^\d+(\.\d+)?$/.test(trimmed)) n = Number(trimmed);
    else {
      const t = Date.parse(trimmed);
      return Number.isFinite(t) ? new Date(t).toISOString() : undefined;
    }
  }
  if (n == null || !Number.isFinite(n)) return undefined;
  // Heuristic: seconds vs milliseconds. Anything before 1973 in ms is not a real session.
  if (n > 0 && n < 1e11) n *= 1000;
  const d = new Date(n);
  return Number.isFinite(d.getTime()) ? d.toISOString() : undefined;
}

export function timeFromFilename(name: string): string | undefined {
  const iso = name.match(/(20\d{2})-(\d{2})-(\d{2})[T_ -](\d{2})[-:]?(\d{2})[-:]?(\d{2})/);
  if (iso) {
    const [, y, mo, d, h, mi, s] = iso;
    return new Date(`${y}-${mo}-${d}T${h}:${mi}:${s}Z`).toISOString();
  }
  const epoch = name.match(/(?:^|[^0-9])(1[6-9]\d{11})(?:[^0-9]|$)/);
  if (epoch) return new Date(Number(epoch[1])).toISOString();
  return undefined;
}

const ANSI = /\u001b\[[0-9;]*[a-zA-Z]/g;
const REMINDER = /<system-reminder>[\s\S]*?<\/system-reminder>/gi;
const ENV_DETAILS = /<environment_details>[\s\S]*?<\/environment_details>/gi;
const USER_INFO = /<user_info>[\s\S]*?<\/user_info>/gi;

export function cleanText(input: string): string {
  return input
    .replace(ANSI, "")
    .replace(REMINDER, "")
    .replace(ENV_DETAILS, "")
    .replace(USER_INFO, "")
    .replace(/\u0000/g, "")
    .replace(/\r\n/g, "\n")
    .replace(/[ \t]+\n/g, "\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

export function truncate(input: string, max: number): string {
  if (input.length <= max) return input;
  return input.slice(0, Math.max(0, max - 1)).trimEnd() + "…";
}

export function titleFromText(text: string, fallback = "Untitled session", max = 92) {
  const cleaned = cleanText(text)
    .replace(/^#{1,6}\s+/gm, "")
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/[*_`>#]/g, "")
    .split("\n")
    .map((l) => l.trim())
    .find((l) => l.length > 0);
  return truncate(cleaned || fallback, max);
}

export function hashString(input: string, length = 12): string {
  return createHash("sha1").update(input).digest("hex").slice(0, length);
}

/** Makes an id safe for a filename / URL while staying deterministic. */
export function safeId(input: string): string {
  return input.replace(/[^a-zA-Z0-9._-]+/g, "_").slice(0, 120);
}

export function extractText(value: unknown): string {
  if (value == null) return "";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  if (Array.isArray(value)) {
    return value.map(extractText).filter(Boolean).join("\n");
  }
  if (typeof value === "object") {
    const obj = value as Record<string, unknown>;
    for (const key of ["text", "content", "message", "value", "output", "result", "delta"]) {
      if (key in obj) {
        const text = extractText(obj[key]);
        if (text) return text;
      }
    }
  }
  return "";
}

export function stringifyInput(input: unknown): string {
  if (input == null) return "";
  if (typeof input === "string") return input;
  try {
    return JSON.stringify(input);
  } catch {
    return String(input);
  }
}

export function summarizeInput(input: unknown, max = 140): string {
  const s = stringifyInput(input).replace(/\s+/g, " ").trim();
  return truncate(s, max);
}

export async function mapLimit<T, R>(
  items: T[],
  limit: number,
  fn: (item: T, index: number) => Promise<R>,
): Promise<R[]> {
  const results = new Array<R>(items.length);
  let next = 0;
  async function worker() {
    while (true) {
      const i = next++;
      if (i >= items.length) return;
      results[i] = await fn(items[i], i);
    }
  }
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
  return results;
}

export async function ensureDir(dir: string): Promise<void> {
  await mkdir(dir, { recursive: true });
}

export async function writeFileAtomic(file: string, data: string | Uint8Array): Promise<void> {
  await ensureDir(path.dirname(file));
  const tmp = `${file}.${process.pid}.${Date.now()}.tmp`;
  await writeFile(tmp, data);
  await rename(tmp, file);
}

export function expandHome(input: string, home: string): string {
  if (input === "~") return home;
  if (input.startsWith("~/") || input.startsWith("~\\")) {
    return path.join(home, input.slice(2));
  }
  return input;
}

export function encodeProjectDir(cwd: string): string {
  return cwd.replace(/[^a-zA-Z0-9]/g, "-");
}

/** Decodes Claude-style `-Users-me-code` slugs when no cwd is in the file. */
export function decodeSlug(slug: string): string {
  if (/^[A-Za-z]--/.test(slug)) {
    return slug.replace(/^([A-Za-z])--/, "$1:\\").replace(/-/g, "\\");
  }
  return slug.replace(/^-/, "/").replace(/-/g, "/");
}

export function isSubpath(parent: string, child: string): boolean {
  const rel = path.relative(parent, child);
  return !!rel && !rel.startsWith("..") && !path.isAbsolute(rel);
}
