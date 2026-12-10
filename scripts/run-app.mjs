#!/usr/bin/env node
// Launch the AgentFerry desktop app built by scripts/build-app.mjs.
// Arguments go to the engine: `npm start` opens the window, and
// `npm start -- tui` runs the terminal UI of the same program.

import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const root = path.resolve(fileURLToPath(new URL("..", import.meta.url)));
const name = process.platform === "win32" ? "agentferry.exe" : "agentferry";
const binary = process.env.AGENTFERRY_BIN || path.join(root, "engine", "bin", name);

if (!existsSync(binary)) {
  console.error(`app not built: ${binary}\nRun: npm run build`);
  process.exit(1);
}

const args = process.argv.slice(2);
if (args.length === 0) args.push("app");

const child = spawn(binary, args, {
  cwd: path.dirname(binary),
  env: process.env,
  stdio: "inherit",
  // The window is the app; a console beside it is noise.
  windowsHide: process.platform === "win32",
});

child.on("exit", (code, signal) => {
  if (signal) process.exit(0);
  process.exit(code ?? 0);
});

child.on("error", (error) => {
  console.error(error.message);
  process.exit(1);
});
