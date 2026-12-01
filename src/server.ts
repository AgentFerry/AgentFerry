import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { readFile } from "node:fs/promises";
import type {
  AdapterContext,
  AgentStatus,
  Session,
  SessionMeta,
  WriteResult,
} from "./types.js";
import { Store } from "./store.js";
import { AGENTS, agentDef, migrationTargets } from "./registry.js";
import { adapterFor } from "./adapters/index.js";
import { sessionMetaFrom } from "./adapters/base.js";
import { scanAll } from "./indexer.js";
import { searchSessions } from "./search.js";
import { analyzeLoss } from "./loss.js";
import { migrateSession, type MigrateMode } from "./migrate.js";
import { buildHandoff } from "./handoff.js";
import { redactDeep } from "./redact.js";
import { sessionToJson, sessionToMarkdown } from "./format.js";
import { APP_NAME, VERSION } from "./version.js";
import { nowIso, statSafe } from "./util.js";

export interface ScanState {
  running: boolean;
  startedAt?: string;
  finishedAt?: string;
  current?: string;
  agents: AgentStatus[];
  error?: string;
  totalSessions?: number;
  ms?: number;
}

export interface ServerOptions {
  ctx: AdapterContext;
  store: Store;
  port?: number;
  host?: string;
  autoScan?: boolean;
}

export interface RunningServer {
  url: string;
  port: number;
  close: () => Promise<void>;
  getScanState: () => ScanState;
}

const DEFAULT_PORT = 4319;

function json(res: http.ServerResponse, status: number, data: unknown) {
  const body = JSON.stringify(data);
  res.writeHead(status, {
    "content-type": "application/json; charset=utf-8",
    "cache-control": "no-store",
    "content-length": Buffer.byteLength(body),
  });
  res.end(body);
}

function text(res: http.ServerResponse, status: number, body: string, type = "text/plain; charset=utf-8") {
  res.writeHead(status, {
    "content-type": type,
    "cache-control": "no-store",
    "content-length": Buffer.byteLength(body),
  });
  res.end(body);
}

async function readBody(req: http.IncomingMessage): Promise<Record<string, unknown>> {
  const chunks: Buffer[] = [];
  let size = 0;
  for await (const chunk of req) {
    const buf = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk);
    size += buf.length;
    if (size > 2 * 1024 * 1024) throw new Error("request body too large");
    chunks.push(buf);
  }
  if (!chunks.length) return {};
  try {
    const parsed = JSON.parse(Buffer.concat(chunks).toString("utf8"));
    return parsed && typeof parsed === "object" ? (parsed as Record<string, unknown>) : {};
  } catch {
    throw new Error("invalid JSON body");
  }
}

function hostAllowed(req: http.IncomingMessage): boolean {
  const host = (req.headers.host ?? "").replace(/:\d+$/, "").replace(/^\[|\]$/g, "");
  return host === "127.0.0.1" || host === "localhost" || host === "::1";
}

function packageRoot(): string {
  const here = fileURLToPath(import.meta.url);
  return path.resolve(path.dirname(here), "..", "..");
}

const MIME: Record<string, string> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".woff2": "font/woff2",
  ".json": "application/json; charset=utf-8",
};

async function serveStatic(res: http.ServerResponse, urlPath: string) {
  const root = path.join(packageRoot(), "ui");
  const relative = urlPath === "/" ? "index.html" : urlPath.replace(/^\/+/, "");
  const file = path.resolve(root, relative);
  if (!file.startsWith(root + path.sep) && file !== root) {
    text(res, 403, "forbidden");
    return;
  }
  try {
    const data = await readFile(file);
    res.writeHead(200, {
      "content-type": MIME[path.extname(file).toLowerCase()] ?? "application/octet-stream",
      "cache-control": "no-cache",
      "content-length": data.length,
    });
    res.end(data);
  } catch {
    text(res, 404, "not found");
  }
}

function parseLimit(value: string | null, fallback = 100, max = 2000): number {
  const n = Number(value);
  if (!Number.isFinite(n) || n <= 0) return fallback;
  return Math.min(max, Math.floor(n));
}

function publicMeta(meta: SessionMeta): SessionMeta {
  const { searchText: _searchText, ...rest } = meta;
  return { ...rest, searchText: "" };
}

function mergedAgents(store: Store): unknown[] {  const statusById = new Map(store.data.agents.map((a) => [a.id, a]));
  return AGENTS.map((def) => {
    const status = statusById.get(def.id);
    return {
      id: def.id,
      name: def.name,
      vendor: def.vendor,
      kind: def.kind,
      color: def.color,
      status: def.status,
      capabilities: def.capabilities,
      installed: status?.installed ?? false,
      files: status?.files ?? 0,
      sessions: status?.sessions ?? 0,
      note: status?.note,
      error: status?.error,
      roots: def.roots,
    };
  });
}

