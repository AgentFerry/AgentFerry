#!/usr/bin/env node
import os from "node:os";
import path from "node:path";
import { spawn } from "node:child_process";
import { statSafe, ensureDir } from "./util.js";
import { loadConfig } from "./config.js";
import { Store } from "./store.js";
import { scanAndStore, scanAll } from "./indexer.js";
import { ADAPTERS, adapterFor } from "./adapters/index.js";
import { AGENTS, agentDef, migrationTargets } from "./registry.js";
import { searchSessions } from "./search.js";
import { analyzeLoss } from "./loss.js";
import { buildHandoff } from "./handoff.js";
import { migrateSession, type MigrateMode } from "./migrate.js";
import { sessionToJson, sessionToMarkdown, relativeTime } from "./format.js";
import { redactDeep } from "./redact.js";
import { sessionMetaFrom } from "./adapters/base.js";
import { startServer } from "./server.js";
import { APP_NAME, VERSION } from "./version.js";
import type { AdapterContext, AgentStatus, Session, SessionMeta, WriteResult } from "./types.js";
import { mapLimit } from "./util.js";

// `agentferry agents | head` should exit quietly, not throw EPIPE.
process.stdout.on("error", (error: NodeJS.ErrnoException) => {
  if (error.code === "EPIPE") process.exit(0);
  throw error;
});

const useColor = Boolean(process.stdout.isTTY) && !process.env.NO_COLOR;
const paint = (code: number, value: string) => (useColor ? `\u001b[${code}m${value}\u001b[0m` : value);const bold = (s: string) => paint(1, s);
const dim = (s: string) => paint(2, s);
const cyan = (s: string) => paint(36, s);
const green = (s: string) => paint(32, s);
const yellow = (s: string) => paint(33, s);
const red = (s: string) => paint(31, s);

interface Args {
  _: string[];
  flags: Record<string, string | boolean>;
}

function parseFlags(argv: string[]): Args {
  const out: Args = { _: [], flags: {} };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i]!;
    if (arg === "--") {
      out._.push(...argv.slice(i + 1));
      break;
    }
    if (arg.startsWith("--")) {
      const eq = arg.indexOf("=");
      if (eq !== -1) {
        out.flags[arg.slice(2, eq)] = arg.slice(eq + 1);
      } else {
        const key = arg.slice(2);
        const next = argv[i + 1];
        if (next && !next.startsWith("-")) {
          out.flags[key] = next;
          i++;
        } else {
          out.flags[key] = true;
        }
      }
    } else if (arg.startsWith("-") && arg.length > 1) {
      const key = arg.slice(1);
      const next = argv[i + 1];
      if (next && !next.startsWith("-")) {
        out.flags[key] = next;
        i++;
      } else {
        out.flags[key] = true;
      }
    } else {
      out._.push(arg);
    }
  }
  return out;
}

function flag(args: Args, names: string[]): string | undefined {
  for (const name of names) {
    const value = args.flags[name];
    if (typeof value === "string") return value;
  }
  return undefined;
}

function bool(args: Args, names: string[]): boolean {
  return names.some((name) => args.flags[name] === true || args.flags[name] === "true");
}

function print(value = "") {
  process.stdout.write(value + "\n");
}

function fail(message: string): never {
  process.stderr.write(red("error: ") + message + "\n");
  process.exit(1);
}

function agentName(id: string): string {
  return agentDef(id)?.name ?? id;
}

function pad(text: string, width: number): string {
  if (text.length >= width) return text.slice(0, Math.max(0, width - 1)) + "…";
  return text + " ".repeat(width - text.length);
}

async function makeContext(args: Args): Promise<{
  ctx: AdapterContext;
  store: Store;
  configPath: string;
  warnings: string[];
}> {
  const env = process.env;
  const home = os.homedir();
  const { config, path: configPath, warnings } = await loadConfig(env, home);
  const dataDir = flag(args, ["data-dir", "dataDir"]);
  if (dataDir) config.dataDir = path.resolve(dataDir);
  if (bool(args, ["no-redact", "noRedact", "raw"])) config.redact = false;
  const ctx: AdapterContext = {
    home,
    platform: process.platform,
    env,
    config,
    now: new Date(),
  };
  const store = new Store(config.dataDir ?? path.join(home, ".agentferry"));
  await store.load();
  return { ctx, store, configPath, warnings };
}

