import path from "node:path";
import { readFile } from "node:fs/promises";
import type {
  AgentStatus,
  IndexData,
  MigrationLink,
  SessionMeta,
} from "./types.js";
import { ensureDir, nowIso, writeFileAtomic } from "./util.js";

export function emptyIndex(): IndexData {
  return {
    version: 1,
    scannedAt: "",
    sessions: [],
    agents: [],
    links: [],
  };
}

export class Store {
  readonly dir: string;
  readonly indexPath: string;
  data: IndexData = emptyIndex();

  constructor(dir: string) {
    this.dir = dir;
    this.indexPath = path.join(dir, "index.json");
  }

  async load(): Promise<void> {
    try {
      const raw = JSON.parse(await readFile(this.indexPath, "utf8")) as Partial<IndexData>;
      if (raw && raw.version === 1 && Array.isArray(raw.sessions)) {
        this.data = {
          version: 1,
          scannedAt: typeof raw.scannedAt === "string" ? raw.scannedAt : "",
          sessions: raw.sessions.filter(
            (s): s is SessionMeta =>
              !!s && typeof s.id === "string" && typeof s.agent === "string",
          ),
          agents: Array.isArray(raw.agents) ? (raw.agents as AgentStatus[]) : [],
          links: Array.isArray(raw.links) ? (raw.links as MigrationLink[]) : [],
        };
      }
    } catch {
      this.data = emptyIndex();
    }
  }

  async save(): Promise<void> {
    await ensureDir(this.dir);
    await writeFileAtomic(this.indexPath, JSON.stringify(this.data, null, 1));
  }

  async recordScan(sessions: SessionMeta[], agents: AgentStatus[]): Promise<void> {
    const byId = new Map<string, SessionMeta>();
    for (const s of sessions) {
      const prev = byId.get(s.id);
      if (!prev || s.updatedAt > prev.updatedAt || s.bytes > prev.bytes) byId.set(s.id, s);
    }
    this.data.sessions = [...byId.values()].sort((a, b) =>
      b.updatedAt.localeCompare(a.updatedAt),
    );
    this.data.agents = agents.sort((a, b) => a.id.localeCompare(b.id));
    this.data.scannedAt = nowIso();
    await this.save();
  }

  find(id: string): SessionMeta | undefined {
    return this.data.sessions.find((s) => s.id === id);
  }

  async addLink(link: MigrationLink): Promise<void> {
    this.data.links = this.data.links.filter(
      (l) =>
        !(
          l.sourceSessionId === link.sourceSessionId &&
          l.targetAgent === link.targetAgent &&
          l.mode === link.mode
        ),
    );
    this.data.links.unshift(link);
    await this.save();
  }

  linksFor(sessionId: string): { outgoing: MigrationLink[]; incoming: MigrationLink[] } {
    return {
      outgoing: this.data.links.filter((l) => l.sourceSessionId === sessionId),
      incoming: this.data.links.filter((l) => l.targetSessionId === sessionId),
    };
  }

  stats() {
    const byAgent = new Map<string, number>();
    for (const s of this.data.sessions) byAgent.set(s.agent, (byAgent.get(s.agent) ?? 0) + 1);
    const projects = new Map<string, { name: string; path: string; count: number }>();
    for (const s of this.data.sessions) {
      const key = s.project.path || s.project.name;
      const entry = projects.get(key) ?? { ...s.project, count: 0 };
      entry.count++;
      projects.set(key, entry);
    }
    return {
      sessions: this.data.sessions.length,
      byAgent: Object.fromEntries(byAgent),
      projects: [...projects.values()].sort((a, b) => b.count - a.count),
      links: this.data.links.length,
      scannedAt: this.data.scannedAt,
    };
  }
}
