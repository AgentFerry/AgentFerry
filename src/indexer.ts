import type {
  AdapterContext,
  AgentStatus,
  Session,
  SessionMeta,
} from "./types.js";
import { ADAPTERS } from "./adapters/index.js";
import { disabledSet } from "./config.js";
import { sessionMetaFrom } from "./adapters/base.js";
import { mapLimit, statSafe } from "./util.js";
import { Store } from "./store.js";

export interface ScanOptions {
  /** Restrict to these agent ids. */
  agents?: string[];
  concurrency?: number;
  onProgress?: (status: AgentStatus) => void | Promise<void>;
}

export interface ScanResult {
  sessions: SessionMeta[];
  statuses: AgentStatus[];
  ms: number;
}

export async function scanAll(
  ctx: AdapterContext,
  options: ScanOptions = {},
): Promise<ScanResult> {
  const started = Date.now();
  const disabled = disabledSet(ctx.config);
  const wanted = options.agents?.length ? new Set(options.agents) : null;
  const adapters = ADAPTERS.filter(
    (a) =>
      !disabled.has(a.def.id) &&
      (!wanted || wanted.has(a.def.id)) &&
      (a.def.id !== "custom" || ctx.config.customSources.length > 0),
  );
  const statuses: AgentStatus[] = [];
  const sessions: SessionMeta[] = [];

  await mapLimit(adapters, options.concurrency ?? 3, async (adapter) => {
    const start = Date.now();
    const status: AgentStatus = {
      id: adapter.def.id,
      installed: false,
      roots: [],
      files: 0,
      sessions: 0,
      ms: 0,
    };
    try {
      const detection = await adapter.detect(ctx);
      status.installed = detection.installed;
      status.roots = detection.roots;
      status.files = detection.files;
      status.note = detection.note;
      if (detection.installed) {
        const found: Session[] = await adapter.scan(ctx);
        const seen = new Set<string>();
        for (const session of found) {
          if (seen.has(session.id)) continue;
          seen.add(session.id);
          const meta = sessionMetaFrom(session);
          const st = await statSafe(session.sourcePath);
          meta.bytes = st && st.isFile() ? st.size : 0;
          sessions.push(meta);
        }
        status.sessions = found.length;
        if (detection.files > 0 && found.length === 0 && !status.note) {
          status.note = `found ${detection.files} store file(s), but parsed 0 sessions`;
        }
      }
    } catch (err) {
      status.error = err instanceof Error ? err.message : String(err);
    } finally {
      status.ms = Date.now() - start;
      statuses.push(status);
      await options.onProgress?.(status);
    }
  });

  return { sessions, statuses, ms: Date.now() - started };
}

export async function scanAndStore(
  ctx: AdapterContext,
  store: Store,
  options: ScanOptions = {},
): Promise<ScanResult> {
  const result = await scanAll(ctx, options);
  await store.recordScan(result.sessions, result.statuses);
  return result;
}