async function loadFullSession(ctx: AdapterContext, store: Store, id: string): Promise<Session> {
  const meta = store.find(id);
  if (!meta) fail(`unknown session "${id}". Run \`agentferry scan\` first.`);
  const adapter = adapterFor(meta.agent);
  if (adapter) {
    return adapter.load(ctx, {
      agent: meta.agent,
      externalId: meta.externalId,
      sourcePath: meta.sourcePath,
      cwd: meta.cwd,
      bytes: meta.bytes,
    });
  }
  if (ctx.config.customSources.some((s) => s.id === meta.agent)) {
    const { customAdapter } = await import("./adapters/custom.js");
    return customAdapter.load(ctx, {
      agent: meta.agent,
      externalId: meta.externalId,
      sourcePath: meta.sourcePath,
      cwd: meta.cwd,
    });
  }
  fail(`no adapter for agent "${meta.agent}"`);
}

function printSessions(rows: SessionMeta[]) {
  if (!rows.length) {
    print(dim("No sessions found. Run `agentferry scan`."));
    return;
  }
  print(
    dim(
      `${pad("UPDATED", 12)} ${pad("AGENT", 16)} ${pad("TITLE", 52)} ${pad("MSGS", 6)} ${pad("TOOLS", 6)} PROJECT`,
    ),
  );
  for (const row of rows) {
    print(
      `${pad(relativeTime(row.updatedAt), 12)} ${pad(agentName(row.agent), 16)} ${pad(
        row.title,
        52,
      )} ${pad(String(row.messageCount), 6)} ${pad(String(row.toolCallCount), 6)} ${dim(
        row.project.name || row.cwd || "",
      )}`,
    );
  }
}

function printLoss(loss: ReturnType<typeof analyzeLoss>) {
  print(`${bold("Continuity")} ${loss.score}/100  ${dim(`(${loss.mode} mode)`)}`);
  if (loss.preserved.length) print(`${green("kept")}    ${loss.preserved.join(" · ")}`);
  if (loss.lossy.length) print(`${yellow("changed")} ${loss.lossy.join(" · ")}`);
  if (loss.lost.length) print(`${red("lost")}    ${loss.lost.join(" · ")}`);
  for (const note of loss.notes) print(dim(`        ${note}`));
}

function openBrowser(url: string) {
  const platform = process.platform;
  try {
    if (platform === "win32") {
      spawn("cmd", ["/c", "start", "", url], { detached: true, stdio: "ignore", windowsHide: true }).unref();
    } else if (platform === "darwin") {
      spawn("open", [url], { detached: true, stdio: "ignore" }).unref();
    } else {
      spawn("xdg-open", [url], { detached: true, stdio: "ignore" }).unref();
    }
  } catch {
    // The URL is still printed.
  }
}

async function indexWritten(ctx: AdapterContext, store: Store, write: WriteResult) {
  if (write.targetSessionId.startsWith("handoff:")) return;
  const adapter = adapterFor(write.targetAgent);
  if (!adapter) return;
  try {
    const externalId = write.targetSessionId.slice(write.targetAgent.length + 1);
    const session = await adapter.load(ctx, {
      agent: write.targetAgent,
      externalId,
      sourcePath: write.targetPath,
    });
    const meta = sessionMetaFrom(session);
    const st = await statSafe(session.sourcePath);
    meta.bytes = st && st.isFile() ? st.size : 0;
    store.data.sessions = [meta, ...store.data.sessions.filter((s) => s.id !== meta.id)];
    await store.save();
  } catch {
    // Next scan.
  }
}

function usage() {
  print(`${bold(APP_NAME)} ${VERSION}`);
  print("Ferry conversations between coding agents without deleting the original.");
  print("");
  print(bold("Usage"));
  print("  agentferry <command> [options]");
  print("");
  print(bold("Commands"));
  print("  scan                 Index every installed agent on this machine");
  print("  list                 List indexed sessions");
  print("  search <query>       Full-text search across sessions");
  print("  show <session>       Show one session as Markdown");
  print("  export <session>     Export Markdown, JSON, or a handoff packet");
  print("  migrate <session>    Copy a session into another agent (--to codex)");
  print("  serve                Open the local dashboard");
  print("  agents               Show the adapter capability matrix");
  print("  doctor               Diagnose detected stores and adapters");
  print("  links                List ferries already performed");
  print("");
  print(bold("Common options"));
  print("  --json               Machine-readable output");
  print("  --data-dir <path>    Override ~/.agentferry");
  print("  --no-redact          Keep secrets in output (dangerous)");
  print("");
  print(bold("Migrate"));
  print("  agentferry migrate claude-code:<id> --to codex --mode auto");
  print("  agentferry migrate <id> --to cursor --mode handoff --dry-run");
  print("");
}

