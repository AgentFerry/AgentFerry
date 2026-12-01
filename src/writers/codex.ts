import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import type { AdapterContext, Session, WriteResult } from "../types.js";
import { codexDir } from "../paths.js";
import { ensureDir, nowIso } from "../util.js";

export interface CodexWriteOptions {
  cwd?: string;
  title?: string;
  handoff?: boolean;
}

interface RolloutLine {
  timestamp: string;
  type: string;
  payload: Record<string, unknown>;
}

export async function writeCodexSession(
  ctx: AdapterContext,
  session: Session,
  options: CodexWriteOptions = {},
): Promise<WriteResult> {
  const cwd = options.cwd ?? session.cwd;
  if (!cwd) throw new Error("target cwd is required to write a Codex session");
  const id = randomUUID();
  const now = new Date();
  const yyyy = String(now.getUTCFullYear());
  const mm = String(now.getUTCMonth() + 1).padStart(2, "0");
  const dd = String(now.getUTCDate()).padStart(2, "0");
  const stamp = now.toISOString().slice(0, 19).replace(/:/g, "-");
  const dir = path.join(codexDir(ctx), "sessions", yyyy, mm, dd);
  await ensureDir(dir);
  const file = path.join(dir, `rollout-${stamp}-${id}.jsonl`);
  const model =
    session.agent === "codex" && session.model && /^(gpt|o\d|codex)/i.test(session.model)
      ? session.model
      : "gpt-5";

  const lines: RolloutLine[] = [];
  const baseTime = session.createdAt || nowIso();
  const push = (at: string, type: string, payload: Record<string, unknown>) => {
    lines.push({ timestamp: at || baseTime, type, payload });
  };

  push(baseTime, "session_meta", {
    id,
    timestamp: baseTime,
    cwd,
    originator: "codex_cli_rs",
    cli_version: "0.55.0",
    instructions: null,
  });
  push(baseTime, "turn_context", {
    cwd,
    approval_policy: "on-request",
    sandbox_policy: { mode: "workspace-write" },
    model,
    effort: "medium",
    summary: "auto",
  });

  const events = session.events.length
    ? session.events
    : [
        {
          kind: "message" as const,
          role: "user" as const,
          text: "(empty session)",
          at: nowIso(),
          id: "empty",
          seq: 1,
        },
      ];

  if (options.handoff) {
    const first = events.find((e) => e.kind === "message" && e.role === "user");
    const text =
      first && first.kind === "message"
        ? first.text
        : "You are resuming work ferried by AgentFerry. No transcript was available.";
    push(first?.at ?? nowIso(), "response_item", {
      type: "message",
      role: "user",
      content: [{ type: "input_text", text }],
    });
    push(first?.at ?? nowIso(), "event_msg", {
      type: "user_message",
      message: text,
      images: [],
    });
  } else {
    for (const event of events) {
      if (event.sidechain) continue;
      if (event.kind === "message") {
        if (!event.text.trim() || event.role === "system" || event.role === "tool") continue;
        const role = event.role === "user" ? "user" : "assistant";
        push(event.at, "response_item", {
          type: "message",
          role,
          content: [
            {
              type: role === "user" ? "input_text" : "output_text",
              text: event.text,
            },
          ],
        });
        push(event.at, "event_msg", {
          type: role === "user" ? "user_message" : "agent_message",
          message: event.text,
          ...(role === "user" ? { images: [] } : {}),
        });
      } else if (event.kind === "thinking") {
        push(event.at, "response_item", {
          type: "reasoning",
          summary: [{ type: "summary_text", text: event.text }],
          content: null,
          encrypted_content: null,
        });
      } else if (event.kind === "tool_call") {
        push(event.at, "response_item", {
          type: "function_call",
          name: event.name,
          arguments:
            typeof event.input === "string" ? event.input : JSON.stringify(event.input ?? {}),
          call_id: event.callId,
        });
      } else if (event.kind === "tool_result") {
        push(event.at, "response_item", {
          type: "function_call_output",
          call_id: event.callId,
          output: event.output,
        });
      }
    }
  }

  const body = lines.map((line) => JSON.stringify(line)).join("\n") + "\n";
  await writeFile(file, body, { mode: 0o600 });

  return {
    mode: "native",
    targetAgent: "codex",
    targetSessionId: `codex:${id}`,
    targetPath: file,
    resumeCommand: `codex resume ${id}`,
    note: "Codex rollout format is version-sensitive; verify the session appears before relying on it.",
  };
}
