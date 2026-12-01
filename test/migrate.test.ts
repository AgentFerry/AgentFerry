import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFile, readdir } from "node:fs/promises";
import path from "node:path";
import { Store } from "../src/store.js";
import { scanAll } from "../src/indexer.js";
import { migrateSession } from "../src/migrate.js";
import { analyzeLoss } from "../src/loss.js";
import { agentDef } from "../src/registry.js";
import { adapterFor } from "../src/adapters/index.js";
import { setupClaude, setupCodex, testCtx, tmpHome } from "./helpers.js";

async function sha(file: string) {
  return createHash("sha256").update(await readFile(file)).digest("hex");
}

async function fixture() {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const claude = await setupClaude(home);
  const codex = await setupCodex(home);
  const result = await scanAll(ctx, { agents: ["claude-code", "codex"] });
  const store = new Store(ctx.config.dataDir!);
  await store.recordScan(result.sessions, result.statuses);
  const claudeId = `claude-code:${claude.id}`;
  const codexId = `codex:${codex.id}`;
  return { home, ctx, store, claude, codex, claudeId, codexId };
}

test("native ferry creates a Codex rollout without touching the source", async () => {
  const { ctx, store, claude, claudeId } = await fixture();
  const before = await sha(claude.file);
  const result = await migrateSession(ctx, store, claudeId, { to: "codex" });
  assert.equal(result.mode, "native");
  assert.ok(result.write);
  assert.equal(result.write!.targetAgent, "codex");
  assert.match(result.write!.resumeCommand ?? "", /^codex resume /);
  const targetFile = result.write!.targetPath;
  const body = await readFile(targetFile, "utf8");
  assert.match(body, /Ferry sessions|handoff report/);
  assert.match(body, /"type":"session_meta"/);
  assert.match(body, /"type":"response_item"/);
  assert.equal(await sha(claude.file), before, "source transcript must be unchanged");
  assert.equal(store.data.links.length, 1);
  assert.ok(result.loss.score > 0);
});

test("native ferry can be re-indexed by the target adapter", async () => {
  const { home, ctx, store, claudeId } = await fixture();
  const result = await migrateSession(ctx, store, claudeId, { to: "codex" });
  const externalId = result.write!.targetSessionId.split(":")[1]!;
  const adapter = adapterFor("codex")!;
  const session = await adapter.load(ctx, {
    agent: "codex",
    externalId,
    sourcePath: result.write!.targetPath,
  });
  assert.ok(session.events.length >= 2);
  assert.ok(session.events.some((e) => e.kind === "message" && e.role === "user"));
  const rescanned = await scanAll(ctx, { agents: ["codex"] });
  assert.ok(rescanned.sessions.length >= 2, `expected fixture + copy, got ${rescanned.sessions.length}`);
  void home;
});

test("handoff ferry writes packet files and a resumable Claude session", async () => {
  const { ctx, store, codex, codexId } = await fixture();
  const before = await sha(codex.file);
  const result = await migrateSession(ctx, store, codexId, { to: "claude-code", mode: "handoff" });
  assert.equal(result.mode, "handoff");
  assert.ok(result.handoff);
  assert.ok(result.write);
  assert.equal(result.write!.mode, "handoff");
  assert.match(result.write!.resumeCommand ?? "", /^claude --resume /);
  const markdown = await readFile(result.handoff!.md, "utf8");
  assert.match(markdown, /Session handoff/);
  assert.match(markdown, /Original request/);
  assert.match(markdown, /How to continue/);
  const json = JSON.parse(await readFile(result.handoff!.json, "utf8")) as { events: unknown[] };
  assert.ok(Array.isArray(json.events));
  assert.equal(await sha(codex.file), before, "source transcript must be unchanged");
});

test("dry run reports loss without writing", async () => {
  const { home, ctx, store, claudeId } = await fixture();
  const listTargets = async () =>
    (await readdir(path.join(home, ".codex", "sessions"), { recursive: true }))
      .filter((entry) => String(entry).endsWith(".jsonl"))
      .sort();
  const before = await listTargets();
  const result = await migrateSession(ctx, store, claudeId, {
    to: "codex",
    dryRun: true,
  });
  assert.equal(result.dryRun, true);
  assert.equal(result.write, undefined);
  const after = await listTargets();
  assert.deepEqual(after, before);
  assert.equal(store.data.links.length, 0);
});

test("loss report is more optimistic for native than handoff", async () => {
  const { ctx, store, claudeId } = await fixture();
  const meta = store.find(claudeId)!;
  const adapter = adapterFor("claude-code")!;
  const session = await adapter.load(ctx, {
    agent: meta.agent,
    externalId: meta.externalId,
    sourcePath: meta.sourcePath,
  });
  const codex = agentDef("codex")!;
  const native = analyzeLoss(session, codex, "native");
  const handoff = analyzeLoss(session, codex, "handoff");
  assert.ok(native.score > handoff.score);
  assert.equal(native.mode, "native");
  assert.ok(native.counts.messages >= 2);
  assert.ok(handoff.lossy.length > 0);
});
