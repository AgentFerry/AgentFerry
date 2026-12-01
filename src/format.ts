import type { LossReport, Session, SessionEvent } from "./types.js";
import { redactText } from "./redact.js";
import { summarizeInput, truncate } from "./util.js";

export function eventToMarkdown(event: SessionEvent): string {
  switch (event.kind) {
    case "message":
      return `### ${event.role === "user" ? "User" : event.role === "assistant" ? "Assistant" : event.role}\n\n${event.text}\n`;
    case "thinking":
      return `<details><summary>Reasoning</summary>\n\n${event.text}\n\n</details>\n`;
    case "tool_call":
      return `**Tool** \`${event.name}\`\n\n\`\`\`json\n${summarizeInput(event.input, 4000)}\n\`\`\`\n`;
    case "tool_result":
      return `**Tool result**${event.isError ? " (error)" : ""}\n\n\`\`\`\n${truncate(event.output, 8000)}\n\`\`\`\n`;
    case "file_edit":
      return `**File** \`${event.path}\`${event.diff ? `\n\n\`\`\`diff\n${event.diff}\n\`\`\`` : ""}\n`;
    case "approval":
      return `**Approval** ${event.action}: ${event.decision}\n`;
    case "subagent":
      return `**Sub-agent** ${event.label ?? event.childId}\n`;
    case "compaction":
      return `**Compacted context**\n\n${event.summary}\n`;
    default:
      return "";
  }
}

export function sessionToMarkdown(
  session: Session,
  options: { redact?: boolean } = {},
): string {
  const lines: string[] = [];
  lines.push(`# ${session.title}`);
  lines.push("");
  lines.push(`- **Agent:** ${session.agent}`);
  lines.push(`- **Session id:** \`${session.id}\``);
  if (session.cwd) lines.push(`- **Working directory:** \`${session.cwd}\``);
  if (session.project.remote) lines.push(`- **Repository:** \`${session.project.remote}\``);
  if (session.project.branch) lines.push(`- **Branch:** \`${session.project.branch}\``);
  if (session.model) lines.push(`- **Model:** ${session.model}`);
  lines.push(`- **Created:** ${session.createdAt}`);
  lines.push(`- **Updated:** ${session.updatedAt}`);
  lines.push(`- **Source:** \`${session.sourcePath}\``);
  lines.push("");
  lines.push("---");
  lines.push("");
  for (const event of session.events) {
    const text = eventToMarkdown(event);
    if (text) {
      lines.push(text);
      lines.push("");
    }
  }
  let markdown = lines.join("\n");
  if (options.redact) markdown = redactText(markdown).text;
  return markdown;
}

export function sessionToJson(session: Session, options: { redact?: boolean } = {}) {
  if (!options.redact) return session;
  return JSON.parse(redactText(JSON.stringify(session)).text) as Session;
}

export function lossToMarkdown(loss: LossReport, targetName: string): string {
  const lines: string[] = [];
  lines.push(`## Continuity report → ${targetName}`);
  lines.push("");
  lines.push(`**Score:** ${loss.score}/100 · **Mode:** ${loss.mode}`);
  lines.push("");
  if (loss.preserved.length) {
    lines.push("### Kept");
    for (const item of loss.preserved) lines.push(`- ${item}`);
    lines.push("");
  }
  if (loss.lossy.length) {
    lines.push("### Kept but changed");
    for (const item of loss.lossy) lines.push(`- ${item}`);
    lines.push("");
  }
  if (loss.lost.length) {
    lines.push("### Not carried");
    for (const item of loss.lost) lines.push(`- ${item}`);
    lines.push("");
  }
  if (loss.notes.length) {
    lines.push("### Notes");
    for (const item of loss.notes) lines.push(`- ${item}`);
    lines.push("");
  }
  return lines.join("\n");
}

export function formatBytes(bytes: number): string {
  if (!bytes) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

export function relativeTime(iso: string, now = Date.now()): string {
  if (!iso) return "never";
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return iso;
  const diff = Math.max(0, now - t);
  const min = Math.floor(diff / 60000);
  if (min < 1) return "just now";
  if (min < 60) return `${min}m ago`;
  const hours = Math.floor(min / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d ago`;
  return new Date(t).toISOString().slice(0, 10);
}

export function truncateMiddle(text: string, max: number): string {
  if (text.length <= max) return text;
  const side = Math.floor((max - 1) / 2);
  return `${text.slice(0, side)}…${text.slice(-side)}`;
}
