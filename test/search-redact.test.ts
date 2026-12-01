import { test } from "node:test";
import assert from "node:assert/strict";
import { searchSessions, tokenize } from "../src/search.js";
import { redactDeep, redactText } from "../src/redact.js";
import type { SessionMeta } from "../src/types.js";

const project = { name: "demo", path: "/work/demo", branch: "main" };

function meta(
  id: string,
  agent: string,
  title: string,
  searchText: string,
  updatedAt = "2026-11-30T10:00:00.000Z",
): SessionMeta {
  return {
    id,
    agent,
    externalId: id.split(":")[1]!,
    title,
    cwd: "/work/demo",
    project,
    createdAt: "2026-11-30T09:00:00.000Z",
    updatedAt,
    sourcePath: `/tmp/${id}.jsonl`,
    bytes: 100,
    messageCount: 2,
    toolCallCount: 1,
    thinkingCount: 0,
    imageCount: 0,
    searchText,
    model: "claude-sonnet-4-5",
  };
}

test("tokenize handles latin words and CJK bigrams", () => {
  const tokens = tokenize("修复 Postgres migration 的会话迁移");
  assert.ok(tokens.includes("postgres"));
  assert.ok(tokens.includes("migration"));
  assert.ok(tokens.includes("会话"));
  assert.ok(tokens.includes("迁移"));
});

test("search ranks title matches and returns snippets", () => {
  const rows = [
    meta("claude-code:a", "claude-code", "Postgres migration plan", "We need to move the database."),
    meta("codex:b", "codex", "Unrelated work", "Postgres appears once in a tool result."),
    meta("cursor:c", "cursor", "Frontend polish", "button spacing and colors"),
  ];
  const hits = searchSessions(rows, "postgres migration");
  assert.equal(hits[0]!.session.id, "claude-code:a");
  assert.ok(hits[0]!.snippet.length > 0);
  assert.ok(hits[0]!.score > 0);
});

test("search supports Chinese queries", () => {
  const rows = [
    meta("claude-code:a", "claude-code", "会话迁移设计", "我们需要把所有 agent 的历史对话迁移到统一索引。"),
    meta("codex:b", "codex", "Install fix", "npm path and codex.cmd"),
  ];
  const hits = searchSessions(rows, "会话迁移");
  assert.equal(hits[0]!.session.id, "claude-code:a");
});

test("search applies agent and project filters", () => {
  const rows = [
    meta("claude-code:a", "claude-code", "One", "alpha"),
    meta("codex:b", "codex", "Two", "alpha"),
  ];
  assert.equal(searchSessions(rows, "alpha", { agent: "codex" }).length, 1);
  assert.equal(searchSessions(rows, "alpha", { agent: "codex" })[0]!.session.agent, "codex");
});

test("redaction removes common agent secrets", () => {
  const sample = [
    "ANTHROPIC=sk-ant-api03-abcdefghijklmnopqrstuvwxyz1234567890",
    "OPENAI=sk-proj-abcdefghijklmnopqrstuvwxyz1234567890",
    "GITHUB=ghp_abcdefghijklmnopqrstuvwxyz1234567890",
    "AWS=AKIAABCDEFGHIJKLMNOP",
    "SLACK=xoxb-1234567890-abcdefghij",
    "DB=postgres://user:supersecretpassword@localhost:5432/app",
    'password="correcthorsebatterystaple"',
    "Authorization: Bearer abcdefghijklmnopqrstuvwxyz123456",
  ].join("\n");
  const result = redactText(sample);
  assert.ok(!result.text.includes("sk-ant-api03"));
  assert.ok(!result.text.includes("sk-proj-"));
  assert.ok(!result.text.includes("ghp_"));
  assert.ok(!result.text.includes("AKIA"));
  assert.ok(!result.text.includes("xoxb-"));
  assert.ok(!result.text.includes("supersecretpassword"));
  assert.ok(!result.text.includes("correcthorsebatterystaple"));
  assert.ok(!result.text.includes("abcdefghijklmnopqrstuvwxyz123456"));
  assert.ok(Object.keys(result.hits).length >= 6);
});

test("redactDeep walks nested event objects", () => {
  const value = {
    title: "Use sk-ant-api03-abcdefghijklmnopqrstuvwxyz1234567890",
    events: [
      { kind: "tool_call", input: { headers: { authorization: "Bearer abcdefghijklmnopqrstuvwxyz" } } },
    ],
  };
  const { value: clean, hits } = redactDeep(value);
  const text = JSON.stringify(clean);
  assert.ok(!text.includes("sk-ant-api03"));
  assert.ok(!text.includes("abcdefghijklmnopqrstuvwxyz"));
  assert.ok(Object.keys(hits).length >= 1);
});