export async function startServer(options: ServerOptions): Promise<RunningServer> {
  const { ctx, store } = options;
  const scan: ScanState = {
    running: false,
    agents: store.data.agents,
    totalSessions: store.data.sessions.length,
  };

  const loadSession = async (id: string): Promise<Session> => {
    const meta = store.find(id);
    if (!meta) throw new Error("session not found");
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
    throw new Error(`no adapter for ${meta.agent}`);
  };

  const sessionForClient = async (id: string): Promise<{ session: Session; meta: SessionMeta }> => {
    const meta = store.find(id);
    if (!meta) throw new Error("session not found");
    const loaded = await loadSession(id);
    const session = ctx.config.redact ? redactDeep(loaded).value : loaded;
    if (session.searchText) delete session.searchText;
    return { session, meta };
  };

  const indexWritten = async (write: WriteResult) => {
    try {
      if (write.targetSessionId.startsWith("handoff:")) return;
      const adapter = adapterFor(write.targetAgent);
      if (!adapter) return;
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
      store.data.scannedAt = nowIso();
      await store.save();
    } catch {
      // The next scan will pick it up.
    }
  };

  const runScan = async (agents?: string[]) => {
    if (scan.running) return;
    scan.running = true;
    scan.startedAt = nowIso();
    scan.finishedAt = undefined;
    scan.error = undefined;
    scan.current = undefined;
    scan.agents = [];
    const started = Date.now();
    try {
      const result = await scanAll(ctx, {
        agents,
        onProgress: (status) => {
          scan.current = status.id;
          scan.agents = [...scan.agents.filter((a) => a.id !== status.id), status];
        },
      });
      await store.recordScan(result.sessions, result.statuses);
      scan.agents = result.statuses;
      scan.totalSessions = result.sessions.length;
      scan.ms = result.ms;
      scan.finishedAt = nowIso();
    } catch (err) {
      scan.error = err instanceof Error ? err.message : String(err);
    } finally {
      scan.running = false;
      scan.current = undefined;
    }
  };

  const migrate = async (body: Record<string, unknown>) => {
    const sessionId = String(body.sessionId ?? "");
    const to = String(body.to ?? "");
    if (!sessionId || !to) throw new Error("sessionId and to are required");
    const mode = body.mode === "native" || body.mode === "handoff" ? (body.mode as MigrateMode) : "auto";
    const result = await migrateSession(ctx, store, sessionId, {
      to,
      mode,
      cwd: typeof body.cwd === "string" ? body.cwd : undefined,
      dryRun: body.dryRun === true,
    });
    if (result.write) await indexWritten(result.write);
    return result;
  };

  const bootstrap = () => {
    const stats = store.stats();
    const sessions = store.data.sessions.slice(0, 800);
    return {
      app: {
        name: APP_NAME,
        version: VERSION,
        dataDir: store.dir,
        platform: ctx.platform,
        node: process.version,
        redact: ctx.config.redact,
      },
      agents: mergedAgents(store),
      projects: stats.projects,
      sessions: sessions.map(publicMeta),
      totalSessions: stats.sessions,
      links: store.data.links,
      scannedAt: store.data.scannedAt,
      scan,
      truncated: store.data.sessions.length > sessions.length,
    };
  };

  const server = http.createServer(async (req, res) => {
    try {
      if (!hostAllowed(req)) {
        text(res, 403, "AgentFerry only accepts requests from this machine.");
        return;
      }
      const url = new URL(req.url ?? "/", "http://127.0.0.1");
      const pathname = url.pathname;

      if (!pathname.startsWith("/api/")) {
        await serveStatic(res, pathname);
        return;
      }

      if (req.method === "GET" && pathname === "/api/bootstrap") {
        json(res, 200, bootstrap());
        return;
      }
      if (req.method === "GET" && pathname === "/api/status") {
        json(res, 200, {
          scan,
          stats: store.stats(),
          scannedAt: store.data.scannedAt,
        });
        return;
      }
      if (req.method === "GET" && pathname === "/api/agents") {
        json(res, 200, { agents: mergedAgents(store) });
        return;
      }
      if (req.method === "GET" && pathname === "/api/doctor") {
        json(res, 200, {
          version: VERSION,
          node: process.version,
          platform: ctx.platform,
          dataDir: store.dir,
          redact: ctx.config.redact,
          agents: mergedAgents(store),
          statuses: store.data.agents,
          config: ctx.config,
        });
        return;
      }
      if (req.method === "GET" && pathname === "/api/sessions") {
        const q = url.searchParams.get("q") ?? "";
        const agent = url.searchParams.get("agent") ?? undefined;
        const project = url.searchParams.get("project") ?? undefined;
        const limit = parseLimit(url.searchParams.get("limit"), 100);
        const offset = Math.max(0, Number(url.searchParams.get("offset") ?? 0) || 0);
        if (q.trim()) {
          const hits = searchSessions(store.data.sessions, q, { agent, project, limit, offset });
          json(res, 200, {
            query: q,
            total: hits.length,
            hits: hits.map((hit) => ({
              ...hit,
              session: publicMeta(hit.session),
            })),
          });
        } else {
          let rows = store.data.sessions;
          if (agent) rows = rows.filter((s) => s.agent === agent);
          if (project) {
            rows = rows.filter(
              (s) => s.project.path === project || s.project.name === project,
            );
          }
          const total = rows.length;
          const hits = rows
            .slice()
            .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt))
            .slice(offset, offset + limit)
            .map((session) => ({
              session: publicMeta(session),
              score: 0,
              snippet: session.searchText.slice(0, 180),
            }));
          json(res, 200, { query: "", total, hits });
        }
        return;
      }
      const sessionMatch = pathname.match(/^\/api\/sessions\/([^/]+)$/);
      if (req.method === "GET" && sessionMatch) {
        const id = decodeURIComponent(sessionMatch[1]!);
        const { session } = await sessionForClient(id);
        const links = store.linksFor(id);
        const counts = session.events.reduce(
          (acc, event) => {
            if (event.kind === "message") acc.messages++;
            if (event.kind === "tool_call") acc.tools++;
            if (event.kind === "thinking") acc.thinking++;
            if (event.kind === "file_edit") acc.files++;
            return acc;
          },
          { messages: 0, tools: 0, thinking: 0, files: 0 },
        );
        const targets = migrationTargets().map((def) => {
          const mode =
            def.capabilities.write === "native" ? ("native" as const) : ("handoff" as const);
          const loss = analyzeLoss(session, def, mode);
          return {
            id: def.id,
            name: def.name,
            vendor: def.vendor,
            color: def.color,
            write: def.capabilities.write,
            resume: def.capabilities.resume,
            mode,
            loss,
          };
        });
        json(res, 200, {
          session,
          links,
          targets,
          counts,
          redacted: ctx.config.redact,
        });
        return;
      }
      const lossMatch = pathname.match(/^\/api\/sessions\/([^/]+)\/loss$/);
      if (req.method === "GET" && lossMatch) {
        const id = decodeURIComponent(lossMatch[1]!);
        const to = url.searchParams.get("to") ?? "codex";
        const def = agentDef(to);
        if (!def) {
          json(res, 404, { error: `unknown target ${to}` });
          return;
        }
        const { session } = await sessionForClient(id);
        const requested = url.searchParams.get("mode");
        const mode =
          requested === "handoff"
            ? ("handoff" as const)
            : requested === "native" && def.capabilities.write === "native"
              ? ("native" as const)
              : def.capabilities.write === "native"
                ? ("native" as const)
                : ("handoff" as const);
        const loss = analyzeLoss(session, def, mode);
        json(res, 200, loss);
        return;
      }
      const exportMatch = pathname.match(/^\/api\/export\/([^/]+)$/);
      if (req.method === "GET" && exportMatch) {
        const id = decodeURIComponent(exportMatch[1]!);
        const format = url.searchParams.get("format") ?? "md";
        const { session, meta } = await sessionForClient(id);
        if (format === "json") {
          const body = JSON.stringify(sessionToJson(session, { redact: false }), null, 2);
          res.writeHead(200, {
            "content-type": "application/json; charset=utf-8",
            "content-disposition": `attachment; filename="${meta.agent}-${meta.externalId}.json"`,
            "cache-control": "no-store",
          });
          res.end(body);
          return;
        }
        if (format === "handoff") {
          const to = url.searchParams.get("to") ?? "codex";
          const def = agentDef(to);
          const loss = def
            ? analyzeLoss(session, def, "handoff")
            : undefined;
          const bundle = buildHandoff(ctx, session, to, loss);
          text(res, 200, bundle.markdown, "text/markdown; charset=utf-8");
          return;
        }
        text(res, 200, sessionToMarkdown(session, { redact: false }), "text/markdown; charset=utf-8");
        return;
      }
      if (req.method === "POST" && pathname === "/api/scan") {
        if (scan.running) {
          json(res, 202, { started: false, running: true, scan });
          return;
        }
        const body = await readBody(req);
        const agents = Array.isArray(body.agents)
          ? body.agents.filter((a): a is string => typeof a === "string")
          : undefined;
        void runScan(agents);
        json(res, 202, { started: true, running: true });
        return;
      }
      if (req.method === "POST" && pathname === "/api/migrate") {
        const body = await readBody(req);
        const result = await migrate(body);
        json(res, 200, result);
        return;
      }
      json(res, 404, { error: "not found" });
    } catch (err) {
      json(res, 500, { error: err instanceof Error ? err.message : String(err) });
    }
  });

  const host = options.host ?? "127.0.0.1";
  const port = options.port ?? DEFAULT_PORT;
  await new Promise<void>((resolve, reject) => {
    server.once("error", reject);
    server.listen(port, host, () => {
      server.off("error", reject);
      resolve();
    });
  });
  const address = server.address();
  const actualPort = typeof address === "object" && address ? address.port : port;
  const url = `http://127.0.0.1:${actualPort}`;

  if (options.autoScan && !store.data.scannedAt) {
    setTimeout(() => void runScan(), 250).unref?.();
  }

  return {
    url,
    port: actualPort,
    getScanState: () => scan,
    close: () =>
      new Promise<void>((resolve) => {
        server.close(() => resolve());
      }),
  };
}