async function cmdScan(args: Args) {
  const { ctx, store } = await makeContext(args);
  const agents = flag(args, ["agent", "agents"])?.split(",").map((s) => s.trim()).filter(Boolean);
  const json = bool(args, ["json"]);
  const quiet = bool(args, ["quiet"]);
  if (!quiet && !json) print(dim(`Scanning ${agents?.length ? agents.join(", ") : "all agents"}…`));
  const result = await scanAndStore(ctx, store, {
    agents,
    onProgress: (status) => {
      if (quiet || json) return;
      const mark = status.installed ? green("+") : dim("-");
      const detail = status.error
        ? red(status.error)
        : status.installed
          ? `${status.sessions} session(s) · ${status.files} file(s) · ${status.ms}ms`
          : dim("not detected");
      print(`  ${mark} ${pad(agentName(status.id), 20)} ${detail}`);
    },
  });
  if (json) {
    print(JSON.stringify(result, null, 2));
    return;
  }
  print("");
  print(
    `${bold("Indexed")} ${result.sessions.length} sessions in ${(result.ms / 1000).toFixed(1)}s · ${dim(
      store.dir,
    )}`,
  );
  const installed = result.statuses.filter((s) => s.installed).length;
  print(dim(`${installed} agent store(s) detected`));
}

async function cmdList(args: Args) {
  const { store, warnings } = await makeContext(args);
  for (const warning of warnings) print(yellow(`warning: ${warning}`));
  let rows = store.data.sessions;
  const agent = flag(args, ["agent"]);
  const project = flag(args, ["project"]);
  if (agent) rows = rows.filter((s) => s.agent === agent);
  if (project) rows = rows.filter((s) => s.project.path === project || s.project.name === project);
  rows = rows.slice().sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  const limit = Number(flag(args, ["limit"]) ?? 20) || 20;
  if (bool(args, ["json"])) {
    print(JSON.stringify(rows.slice(0, limit), null, 2));
    return;
  }
  printSessions(rows.slice(0, limit));
  print("");
  print(dim(`${rows.length} session(s) · ${store.dir} · scanned ${store.data.scannedAt || "never"}`));
}

async function cmdSearch(args: Args) {
  const query = args._.slice(1).join(" ");
  if (!query) fail("usage: agentferry search <query>");
  const { store } = await makeContext(args);
  const agent = flag(args, ["agent"]);
  const project = flag(args, ["project"]);
  const limit = Number(flag(args, ["limit"]) ?? 15) || 15;
  const hits = searchSessions(store.data.sessions, query, { agent, project, limit });
  if (bool(args, ["json"])) {
    print(JSON.stringify(hits, null, 2));
    return;
  }
  if (!hits.length) {
    print(dim(`No matches for "${query}".`));
    return;
  }
  for (const hit of hits) {
    print(
      `${cyan(agentName(hit.session.agent))} ${bold(hit.session.title)} ${dim(
        `· ${hit.session.project.name} · ${relativeTime(hit.session.updatedAt)}`,
      )}`,
    );
    print(`  ${dim(hit.snippet)}`);
    print(`  ${dim(hit.session.id)}`);
    print("");
  }
}

async function cmdShow(args: Args) {
  const id = args._[1];
  if (!id) fail("usage: agentferry show <session-id>");
  const { ctx, store } = await makeContext(args);
  const session = await loadFullSession(ctx, store, id);
  if (bool(args, ["json"])) {
    print(JSON.stringify(ctx.config.redact ? redactDeep(session).value : session, null, 2));
    return;
  }
  print(sessionToMarkdown(session, { redact: ctx.config.redact }));
}

async function cmdExport(args: Args) {
  const id = args._[1];
  if (!id) fail("usage: agentferry export <session-id> [--format md|json|handoff]");
  const { ctx, store } = await makeContext(args);
  const session = await loadFullSession(ctx, store, id);
  const format = (flag(args, ["format"]) ?? "md").toLowerCase();
  let body: string;
  if (format === "json") {
    const value = bool(args, ["raw"]) ? session : redactDeep(session).value;
    body = JSON.stringify(value, null, 2);
  } else if (format === "handoff") {
    const to = flag(args, ["to"]) ?? "codex";
    const def = agentDef(to);
    const loss = def ? analyzeLoss(session, def, "handoff") : undefined;
    body = buildHandoff(ctx, session, to, loss).markdown;
  } else {
    body = sessionToMarkdown(session, { redact: !bool(args, ["raw"]) && ctx.config.redact });
  }
  const output = flag(args, ["output", "o"]);
  if (output) {
    await ensureDir(path.dirname(path.resolve(output)));
    const { writeFile } = await import("node:fs/promises");
    await writeFile(path.resolve(output), body);
    print(green(`wrote ${path.resolve(output)}`));
  } else {
    process.stdout.write(body + (body.endsWith("\n") ? "" : "\n"));
  }
}

