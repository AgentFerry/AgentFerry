import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import type { AdapterContext, Session, SessionEvent, WriteResult } from "../types.js";
import { claudeDir } from "../paths.js";
import { encodeProjectDir, ensureDir, nowIso } from "../util.js";

interface Line {
  parentUuid: string | null;
  isSidechain: boolean;
  userType: "external";
  cwd: string;
  sessionId: string;
  version: string;
  gitBranch: string;
  type: "user" | "assistant";
  message: Record<string, unknown>;
  uuid: string;
  timestamp: string;
}

export interface ClaudeWriteOptions {
  cwd?: string;
  title?: string;
  /** Marks the session as an AgentFerry handoff in the first user message. */
  handoff?: boolean;
}

function messageId(): string {
  return `msg_${randomUUID().replace(/-/g, "").slice(0, 24)}`;
}

export async function writeClaudeSession(
  ctx: AdapterContext,
  session: Session,
  options: ClaudeWriteOptions = {},
): Promise<WriteResult> {
  const cwd = options.cwd ?? session.cwd;
  if (!cwd) throw new Error("target cwd is required to write a Claude Code session");
  const sessionId = randomUUID();
  const projectDir = path.join(claudeDir(ctx), "projects", encodeProjectDir(cwd));
  await ensureDir(projectDir);
  const file = path.join(projectDir, `${sessionId}.jsonl`);
  const branch = session.project.branch ?? "";
  const model =
    session.agent === "claude-code" && session.model
      ? session.model
      : "claude-sonnet-4-5";

  const lines: Line[] = [];
  let parent: string | null = null;
  let lastUuid: string | null = null;

  const push = (type: "user" | "assistant", content: unknown[], at: string) => {
    const uuid = randomUUID();
    const line: Line = {
      parentUuid: parent,
      isSidechain: false,
      userType: "external",
      cwd,
      sessionId,
      version: "2.1.0",
      gitBranch: branch,
      type,
      message:
        type === "user"
          ? { role: "user", content }
          : {
              id: messageId(),
              type: "message",
              role: "assistant",
              model,
              content,
              stop_reason: null,
              stop_sequence: null,
              usage: { input_tokens: 0, output_tokens: 0 },
            },
      uuid,
      timestamp: at,
    };
    lines.push(line);
    parent = uuid;
    lastUuid = uuid;
  };

  const events: SessionEvent[] = session.events.length
    ? session.events
    : [
        {
          kind: "message",
          role: "user",
          text: "(empty session)",
          at: nowIso(),
          id: "empty",
          seq: 1,
        },
      ];
  if (options.handoff) {
    // Handoff sessions carry the packet in a single user turn.
    const first = events.find((e) => e.kind === "message" && e.role === "user");
    const text =
      first && first.kind === "message"
        ? first.text
        : "You are resuming work ferried by AgentFerry. No transcript was available.";
    push("user", [{ type: "text", text }], first?.at ?? nowIso());
  } else {
    for (const event of events) {
      if (event.sidechain) continue;
      if (event.kind === "message") {
        if (!event.text.trim() || event.role === "system" || event.role === "tool") continue;
        push(
          event.role === "user" ? "user" : "assistant",
          [{ type: "text", text: event.text }],
          event.at,
        );
      } else if (event.kind === "thinking") {
        if (!event.signature) continue; // unsigned thinking blocks are not replayable
        push(
          "assistant",
          [{ type: "thinking", thinking: event.text, signature: event.signature }],
          event.at,
        );
      } else if (event.kind === "tool_call") {
        push(
          "assistant",
          [
            {
              type: "tool_use",
              id: event.callId || randomUUID(),
              name: event.name,
              input: event.input ?? {},
            },
          ],
          event.at,
        );
      } else if (event.kind === "tool_result") {
        push(
          "user",
          [
            {
              type: "tool_result",
              tool_use_id: event.callId,
              content: event.output,
              is_error: event.isError === true,
            },
          ],
          event.at,
        );
      }
    }
  }

  if (!lines.length) {
    push("user", [{ type: "text", text: "(empty session)" }], nowIso());
  }

  const summary = {
    type: "summary",
    summary: options.title ?? session.title,
    leafUuid: lastUuid,
  };
  const body = [summary, ...lines].map((line) => JSON.stringify(line)).join("\n") + "\n";
  await writeFile(file, body, { mode: 0o600 });

  return {
    mode: "native",
    targetAgent: "claude-code",
    targetSessionId: `claude-code:${sessionId}`,
    targetPath: file,
    resumeCommand: `claude --resume ${sessionId}`,
    note: "Run from the target working directory; Claude Code indexes project sessions by cwd.",
  };
}
