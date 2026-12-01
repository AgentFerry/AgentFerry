import path from "node:path";
import type { Adapter, AdapterContext, Session, SessionRef } from "../types.js";
import { agentDef } from "../registry.js";
import {
  addMessage,
  addThinking,
  addToolCall,
  addToolResult,
  collector,
  detectPaths,
  finalizeSession,
  normalizeRole,
  parseContent,
  readJsonlObjects,
  timeAt,
} from "./base.js";
import {
  parseTime,
  readJsonFile,
  readTextFile,
  statSafe,
  walkFiles,
} from "../util.js";

const def = agentDef("copilot-cli")!;

function asObj(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function copilotHome(ctx: AdapterContext): string {
  return ctx.env.COPILOT_HOME ?? path.join(ctx.home, ".copilot");
}

function copilotRoots(ctx: AdapterContext): string[] {
  const home = copilotHome(ctx);
  return [path.join(home, "session-state"), path.join(home, "history-session-state")];
}

function parseWorkspaceYaml(text: string | null): { cwd?: string; name?: string } {
  if (!text) return {};
  const cwd = text.match(/^\s*cwd:\s*["']?([^"'\n]+)["']?\s*$/m)?.[1]?.trim();
  const name = text.match(/^\s*name:\s*["']?([^"'\n]+)["']?\s*$/m)?.[1]?.trim();
  return { cwd, name };
}

export async function parseCopilotSession(
  ctx: AdapterContext,
  file: string,
): Promise<Session> {
  const dir = path.dirname(file);
  const workspace = parseWorkspaceYaml(await readTextFile(path.join(dir, "workspace.yaml"), 1_000_000));
  const c = collector();
  let sessionId = path.basename(dir);
  let cwd = workspace.cwd;
  let model: string | undefined;
  let title = workspace.name;
  let createdAt: string | undefined;
  let updatedAt: string | undefined;
  let bad = 0;
  const seenCalls = new Set<string>();

  for await (const rec of readJsonlObjects(file)) {
    const type = String(rec.type ?? "");
    const data = asObj(rec.data) ?? rec;
    const at = timeAt(rec.timestamp ?? rec.time) ?? undefined;
    if (at) {
      createdAt = createdAt ?? at;
      updatedAt = at;
    }
    try {
      if (type === "session.start") {
        sessionId = String(data.sessionId ?? sessionId);
        const context = asObj(data.context);
        if (typeof context?.cwd === "string") cwd = context.cwd;
        if (typeof data.selectedModel === "string") model = data.selectedModel;
        createdAt = createdAt ?? parseTime(data.startTime);
        continue;
      }
      if (type === "session.model_change") {
        const m = data.newModel ?? data.model;
        if (typeof m === "string") model = m;
        continue;
      }
      if (type === "user.message") {
        const content = data.content ?? data.message;
        if (typeof content === "string") addMessage(c, { at }, "user", content);
        else {
          const parsed = parseContent(c, content, "user", { at });
          addMessage(c, { at }, "user", parsed.text, parsed.images);
        }
        continue;
      }
      if (type === "assistant.message") {
        const reasoning = data.reasoningText ?? data.reasoning;
        if (typeof reasoning === "string") addThinking(c, { at }, reasoning);
        const content = data.content ?? data.message;
        if (typeof content === "string") addMessage(c, { at, model }, "assistant", content);
        else {
          const parsed = parseContent(c, content, "assistant", { at, model });
          addMessage(c, { at, model }, "assistant", parsed.text, parsed.images);
        }
        const requests = Array.isArray(data.toolRequests) ? data.toolRequests : [];
        for (const request of requests) {
          const r = asObj(request);
          if (!r) continue;
          const id = String(r.toolCallId ?? r.id ?? "");
          if (id && seenCalls.has(id)) continue;
          if (id) seenCalls.add(id);
          addToolCall(c, { at }, String(r.name ?? r.toolName ?? "tool"), r.arguments ?? r.input, id);
        }
        continue;
      }
      if (type === "tool.execution_start") {
        const id = String(data.toolCallId ?? data.id ?? "");
        if (id && seenCalls.has(id)) continue;
        if (id) seenCalls.add(id);
        addToolCall(c, { at }, String(data.toolName ?? "tool"), data.arguments ?? data.input, id);
        continue;
      }
      if (type === "tool.execution_complete") {
        addToolResult(
          c,
          { at },
          String(data.toolCallId ?? data.id ?? ""),
          String(data.result ?? data.output ?? ""),
          data.success === false,
        );
      }
    } catch {
      bad++;
    }
  }

  return finalizeSession(ctx, {
    agent: def.id,
    externalId: sessionId,
    title,
    cwd,
    createdAt,
    updatedAt,
    model,
    sourcePath: file,
    events: c.events,
    warnings: bad ? [`${bad} unparseable events skipped`] : undefined,
  });
}

export const copilotAdapter: Adapter = {
  def,
  async detect(ctx) {
    return detectPaths(copilotRoots(ctx), {
      match: /^events\.jsonl$/,
      maxDepth: 5,
      maxFiles: 8000,
    });
  },
  async scan(ctx) {
    const out: Session[] = [];
    for (const root of copilotRoots(ctx)) {
      if (!(await statSafe(root))) continue;
      for await (const file of walkFiles(root, {
        maxDepth: 5,
        maxFiles: 12000,
        match: (name) => name === "events.jsonl",
      })) {
        const st = await statSafe(file);
        if (!st || st.size === 0 || st.size > ctx.config.maxFileMb * 1024 * 1024) continue;
        try {
          out.push(await parseCopilotSession(ctx, file));
        } catch {
          // skip
        }
      }
    }
    return out;
  },
  async load(ctx, ref: SessionRef) {
    return parseCopilotSession(ctx, ref.sourcePath);
  },
};
