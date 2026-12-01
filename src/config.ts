import path from "node:path";
import { readFile } from "node:fs/promises";
import type { AdapterContext, Config, CustomSource } from "./types.js";
import { agentferryDir } from "./paths.js";

export const DEFAULT_CONFIG: Config = {
  redact: true,
  maxFileMb: 96,
  disabledAgents: [],
  scanRoots: [],
  customSources: [],
  includeArchived: true,
};

export async function loadConfig(
  env: Record<string, string | undefined>,
  home: string,
  platform: NodeJS.Platform = process.platform,
): Promise<{ config: Config; path: string; warnings: string[] }> {
  const bootstrap: AdapterContext = {
    home,
    platform,
    env,
    config: { ...DEFAULT_CONFIG },
    now: new Date(),
  };
  const dir = env.AGENTFERRY_HOME ?? path.join(home, ".agentferry");
  const file = path.join(agentferryDir(bootstrap), "config.json");
  const warnings: string[] = [];
  let raw: Partial<Config> = {};
  try {
    raw = JSON.parse(await readFile(file, "utf8")) as Partial<Config>;
  } catch {
    // Config is optional.
  }
  const customSources: CustomSource[] = Array.isArray(raw.customSources)
    ? raw.customSources.filter(
        (s): s is CustomSource =>
          !!s && typeof s.id === "string" && typeof s.name === "string" && typeof s.path === "string",
      )
    : [];
  const config: Config = {
    ...DEFAULT_CONFIG,
    ...raw,
    dataDir: raw.dataDir ?? env.AGENTFERRY_HOME ?? dir,
    disabledAgents: Array.isArray(raw.disabledAgents) ? raw.disabledAgents : [],
    scanRoots: Array.isArray(raw.scanRoots) ? raw.scanRoots : [],
    customSources,
  };
  if (raw.redact === false) warnings.push("redaction is disabled in config.json");
  return { config, path: file, warnings };
}

export function disabledSet(config: Config): Set<string> {
  return new Set(config.disabledAgents.map((s) => s.toLowerCase()));
}
