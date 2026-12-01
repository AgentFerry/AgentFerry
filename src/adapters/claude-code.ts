import path from "node:path";
import type { Adapter } from "../types.js";
import { agentDef } from "../registry.js";
import { claudeDir } from "../paths.js";
import { createClaudeLikeAdapter, skipSubagentTrees } from "./claude-like.js";

const def = agentDef("claude-code")!;

export const claudeCodeAdapter: Adapter = createClaudeLikeAdapter({
  def,
  filenameAsId: true,
  roots: (ctx) => [path.join(claudeDir(ctx), "projects")],
  skip: skipSubagentTrees,
});