async function cmdMigrate(args: Args) {
  const id = args._[1];
  if (!id) fail("usage: agentferry migrate <session-id> --to <agent>");
  const to = flag(args, ["to", "target"]);
  if (!to) fail("missing --to <agent>");
  const { ctx, store } = await makeContext(args);
  const modeRaw = flag(args, ["mode"]) ?? "auto";
  if (!["auto", "native", "handoff"].includes(modeRaw)) fail("--mode must be auto, native, or handoff");
  const result = await migrateSession(ctx, store, id, {
    to,
    mode: modeRaw as MigrateMode,
    cwd: flag(args, ["cwd"]),
    dryRun: bool(args, ["dry-run", "dryRun"]),
  });
  if (result.write) await indexWritten(ctx, store, result.write);
  if (bool(args, ["json"])) {
    print(JSON.stringify(result, null, 2));
    return;
  }
  print("");
  print(
    `${bold("Ferry")} ${agentName(result.source.agent)} → ${agentName(result.target.id)}  ${dim(
      result.dryRun ? "(dry run)" : "",
    )}`,
  );
  print(`${dim("source")} ${result.source.title}`);
  print("");
  printLoss(result.loss);
  print("");
  if (result.dryRun) {
    print(dim("Dry run only. Re-run without --dry-run to write the target session."));
    return;
  }
  if (result.write) {
    print(`${green("target")} ${result.write.targetSessionId}`);
    print(`${dim("path")}   ${result.write.targetPath}`);
    if (result.write.resumeCommand) print(`${bold("resume")} ${result.write.resumeCommand}`);
    if (result.write.note) print(dim(result.write.note));
  }
  if (result.handoff) print(`${dim("handoff")} ${result.handoff.md}`);
  print("");
  print(dim("The original session was not modified."));
}

async function cmdServe(args: Args) {
  const { ctx, store } = await makeContext(args);
  const port = Number(flag(args, ["port"]) ?? 4319) || 4319;
  const running = await startServer({
    ctx,
    store,
    port,
    autoScan: !bool(args, ["no-scan"]),
  });
  print("");
  print(`${bold(APP_NAME)} ${dim("dashboard")}`);
  print(`  ${cyan(running.url)}`);
  print(dim(`  data: ${store.dir}`));
  print(dim("  Ctrl+C to stop"));
  print("");
  if (!bool(args, ["no-open"])) openBrowser(running.url);
  await new Promise<void>((resolve) => {
    process.once("SIGINT", resolve);
    process.once("SIGTERM", resolve);
  });
  await running.close();
  print(dim("stopped"));
}

async function cmdDoctor(args: Args) {
  const { ctx, store, configPath, warnings } = await makeContext(args);
  const refresh = bool(args, ["refresh"]);
  let statuses = store.data.agents;
  if (refresh || !statuses.length) {
    if (!bool(args, ["json"])) print(dim("Probing agent stores…"));
    statuses = await mapLimit(ADAPTERS, 4, async (adapter): Promise<AgentStatus> => {
      const start = Date.now();
      try {
        const detection = await adapter.detect(ctx);
        return {
          id: adapter.def.id,
          installed: detection.installed,
          roots: detection.roots,
          files: detection.files,
          sessions: 0,
          note: detection.note,
          ms: Date.now() - start,
        };
      } catch (err) {
        return {
          id: adapter.def.id,
          installed: false,
          roots: [],
          files: 0,
          sessions: 0,
          error: err instanceof Error ? err.message : String(err),
          ms: Date.now() - start,
        };
      }
    });
  }
  const byId = new Map(statuses.map((s) => [s.id, s]));
  if (bool(args, ["json"])) {
    print(
      JSON.stringify(
        {
          version: VERSION,
          node: process.version,
          platform: process.platform,
          dataDir: store.dir,
          configPath,
          redact: ctx.config.redact,
          warnings,
          agents: AGENTS.map((def) => ({ ...def, status: byId.get(def.id) })),
        },
        null,
        2,
      ),
    );
    return;
  }
  print(`${bold(APP_NAME)} ${VERSION} ${dim(`· node ${process.version} · ${process.platform}`)}`);
  print(`${dim("data")}   ${store.dir}`);
  print(`${dim("config")} ${configPath}`);
  print(`${dim("redact")} ${ctx.config.redact ? green("on") : red("off")}`);
  for (const warning of warnings) print(yellow(`warning: ${warning}`));
  print("");
  print(dim(`${pad("AGENT", 18)} ${pad("STATE", 12)} ${pad("FILES", 7)} ${pad("SESSIONS", 9)} READ       WRITE`));
  for (const def of AGENTS) {
    const status = byId.get(def.id);
    const adapter = ADAPTERS.find((a) => a.def.id === def.id);
    const state = status?.error
      ? red("error")
      : status?.installed
        ? green("detected")
        : dim("not found");
    print(
      `${pad(def.name, 18)} ${pad(state, 12)} ${pad(String(status?.files ?? 0), 7)} ${pad(
        String(status?.sessions ?? 0),
        9,
      )} ${pad(def.capabilities.read, 10)} ${def.capabilities.write}`,
    );
    if (status?.note) print(dim(`  ${status.note}`));
    if (status?.error) print(red(`  ${status.error}`));
    if (!adapter) print(dim("  no adapter registered"));
  }
}

