import type { Adapter } from "../types.js";
import { agentDef } from "../registry.js";
import { claudeCodeAdapter } from "./claude-code.js";
import { codexAdapter } from "./codex.js";
import { codebuddyAdapter } from "./codebuddy.js";
import { workbuddyAdapter } from "./workbuddy.js";
import { droidAdapter } from "./droid.js";
import { dshAdapter } from "./dsh.js";
import { piAdapter } from "./pi.js";
import { qwenAdapter } from "./qwen.js";
import { kimiAdapter } from "./kimi.js";
import { geminiAdapter } from "./gemini.js";
import { copilotAdapter } from "./copilot.js";
import { opencodeAdapter } from "./opencode.js";
import { clineAdapter, rooAdapter } from "./cline-roo.js";
import { continueAdapter } from "./continue.js";
import { aiderAdapter } from "./aider.js";
import { gooseAdapter } from "./goose.js";
import { crushAdapter } from "./crush.js";
import { zedAdapter } from "./zed.js";
import { createVscodeAdapter } from "./vscode.js";
import { detectOnlyAdapter } from "./detect-only.js";
import { customAdapter } from "./custom.js";

export const cursorAdapter = createVscodeAdapter(agentDef("cursor")!, [
  "Cursor",
  "Cursor Nightly",
]);
export const vscodeChatAdapter = createVscodeAdapter(agentDef("vscode-chat")!, [
  "Code",
  "Code - Insiders",
  "VSCodium",
]);
export const windsurfAdapter = createVscodeAdapter(agentDef("windsurf")!, ["Windsurf"]);
export const traeAdapter = createVscodeAdapter(agentDef("trae")!, ["Trae", "Trae CN"]);
export const qoderAdapter = createVscodeAdapter(agentDef("qoder")!, ["Qoder", "Qoder CN"]);
export const kiroAdapter = createVscodeAdapter(agentDef("kiro")!, ["Kiro"]);
export const antigravityAdapter = createVscodeAdapter(agentDef("antigravity")!, [
  "Antigravity",
]);

export const ADAPTERS: Adapter[] = [
  claudeCodeAdapter,
  codexAdapter,
  cursorAdapter,
  codebuddyAdapter,
  workbuddyAdapter,
  droidAdapter,
  dshAdapter,
  piAdapter,
  qwenAdapter,
  kimiAdapter,
  geminiAdapter,
  copilotAdapter,
  opencodeAdapter,
  clineAdapter,
  rooAdapter,
  continueAdapter,
  aiderAdapter,
  gooseAdapter,
  crushAdapter,
  zedAdapter,
  vscodeChatAdapter,
  windsurfAdapter,
  traeAdapter,
  qoderAdapter,
  kiroAdapter,
  antigravityAdapter,
  detectOnlyAdapter(agentDef("mimo-code")!),
  detectOnlyAdapter(agentDef("amp")!),
  detectOnlyAdapter(agentDef("t3-code")!),
  detectOnlyAdapter(agentDef("devin")!),
  customAdapter,
];

export const ADAPTER_MAP = new Map(ADAPTERS.map((a) => [a.def.id, a]));

export function adapterFor(id: string): Adapter | undefined {
  return ADAPTER_MAP.get(id);
}
