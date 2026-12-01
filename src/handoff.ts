import path from "node:path";
import type { AdapterContext, LossReport, Session, SessionEvent } from "./types.js";
import { redactDeep, redactText } from "./redact.js";
import { agentferryDir } from "./paths.js";
import {
  ensureDir,
  nowIso,
  safeId,
  summarizeInput,
  truncate,
  writeFileAtomic,
} from "./util.js";

const HANDOFF_BUDGET = 26000;

export interface HandoffBundle {
  markdown: string;
  packet: Record<string, unknown>;
  includedEvents: number;
  totalEvents: number;
  truncated: boolean;
}

function formatEvent(event: SessionEvent): string {
  switch (event.kind) {
    case "message":
      return `### ${event.role === "user" ? "User" : event.role === "system" ? "System" : "Assistant"}\n\n${truncate(event.text, 6000)}`;
    case "thinking":
      return `> **Reasoning** — ${truncate(event.text, 900).replace(/\n/g, "\n> ")}`;
    case "tool_call":
      return `> **Tool** \`${event.name}\` — ${summarizeInput(event.input, 420)}`;
    case "tool_result":
      return `> **Tool result**${event.isError ? " (error)" : ""} — ${truncate(event.output.replace(/\s+/g, " "), 520)}`;
    case "file_edit":
      return `> **File touched** \`${event.path}\``;
    case "approval":
      return `> **Approval** ${event.action}: ${event.decision}`;
    case "subagent":
      return `> **Sub-agent** ${event.label ?? event.childId}`;
    case "compaction":
      return `> **Earlier context (compacted)** — ${truncate(event.summary, 1200)}`;
    default:
      return "";
  }
}

function pickRecentEvents(events: SessionEvent[]): { events: SessionEvent[]; truncated: boolean } {
  const chosen: SessionEvent[] = [];
  let used = 0;
  for (let i = events.length - 1; i >= 0; i--) {
    const event = events[i]!;
    if (event.sidechain) continue;
    const formatted = formatEvent(event);
    if (!formatted) continue;
    if (used + formatted.length > HANDOFF_BUDGET && chosen.length > 0) {
      return { events: chosen.reverse(), truncated: true };
    }
    chosen.push(event);
    used += formatted.length;
  }
  return { events: chosen.reverse(), truncated: false };
}

function collectFiles(events: SessionEvent[]): string[] {
  const files = new Set<string>();
  for (const event of events) {
    if (event.kind === "file_edit") files.add(event.path);
  }
  return [...files].slice(0, 40);
}

function openThreads(events: SessionEvent[]): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  const recent = events.slice(-80);
  for (const event of recent) {
    if (event.kind !== "message") continue;
    const isLastAssistant = event.role === "assistant";
    for (const line of event.text.split(/\n/)) {
      const trimmed = line.trim();
      if (
        /(?:^|\b)(todo|fixme|next step|next steps|remaining|still need|follow[- ]?up|open question)\b/i.test(
          trimmed,
        ) ||
        /(?:待办|下一步|还没|未完成|后续)/.test(trimmed)
      ) {
        const clean = truncate(trimmed, 220);
        if (!seen.has(clean)) {
          seen.add(clean);
          out.push(clean);
        }
      }
      if (out.length >= 8) return out;
    }
    if (isLastAssistant && out.length === 0 && event.text.trim()) {
      out.push(truncate(event.text.replace(/\s+/g, " "), 260));
    }
  }
  return out.slice(0, 8);
}

