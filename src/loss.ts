import type {
  AgentDefinition,
  LossCounts,
  LossReport,
  Session,
  SessionEvent,
} from "./types.js";

export function countEvents(events: SessionEvent[]): LossCounts {
  let messages = 0;
  let toolCalls = 0;
  let toolResults = 0;
  let thinking = 0;
  let images = 0;
  let fileEdits = 0;
  let approvals = 0;
  let subagents = 0;
  for (const event of events) {
    switch (event.kind) {
      case "message":
        messages++;
        images += event.images ?? 0;
        break;
      case "tool_call":
        toolCalls++;
        break;
      case "tool_result":
        toolResults++;
        break;
      case "thinking":
        thinking++;
        break;
      case "file_edit":
        fileEdits++;
        break;
      case "approval":
        approvals++;
        break;
      case "subagent":
        subagents++;
        break;
      default:
        break;
    }
  }
  return {
    messages,
    toolCalls,
    toolResults,
    thinking,
    images,
    fileEdits,
    approvals,
    subagents,
    totalEvents: events.length,
  };
}

function supportFactor(support: string, native: number, lossy: number): number {
  if (support === "native") return native;
  if (support === "lossy") return lossy;
  if (support === "unknown") return lossy * 0.7;
  return 0;
}

function plural(count: number, word: string, suffix = "s"): string {
  return `${count} ${word}${count === 1 ? "" : suffix}`;
}

/**
 * Explains, before anything is written, exactly what the receiving agent can
 * and cannot keep. This is the product: certainty, not "magic migration".
 */
export function analyzeLoss(
  session: Session,
  target: AgentDefinition,
  mode: "native" | "handoff",
): LossReport {
  const counts = countEvents(session.events);
  const caps = target.capabilities;
  const notes: string[] = [];
  const preserved: string[] = [];
  const lossy: string[] = [];
  const lost: string[] = [];

  if (mode === "handoff") {
    notes.push(
      "Handoff mode writes a compact packet (recent turns, tool summary, open threads) instead of the full native transcript.",
    );
    notes.push("The original session is never modified. The target gets a copy you can resume.");
    if (counts.messages > 0) lossy.push(`${plural(counts.messages, "message")} → recent excerpt`);
    if (counts.toolCalls) lossy.push(`${plural(counts.toolCalls, "tool call")} → summarized`);
    if (counts.toolResults) lossy.push(`${plural(counts.toolResults, "tool result")} → summarized`);
    if (counts.thinking) lossy.push(`${plural(counts.thinking, "reasoning block")} → flattened`);
    if (counts.images) lost.push(plural(counts.images, "image"));
    if (counts.approvals) lost.push(`${plural(counts.approvals, "approval state")}`);
    if (counts.subagents) lost.push(`${plural(counts.subagents, "sub-agent link")}`);
    const messageFactor = counts.messages ? Math.min(1, 30 / counts.messages) : 1;
    const total =
      5 * counts.messages +
      3 * counts.toolCalls +
      2 * counts.toolResults +
      2 * counts.thinking +
      1.5 * counts.images +
      2 * counts.fileEdits +
      1 * counts.approvals +
      1 * counts.subagents;
    const points =
      5 * counts.messages * messageFactor +
      3 * counts.toolCalls * 0.4 +
      2 * counts.toolResults * 0.25 +
      2 * counts.thinking * 0.35 +
      2 * counts.fileEdits * 0.5 +
      1 * counts.approvals * 0.2 +
      1 * counts.subagents * 0.2;
    return {
      target: target.id,
      mode,
      counts,
      preserved: ["task intent", "project and branch", "recent conversation"],
      lossy,
      lost,
      notes,
      score: total ? Math.max(0, Math.min(100, Math.round((points / total) * 100))) : 100,
    };
  }

  // Native writer: score each event family against the target's capabilities.
  const toolFactor = supportFactor(caps.tools, 1, 0.72);
  const thinkingFactor = supportFactor(caps.thinking, 1, 0.5);
  const imageFactor = supportFactor(caps.images, 1, 0.35);
  const approvalFactor = supportFactor(caps.approvals, 1, 0.35);
  const subagentFactor = supportFactor(caps.subagents, 1, 0.4);
  const fileFactor = 0.6; // writers keep file paths, not every diff

  const weights = {
    messages: 5 * counts.messages,
    toolCalls: 3 * counts.toolCalls,
    toolResults: 2 * counts.toolResults,
    thinking: 2 * counts.thinking,
    images: 1.5 * counts.images,
    fileEdits: 2 * counts.fileEdits,
    approvals: 1 * counts.approvals,
    subagents: 1 * counts.subagents,
  };
  const total = Object.values(weights).reduce((a, b) => a + b, 0);
  const points =
    weights.messages +
    weights.toolCalls * toolFactor +
    weights.toolResults * toolFactor +
    weights.thinking * thinkingFactor +
    weights.images * imageFactor +
    weights.fileEdits * fileFactor +
    weights.approvals * approvalFactor +
    weights.subagents * subagentFactor;

  preserved.push(plural(counts.messages, "message"));
  if (counts.toolCalls) {
    (toolFactor === 1 ? preserved : lossy).push(plural(counts.toolCalls, "tool call"));
  }
  if (counts.toolResults) {
    (toolFactor === 1 ? preserved : lossy).push(plural(counts.toolResults, "tool result"));
  }
  if (counts.thinking) {
    if (thinkingFactor === 1) preserved.push(plural(counts.thinking, "reasoning block"));
    else if (thinkingFactor > 0) lossy.push(`${plural(counts.thinking, "reasoning block")} → text only`);
    else lost.push(plural(counts.thinking, "reasoning block"));
  }
  if (counts.images) {
    if (imageFactor === 1) preserved.push(plural(counts.images, "image"));
    else if (imageFactor > 0) lossy.push(`${plural(counts.images, "image")} → reference only`);
    else lost.push(plural(counts.images, "image"));
  }
  if (counts.fileEdits) {
    lossy.push(`${plural(counts.fileEdits, "file edit")} → paths kept, diffs may flatten`);
  }
  if (counts.approvals) {
    if (approvalFactor === 1) preserved.push(plural(counts.approvals, "approval"));
    else if (approvalFactor > 0) lossy.push(plural(counts.approvals, "approval state"));
    else lost.push(plural(counts.approvals, "approval state"));
  }
  if (counts.subagents) {
    if (subagentFactor === 1) preserved.push(plural(counts.subagents, "sub-agent link"));
    else if (subagentFactor > 0) lossy.push(plural(counts.subagents, "sub-agent link"));
    else lost.push(plural(counts.subagents, "sub-agent link"));
  }

  notes.push("Native write is best-effort: the target's own resume path is used, then verified.");
  notes.push("The source transcript is untouched; this is a fork, not a move.");
  if (target.id === "claude-code" || target.id === "codex") {
    notes.push(`Resume with the command shown after the ferry completes.`);
  }
  return {
    target: target.id,
    mode,
    counts,
    preserved,
    lossy,
    lost,
    notes,
    score: total ? Math.max(0, Math.min(100, Math.round((points / total) * 100))) : 100,
  };
}
