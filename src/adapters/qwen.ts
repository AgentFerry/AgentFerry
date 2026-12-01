import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
import { decodeSlug, statSafe, walkFiles } from "../util.js";
import { parseClaudeLikeFile, type ClaudeLikeOptions } from "./claude-like.js";
import { parseGeminiFile } from "./gemini.js";

const def = agentDef("qwen-code")!;

export function qwenRoot(ctx: AdapterContext): string {
  return ctx.env.QWEN_HOME ?? path.join(ctx.home, ".qwen");
}

const claudeOpts: ClaudeLikeOptions = {
  def,
  filenameAsId: true,
  roots: () => [],
  cwdFromFile: (file) => {
    const projectDir = path.dirname(path.dirname(file));
    const name = path.basename(projectDir);
    return name && name !== "projects" && name !== "tmp" ? decodeSlug(name) : undefined;
  },
};

function isLegacyTmp(ctx: AdapterContext, file: string) {
  const rel = path.relative(qwenRoot(ctx), file).split(path.sep);
  return rel[0] === "tmp";
}

async function qwenFiles(ctx: AdapterContext): Promise<string[]> {
  const root = qwenRoot(ctx);
  if (!(await statSafe(root))) return [];
  const files: string[] = [];
  for await (const file of walkFiles(root, {
    maxDepth: 7,
    maxFiles: 15000,
    match: (name) => /\.(jsonl|json)$/i.test(name),
  })) {
    const normalized = file.replace(/\\/g, "/");
    if (/\/chats\//.test(normalized) || /\/projects\/[^/]+\/[^/]+\.jsonl$/.test(normalized)) {
      files.push(file);
    }
  }
  return files;
}

export const qwenAdapter: Adapter = {
  def,
  async detect(ctx) {
    const root = qwenRoot(ctx);
    if (!(await statSafe(root))) return { installed: false, roots: [], files: 0 };
    return { installed: true, roots: [root], files: (await qwenFiles(ctx)).length };
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const file of await qwenFiles(ctx)) {
      const st = await statSafe(file);
      if (!st || st.size === 0 || st.size > ctx.config.maxFileMb * 1024 * 1024) continue;
      try {
        if (file.endsWith(".jsonl") && !isLegacyTmp(ctx, file)) {
          out.push(await parseClaudeLikeFile(ctx, file, claudeOpts));
        } else {
          out.push(await parseGeminiFile(ctx, file, def.id));
        }
      } catch {
        // skip
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    if (ref.sourcePath.endsWith(".jsonl") && !isLegacyTmp(ctx, ref.sourcePath)) {
      return parseClaudeLikeFile(ctx, ref.sourcePath, claudeOpts);
    }
    return parseGeminiFile(ctx, ref.sourcePath, def.id);
  },
};
