import { execFileSync } from "node:child_process";
import path from "node:path";
import type { ProjectInfo } from "./types.js";

const cache = new Map<string, ProjectInfo>();

function runGit(cwd: string, args: string[]): string | undefined {
  if (process.env.AGENTFERRY_NO_GIT === "1") return undefined;
  try {
    const out = execFileSync("git", ["-C", cwd, ...args], {
      encoding: "utf8",
      timeout: 1200,
      windowsHide: true,
      stdio: ["ignore", "pipe", "ignore"],
    });
    return out.trim() || undefined;
  } catch {
    return undefined;
  }
}

export function normalizeRemote(remote: string): string {
  let r = remote.trim();
  r = r.replace(/^git\+/, "");
  const scp = r.match(/^([\w.-]+)@([\w.-]+):(.+)$/);
  if (scp) r = `${scp[2]}/${scp[3]}`;
  r = r.replace(/^[a-z]+:\/\//i, "");
  r = r.replace(/^[^@/]+@/, "");
  r = r.replace(/^([^/]+)\//, "$1/");
  r = r.replace(/\.git$/, "").replace(/\/+$/, "");
  return r;
}

export function projectFor(cwd: string | undefined, branchHint?: string): ProjectInfo {
  if (!cwd) return { name: "No project", path: "" };
  const key = cwd;
  const cached = cache.get(key);
  if (cached) {
    return { ...cached, branch: branchHint ?? cached.branch };
  }
  const base = path.basename(cwd) || cwd;
  const remoteRaw = runGit(cwd, ["remote", "get-url", "origin"]);
  const branch = branchHint ?? runGit(cwd, ["rev-parse", "--abbrev-ref", "HEAD"]);
  const info: ProjectInfo = {
    name: base,
    path: cwd,
    remote: remoteRaw ? normalizeRemote(remoteRaw) : undefined,
    branch: branch && branch !== "HEAD" ? branch : undefined,
  };
  cache.set(key, info);
  return info;
}

export function clearProjectCache() {
  cache.clear();
}
