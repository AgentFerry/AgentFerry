import path from "node:path";
import type { Adapter, AdapterContext } from "../types.js";
import { agentDef } from "../registry.js";
import { createClaudeLikeAdapter } from "./claude-like.js";

const def = agentDef("droid")!;

function droidRoots(ctx: AdapterContext) {
  const home =
    ctx.env.FACTORY_DIR ?? ctx.env.FACTORY_HOME_OVERRIDE ?? path.join(ctx.home, ".factory");
  return [path.join(home, "sessions"), path.join(home, "projects")];
}

export const droidAdapter: Adapter = createClaudeLikeAdapter({
  def,
  filenameAsId: true,
  roots: droidRoots,
});