function cmdAgents(args: Args) {
  if (bool(args, ["json"])) {
    print(JSON.stringify(AGENTS, null, 2));
    return;
  }
  print(bold("Adapter capability matrix"));
  print(dim("Native write means AgentFerry can create a resumable session in that agent."));
  print("");
  print(
    dim(
      `${pad("AGENT", 18)} ${pad("READ", 12)} ${pad("WRITE", 8)} ${pad("RESUME", 7)} ${pad(
        "THINKING",
        9,
      )} TOOLS    STATUS`,
    ),
  );
  for (const def of AGENTS) {
    print(
      `${pad(def.name, 18)} ${pad(def.capabilities.read, 12)} ${pad(
        def.capabilities.write,
        8,
      )} ${pad(def.capabilities.resume ? "yes" : "—", 7)} ${pad(
        def.capabilities.thinking,
        9,
      )} ${pad(def.capabilities.tools, 8)} ${def.status}`,
    );
  }
  print("");
  print(dim(`${migrationTargets().length} agents can receive a handoff; 2 can receive a native session.`));
}

async function cmdLinks(args: Args) {
  const { store } = await makeContext(args);
  if (bool(args, ["json"])) {
    print(JSON.stringify(store.data.links, null, 2));
    return;
  }
  if (!store.data.links.length) {
    print(dim("No ferries yet."));
    return;
  }
  print(dim(`${pad("WHEN", 20)} ${pad("FROM", 14)} ${pad("TO", 14)} ${pad("MODE", 8)} SCORE`));
  for (const link of store.data.links) {
    print(
      `${pad(link.createdAt.slice(0, 19).replace("T", " "), 20)} ${pad(
        agentName(link.sourceAgent),
        14,
      )} ${pad(agentName(link.targetAgent), 14)} ${pad(link.mode, 8)} ${link.lossScore ?? "—"}`,
    );
    print(dim(`  ${link.resumeCommand ?? link.targetPath ?? link.handoffPath ?? ""}`));
  }
}

async function main() {
  const argv = process.argv.slice(2);
  if (!argv.length) {
    usage();
    return;
  }
  if (argv[0] === "--version" || argv[0] === "-v") {
    print(VERSION);
    return;
  }
  if (argv[0] === "--help" || argv[0] === "-h" || argv[0] === "help") {
    usage();
    return;
  }
  const command = argv[0]!;
  const args = parseFlags(argv.slice(1));
  args._.unshift(command);
  switch (command) {
    case "scan":
      await cmdScan(args);
      break;
    case "list":
    case "ls":
      await cmdList(args);
      break;
    case "search":
      await cmdSearch(args);
      break;
    case "show":
      await cmdShow(args);
      break;
    case "export":
      await cmdExport(args);
      break;
    case "migrate":
    case "ferry":
      await cmdMigrate(args);
      break;
    case "serve":
    case "open":
      await cmdServe(args);
      break;
    case "doctor":
      await cmdDoctor(args);
      break;
    case "agents":
      cmdAgents(args);
      break;
    case "links":
      await cmdLinks(args);
      break;
    default:
      fail(`unknown command "${command}". Run \`agentferry help\`.`);
  }
}

main().catch((err) => {
  fail(err instanceof Error ? err.message : String(err));
});
