import path from "node:path";
import type { Adapter } from "../types.js";
import { agentDef } from "../registry.js";
import { createClaudeLikeAdapter, skipSubagentTrees } from "./claude-like.js";

const def = agentDef("codebuddy")!;

function codebuddyRoots(ctx: { env: Record<string, string | undefined>; home: string }) {
  const home = ctx.env.CODEBUDDY_CONFIG_DIR ?? path.join(ctx.home, ".codebuddy");
  return [path.join(home, "projects")];
}

export const codebuddyAdapter: Adapter = createClaudeLikeAdapter({
  def,
  filenameAsId: true,
  roots: codebuddyRoots,
  skip: skipSubagentTrees,
});
