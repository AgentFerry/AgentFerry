#!/usr/bin/env node
// Start the headless engine, prove its web surface answers, then stop it.
// Used by CI so a broken engine build fails before packaging.

import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const root = path.resolve(fileURLToPath(new URL("..", import.meta.url)));
const name = process.platform === "win32" ? "agentferry.exe" : "agentferry";
const binary = process.env.AGENTFERRY_ENGINE_BIN || path.join(root, "engine", "bin", name);
if (!existsSync(binary)) {
  console.error(`engine binary not found: ${binary}\nRun: npm run build:headless`);
  process.exit(1);
}

function freePort() {
  return new Promise((resolve, reject) => {
    const probe = net.createServer();
    probe.unref();
    probe.once("error", reject);
    probe.listen(0, "127.0.0.1", () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
  });
}

async function waitFor(port, key, deadline) {
  let last = "";
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`http://127.0.0.1:${port}/?k=${key}`, { redirect: "manual" });
      last = `HTTP ${res.status}`;
      if (res.status === 200 || res.status === 303) return last;
    } catch (error) {
      last = error instanceof Error ? error.message : String(error);
    }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(`engine did not answer within 20s (${last})`);
}

const data = mkdtempSync(path.join(os.tmpdir(), "agentferry-engine-smoke-"));
const key = randomBytes(16).toString("hex");
const webPort = await freePort();
const gatewayPort = await freePort();
const child = spawn(binary, ["serve", `--web=127.0.0.1:${webPort}`], {
  cwd: path.dirname(binary),
  env: {
    ...process.env,
    XDG_CONFIG_HOME: path.join(data, "config"),
    XDG_CACHE_HOME: path.join(data, "cache"),
    LOCALAPPDATA: path.join(data, "local"),
    AGENTFERRY_ADDR: `127.0.0.1:${gatewayPort}`,
    AGENTFERRY_WEB_KEY: key,
    AGENTFERRY_NO_STATS: "1",
  },
  stdio: ["ignore", "pipe", "pipe"],
  windowsHide: true,
});

let output = "";
child.stdout.on("data", (chunk) => (output += chunk));
child.stderr.on("data", (chunk) => (output += chunk));

function waitExit(ms) {
  if (child.exitCode !== null) return Promise.resolve();
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, ms);
    child.once("exit", () => {
      clearTimeout(timer);
      resolve();
    });
  });
}

async function stop() {
  if (child.exitCode !== null) return;
  child.kill("SIGTERM");
  await waitExit(3000);
  if (child.exitCode === null) {
    child.kill("SIGKILL");
    await waitExit(1000);
  }
}

try {
  const result = await waitFor(webPort, key, Date.now() + 20000);
  console.log(`engine smoke: ${result} on 127.0.0.1:${webPort}, gateway 127.0.0.1:${gatewayPort}`);
} catch (error) {
  console.error(error instanceof Error ? error.message : String(error));
  console.error(output.split("\n").slice(-20).join("\n"));
  await stop();
  rmSync(data, { recursive: true, force: true });
  process.exit(1);
}

await stop();
rmSync(data, { recursive: true, force: true });
