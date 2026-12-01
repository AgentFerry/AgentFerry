import { createHash } from "node:crypto";
import type {
  AdapterContext,
  AgentDefinition,
  LossReport,
  MigrationLink,
  Session,
  SessionEvent,
  WriteResult,
} from "./types.js";
import { adapterFor } from "./adapters/index.js";
import { agentDef } from "./registry.js";
import { Store } from "./store.js";
import { analyzeLoss } from "./loss.js";
import { buildHandoff, writeHandoffFiles, type HandoffBundle } from "./handoff.js";
import { redactDeep, redactText } from "./redact.js";
import { nowIso } from "./util.js";
import { writeClaudeSession } from "./writers/claude-code.js";
import { writeCodexSession } from "./writers/codex.js";
import { writeHandoffTarget } from "./writers/handoff.js";

export type MigrateMode = "auto" | "native" | "handoff";

export interface MigrateOptions {
  to: string;
  mode?: MigrateMode;
  cwd?: string;
  dryRun?: boolean;
}

export interface MigrateResult {
  ok: true;
  source: { id: string; agent: string; title: string };
  target: { id: string; name: string; write: string };
  mode: "native" | "handoff";
  loss: LossReport;
  write?: WriteResult;
  handoff?: { md: string; json: string };
  link?: MigrationLink;
  dryRun: boolean;
}

function redactSession(session: Session): Session {
  const clone = JSON.parse(JSON.stringify(session)) as Session;
  clone.title = redactText(clone.title).text;
  clone.events = clone.events.map((event): SessionEvent => {
    if (event.kind === "message" || event.kind === "thinking") {
      return { ...event, text: redactText(event.text).text };
    }
    if (event.kind === "tool_result") {
      return { ...event, output: redactText(event.output).text };
    }
    if (event.kind === "tool_call") {
      return { ...event, input: redactDeep(event.input).value };
    }
    if (event.kind === "compaction") {
      return { ...event, summary: redactText(event.summary).text };
    }
    return event;
  });
  return clone;
}

async function loadSource(ctx: AdapterContext, meta: ReturnType<Store["find"]>): Promise<Session> {
  if (!meta) throw new Error("session not found in the index; run `agentferry scan` first");
  const adapter = adapterFor(meta.agent);
  if (adapter) {
    return adapter.load(ctx, {
      agent: meta.agent,
      externalId: meta.externalId,
      sourcePath: meta.sourcePath,
      cwd: meta.cwd,
      bytes: meta.bytes,
    });
  }
  if (ctx.config.customSources.some((s) => s.id === meta.agent)) {
    const { customAdapter } = await import("./adapters/custom.js");
    return customAdapter.load(ctx, {
      agent: meta.agent,
      externalId: meta.externalId,
      sourcePath: meta.sourcePath,
      cwd: meta.cwd,
    });
  }
  throw new Error(`no adapter for agent "${meta.agent}"`);
}

function linkId(sourceId: string, target: string): string {
  return createHash("sha1")
    .update(`${sourceId}|${target}|${Date.now()}`)
    .digest("hex")
    .slice(0, 16);
}

export async function migrateSession(
  ctx: AdapterContext,
  store: Store,
  sessionId: string,
  options: MigrateOptions,
): Promise<MigrateResult> {
  const target = agentDef(options.to);
  if (!target) throw new Error(`unknown target agent "${options.to}"`);
  const meta = store.find(sessionId);
  if (!meta) throw new Error(`unknown session "${sessionId}"`);
  const original = await loadSource(ctx, meta);
  const session = ctx.config.redact ? redactSession(original) : original;

  const mode: "native" | "handoff" =
    options.mode === "native"
      ? "native"
      : options.mode === "handoff"
        ? "handoff"
        : target.capabilities.write === "native"
          ? "native"
          : "handoff";

  if (mode === "native" && target.capabilities.write !== "native") {
    throw new Error(`${target.name} has no native writer; use --mode handoff`);
  }
  if (mode === "native" && !["claude-code", "codex"].includes(target.id)) {
    throw new Error(`native writer for ${target.name} is not implemented yet`);
  }

  const loss = analyzeLoss(session, target, mode);
  if (options.dryRun) {
    return {
      ok: true,
      source: { id: session.id, agent: session.agent, title: session.title },
      target: { id: target.id, name: target.name, write: target.capabilities.write },
      mode,
      loss,
      dryRun: true,
    };
  }

  let write: WriteResult | undefined;
  let bundle: HandoffBundle | undefined;
  let handoff: { md: string; json: string } | undefined;

  if (mode === "native") {
    if (target.id === "claude-code") {
      write = await writeClaudeSession(ctx, session, {
        cwd: options.cwd,
        title: session.title,
      });
    } else {
      write = await writeCodexSession(ctx, session, {
        cwd: options.cwd,
        title: session.title,
      });
    }
  } else {
    bundle = buildHandoff(ctx, session, target.id, loss);
    handoff = await writeHandoffFiles(ctx, session, bundle);
    write = await writeHandoffTarget(ctx, session, bundle, target, handoff.md);
  }

  if (!write) throw new Error("writer produced no result");

  const link: MigrationLink = {
    id: linkId(session.id, target.id),
    sourceSessionId: session.id,
    sourceAgent: session.agent,
    targetSessionId: write.targetSessionId,
    targetAgent: target.id,
    mode,
    createdAt: nowIso(),
    targetPath: write.targetPath,
    resumeCommand: write.resumeCommand,
    lossScore: loss.score,
    handoffPath: handoff?.md,
  };
  await store.addLink(link);

  return {
    ok: true,
    source: { id: session.id, agent: session.agent, title: session.title },
    target: { id: target.id, name: target.name, write: target.capabilities.write },
    mode,
    loss,
    write,
    handoff,
    link,
    dryRun: false,
  };
}
