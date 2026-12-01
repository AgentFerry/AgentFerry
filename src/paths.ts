import path from "node:path";
import type { AdapterContext } from "./types.js";

export function homeDir(ctx: AdapterContext): string {
  if (ctx.home) return ctx.home;
  return (
    ctx.env.HOME ??
    ctx.env.USERPROFILE ??
    (ctx.platform === "win32" ? "C:\\Users\\default" : "/")
  );
}

export function appDataDir(ctx: AdapterContext): string {
  const home = homeDir(ctx);
  if (ctx.platform === "win32") {
    return ctx.env.APPDATA ?? path.join(home, "AppData", "Roaming");
  }
  if (ctx.platform === "darwin") {
    return path.join(home, "Library", "Application Support");
  }
  return ctx.env.XDG_CONFIG_HOME ?? path.join(home, ".config");
}

export function localAppDataDir(ctx: AdapterContext): string {
  const home = homeDir(ctx);
  if (ctx.platform === "win32") {
    return ctx.env.LOCALAPPDATA ?? path.join(home, "AppData", "Local");
  }
  return appDataDir(ctx);
}

export function xdgDataDir(ctx: AdapterContext): string {
  const home = homeDir(ctx);
  if (ctx.platform === "darwin") {
    return path.join(home, "Library", "Application Support");
  }
  return ctx.env.XDG_DATA_HOME ?? path.join(home, ".local", "share");
}

export function xdgConfigDir(ctx: AdapterContext): string {
  const home = homeDir(ctx);
  if (ctx.platform === "darwin") {
    return path.join(home, "Library", "Application Support");
  }
  return ctx.env.XDG_CONFIG_HOME ?? path.join(home, ".config");
}

export function joinHome(ctx: AdapterContext, ...parts: string[]): string {
  return path.join(homeDir(ctx), ...parts);
}

export function agentferryDir(ctx: AdapterContext): string {
  if (ctx.config.dataDir) return ctx.config.dataDir;
  if (ctx.env.AGENTFERRY_HOME) return ctx.env.AGENTFERRY_HOME;
  return path.join(homeDir(ctx), ".agentferry");
}

/** VS Code-family user data directories for an app name (Cursor, Code, ...). */
export function editorUserDirs(ctx: AdapterContext, appNames: string[]): string[] {
  const out = new Set<string>();
  for (const name of appNames) {
    if (ctx.platform === "win32") {
      out.add(path.join(appDataDir(ctx), name, "User"));
      out.add(path.join(localAppDataDir(ctx), name, "User"));
    } else if (ctx.platform === "darwin") {
      out.add(path.join(homeDir(ctx), "Library", "Application Support", name, "User"));
    } else {
      out.add(path.join(ctx.env.XDG_CONFIG_HOME ?? path.join(homeDir(ctx), ".config"), name, "User"));
      out.add(path.join(homeDir(ctx), ".config", name, "User"));
    }
  }
  return [...out];
}

export function claudeDir(ctx: AdapterContext): string {
  return ctx.env.CLAUDE_CONFIG_DIR ?? path.join(homeDir(ctx), ".claude");
}

export function codexDir(ctx: AdapterContext): string {
  return ctx.env.CODEX_HOME ?? path.join(homeDir(ctx), ".codex");
}
