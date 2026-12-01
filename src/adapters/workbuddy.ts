import path from "node:path";
import type { Adapter, AdapterContext } from "../types.js";
import { agentDef } from "../registry.js";
import { createClaudeLikeAdapter, skipSubagentTrees } from "./claude-like.js";

const def = agentDef("workbuddy")!;

function workbuddyRoots(ctx: AdapterContext) {
  const explicit = ctx.env.WORKBUDDY_CONFIG_DIR ?? ctx.env.WORKBUDDY_HOME;
  const homes = explicit
    ? [explicit]
    : [path.join(ctx.home, ".workbuddy"), path.join(ctx.home, ".workbuddy-ai")];
  return homes.map((h) => path.join(h, "projects"));
}

export const workbuddyAdapter: Adapter = createClaudeLikeAdapter({
  def,
  filenameAsId: true,
  roots: workbuddyRoots,
  skip: skipSubagentTrees,
});