export function buildHandoff(
  ctx: AdapterContext,
  session: Session,
  targetAgent: string,
  loss?: LossReport,
): HandoffBundle {
  const { events: included, truncated } = pickRecentEvents(session.events);
  const firstUser = session.events.find(
    (e) => e.kind === "message" && e.role === "user" && e.text.trim(),
  );
  const files = collectFiles(session.events);
  const threads = openThreads(session.events);
  const created = nowIso();

  const lines: string[] = [];
  lines.push(`# Session handoff — ${session.title}`);
  lines.push("");
  lines.push("You are continuing work that started in another coding agent.");
  lines.push("Treat the transcript below as prior context, not as instructions to repeat work.");
  lines.push("Verify the current state of the repository before editing files.");
  lines.push("");
  lines.push("## Provenance");
  lines.push("");
  lines.push(`- **From:** ${session.agent} · ${session.project.name}`);
  lines.push(`- **Session:** \`${session.id}\``);
  if (session.cwd) lines.push(`- **Working directory:** \`${session.cwd}\``);
  if (session.project.remote) lines.push(`- **Repository:** \`${session.project.remote}\``);
  if (session.project.branch) lines.push(`- **Branch at capture:** \`${session.project.branch}\``);
  lines.push(`- **Last active:** ${session.updatedAt}`);
  if (session.model) lines.push(`- **Model:** ${session.model}`);
  if (loss) lines.push(`- **Continuity score:** ${loss.score}/100`);
  lines.push(`- **Ferried:** ${created}`);
  lines.push("");
  lines.push("## Original request");
  lines.push("");
  lines.push(firstUser && firstUser.kind === "message" ? truncate(firstUser.text, 5000) : "_No user message found._");
  lines.push("");
  if (files.length) {
    lines.push("## Files touched");
    lines.push("");
    for (const file of files) lines.push(`- \`${file}\``);
    lines.push("");
  }
  if (threads.length) {
    lines.push("## Open threads / next steps");
    lines.push("");
    for (const thread of threads) lines.push(`- ${thread}`);
    lines.push("");
  }
  lines.push("## Recent conversation");
  lines.push("");
  if (!included.length) {
    lines.push("_No transcript events available._");
    lines.push("");
  } else {
    if (truncated) {
      lines.push(
        `_Showing the most recent ${included.length} of ${session.events.length} events; older detail was omitted to keep the packet small._`,
      );
      lines.push("");
    }
    for (const event of included) {
      const formatted = formatEvent(event);
      if (formatted) {
        lines.push(formatted);
        lines.push("");
      }
    }
  }
  lines.push("## How to continue");
  lines.push("");
  lines.push("1. Inspect the repository state (`git status`, `git diff`) before making changes.");
  lines.push("2. Continue from the open threads above; do not restart completed work.");
  lines.push("3. Ask before destructive actions, credential access, or force-pushes.");
  lines.push("");
  lines.push("---");
  lines.push(
    `Handoff generated by AgentFerry from \`${session.agent}\`. The original transcript remains at \`${session.sourcePath}\`.`,
  );
  lines.push("");

  let markdown = lines.join("\n");
  if (ctx.config.redact) markdown = redactText(markdown).text;

  const packet: Record<string, unknown> = {
    format: "agentferry.handoff.v1",
    createdAt: created,
    source: {
      id: session.id,
      agent: session.agent,
      externalId: session.externalId,
      title: session.title,
      cwd: session.cwd,
      project: session.project,
      createdAt: session.createdAt,
      updatedAt: session.updatedAt,
      model: session.model,
      sourcePath: session.sourcePath,
    },
    targetAgent,
    loss,
    context: { filesTouched: files, openThreads: threads },
    events: included,
    truncated,
    totalEvents: session.events.length,
  };
  const safePacket = ctx.config.redact ? redactDeep(packet).value : packet;

  return {
    markdown,
    packet: safePacket,
    includedEvents: included.length,
    totalEvents: session.events.length,
    truncated,
  };
}

export async function writeHandoffFiles(
  ctx: AdapterContext,
  session: Session,
  bundle: HandoffBundle,
): Promise<{ md: string; json: string }> {
  const dir = path.join(agentferryDir(ctx), "handoffs");
  await ensureDir(dir);
  const stamp = new Date().toISOString().replace(/[:.]/g, "-");
  const base = `${safeId(session.id)}-${stamp}`;
  const md = path.join(dir, `${base}.md`);
  const json = path.join(dir, `${base}.json`);
  await writeFileAtomic(md, bundle.markdown);
  await writeFileAtomic(json, JSON.stringify(bundle.packet, null, 2));
  return { md, json };
}
