import path from "node:path";
import type { Adapter, AdapterContext, AgentDefinition, Session } from "../types.js";
import { expandHome, statSafe } from "../util.js";

export function detectOnlyAdapter(def: AgentDefinition): Adapter {
  const roots = (ctx: AdapterContext) =>
    def.roots
      .filter((r) => !r.startsWith("%"))
      .map((r) => expandHome(r, ctx.home));
  return {
    def,
    async detect(ctx) {
      const existing: string[] = [];
      for (const root of roots(ctx)) {
        if (await statSafe(root)) existing.push(root);
      }
      return {
        installed: existing.length > 0,
        roots: existing,
        files: 0,
        note: existing.length
          ? "store detected; this adapter is not mapped yet — contribute the format to docs/ADAPTERS.md"
          : undefined,
      };
    },
    async scan() {
      return [];
    },
    async load(): Promise<Session> {
      throw new Error("read adapter not implemented for this agent yet");
    },
  };
}
