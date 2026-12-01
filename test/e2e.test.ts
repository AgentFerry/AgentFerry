import { test } from "node:test";
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import path from "node:path";
import { setupClaude, testCtx, tmpHome } from "./helpers.js";

const exec = promisify(execFile);

async function runCli(home: string, args: string[], extraEnv: Record<string, string> = {}) {
  const ctx = testCtx(home);
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    ...ctx.env,
    HOME: home,
    USERPROFILE: home,
    AGENTFERRY_HOME: path.join(home, ".agentferry"),
    AGENTFERRY_NO_GIT: "1",
    NO_COLOR: "1",
    ...extraEnv,
  };
  const { stdout } = await exec(process.execPath, ["dist/src/cli.js", ...args], {
    cwd: path.resolve(import.meta.dirname, "..", ".."),
    env,
    maxBuffer: 8 * 1024 * 1024,
  });
  return stdout;
}

test("CLI scan → list → search → migrate dry-run → export", async () => {
  const home = await tmpHome();
  const fixture = await setupClaude(home, "CLI session");

  const scan = JSON.parse(await runCli(home, ["scan", "--agent", "claude-code", "--json"])) as {
    sessions: Array<{ id: string }>;
  };
  assert.equal(scan.sessions.length, 1);
  const id = scan.sessions[0]!.id;
  assert.ok(id.endsWith(fixture.id));

  const list = JSON.parse(await runCli(home, ["list", "--json"])) as Array<{ title: string }>;
  assert.equal(list.length, 1);
  assert.equal(list[0]!.title, "CLI session");

  const search = JSON.parse(await runCli(home, ["search", "handoff", "--json"])) as Array<{
    session: { id: string };
  }>;
  assert.equal(search.length, 1);
  assert.equal(search[0]!.session.id, id);

  const dry = JSON.parse(
    await runCli(home, ["migrate", id, "--to", "codex", "--dry-run", "--json"]),
  ) as { dryRun: boolean; loss: { score: number }; mode: string };
  assert.equal(dry.dryRun, true);
  assert.equal(dry.mode, "native");
  assert.ok(dry.loss.score > 0);

  const md = await runCli(home, ["export", id, "--format", "handoff", "--to", "codex"]);
  assert.match(md, /Session handoff/);
  assert.match(md, /Original request/);

  const shown = await runCli(home, ["show", id]);
  assert.match(shown, /CLI session/);

  const doctor = JSON.parse(await runCli(home, ["doctor", "--json"])) as {
    agents: Array<{ id: string }>;
  };
  assert.ok(doctor.agents.some((agent) => agent.id === "claude-code"));

  const agents = JSON.parse(await runCli(home, ["agents", "--json"])) as Array<{ id: string }>;
  assert.ok(agents.length >= 20);
});
