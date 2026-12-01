import { randomUUID } from "node:crypto";
import type {
  AdapterContext,
  AgentDefinition,
  Session,
  WriteResult,
} from "../types.js";
import type { HandoffBundle } from "../handoff.js";
import { nowIso } from "../util.js";
import { writeClaudeSession } from "./claude-code.js";
import { writeCodexSession } from "./codex.js";

function handoffSession(
  session: Session,
  bundle: HandoffBundle,
  target: AgentDefinition,
): Session {
  const text = [
    `You are resuming work ferried from ${session.agent}.`,
    "Read the packet below, inspect the repository, and continue from the open threads.",
    "",
    bundle.markdown,
  ].join("\n");
  return {
    ...session,
    id: `handoff:${randomUUID()}`,
    agent: target.id,
    externalId: randomUUID(),
    title: `Handoff — ${session.title}`,
    events: [
      {
        kind: "message",
        role: "user",
        text,
        at: nowIso(),
        id: "handoff-packet",
        seq: 1,
      },
    ],
    searchText: undefined,
  };
}

/**
 * Fallback path: put the handoff packet into the target's own session store as
 * a single user turn, so the user can still `resume` there. Agents without a
 * writer get the Markdown packet only.
 */
export async function writeHandoffTarget(
  ctx: AdapterContext,
  session: Session,
  bundle: HandoffBundle,
  target: AgentDefinition,
  handoffPath: string,
): Promise<WriteResult> {
  if (target.id === "claude-code" || target.id === "codex") {
    const synthetic = handoffSession(session, bundle, target);
    const result =
      target.id === "claude-code"
        ? await writeClaudeSession(ctx, synthetic, {
            cwd: session.cwd,
            title: synthetic.title,
            handoff: true,
          })
        : await writeCodexSession(ctx, synthetic, {
            cwd: session.cwd,
            title: synthetic.title,
            handoff: true,
          });
    return {
      ...result,
      mode: "handoff",
      handoffPath,
      note:
        "Handoff session created with a compact packet. The full transcript is in the handoff files.",
    };
  }
  return {
    mode: "handoff",
    targetAgent: target.id,
    targetSessionId: `handoff:${session.id}:${target.id}`,
    targetPath: handoffPath,
    handoffPath,
    note: `${target.name} has no native writer yet. Open or paste the handoff packet in ${target.name}.`,
  };
}
