import { test } from "node:test";
import assert from "node:assert/strict";
import { Store } from "../src/store.js";
import { scanAll } from "../src/indexer.js";
import { startServer } from "../src/server.js";
import { setupClaude, testCtx, tmpHome } from "./helpers.js";

test("HTTP API serves bootstrap, search, detail, loss and migration dry-run", async () => {
  const home = await tmpHome();
  const ctx = testCtx(home);
  const claude = await setupClaude(home, "API session");
  const scan = await scanAll(ctx, { agents: ["claude-code"] });
  const store = new Store(ctx.config.dataDir!);
  await store.recordScan(scan.sessions, scan.statuses);
  const running = await startServer({ ctx, store, port: 0, autoScan: false });
  try {
    const base = running.url;
    const bootstrap = (await (await fetch(`${base}/api/bootstrap`)).json()) as {
      sessions: unknown[];
      agents: unknown[];
      app: { version: string };
    };
    assert.equal(bootstrap.sessions.length, 1);
    assert.ok(bootstrap.agents.length > 10);
    assert.equal(bootstrap.app.version, "0.1.0");

    const search = (await (await fetch(`${base}/api/sessions?q=handoff`)).json()) as {
      hits: Array<{ session: { id: string }; snippet: string }>;
    };
    assert.equal(search.hits.length, 1);
    assert.match(search.hits[0]!.snippet, /handoff/i);

    const id = `claude-code:${claude.id}`;
    const detail = (await (
      await fetch(`${base}/api/sessions/${encodeURIComponent(id)}`)
    ).json()) as {
      session: { events: unknown[]; title: string };
      targets: Array<{ id: string; loss: { score: number } }>;
      links: { outgoing: unknown[] };
    };
    assert.equal(detail.session.title, "API session");
    assert.ok(detail.session.events.length >= 2);
    assert.ok(detail.targets.some((target) => target.id === "codex"));
    assert.equal(detail.links.outgoing.length, 0);

    const loss = (await (
      await fetch(`${base}/api/sessions/${encodeURIComponent(id)}/loss?to=codex&mode=handoff`)
    ).json()) as { score: number; mode: string };
    assert.equal(loss.mode, "handoff");
    assert.ok(loss.score > 0);

    const migrate = (await (
      await fetch(`${base}/api/migrate`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ sessionId: id, to: "codex", mode: "handoff", dryRun: true }),
      })
    ).json()) as { dryRun: boolean; mode: string; loss: { score: number } };
    assert.equal(migrate.dryRun, true);
    assert.equal(migrate.mode, "handoff");

    const page = await fetch(`${base}/`);
    assert.equal(page.status, 200);
    assert.match(await page.text(), /AgentFerry/);
  } finally {
    await running.close();
  }
});
