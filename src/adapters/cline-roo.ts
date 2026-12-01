import type { Adapter } from "../types.js";
import { agentDef } from "../registry.js";
import { createClineLikeAdapter } from "./cline.js";

const clineDef = agentDef("cline")!;
const rooDef = agentDef("roo-code")!;

export const clineAdapter: Adapter = createClineLikeAdapter(
  clineDef,
  ["saoudrizwan.claude-dev"],
  (ctx) => [ctx.home + "/.cline/data/tasks"],
);

export const rooAdapter: Adapter = createClineLikeAdapter(
  rooDef,
  ["rooveterinaryinc.roo-cline"],
);
