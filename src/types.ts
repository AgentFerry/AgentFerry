/**
 * The canonical session model. Every adapter maps its native store into these
 * shapes; every writer maps back out. Nothing agent-specific belongs here.
 */

export type AgentId = string;

export type Role = "user" | "assistant" | "system" | "tool";

export type Support = "native" | "lossy" | "none" | "unknown";
export type ReadLevel = "native" | "structured" | "experimental" | "none";
export type WriteLevel = "native" | "none";

export interface Capabilities {
  /** How faithfully this agent's store can be read. */
  read: ReadLevel;
  /** Whether we can create a resumable session in this agent. */
  write: WriteLevel;
  /** Whether `resume` is supported on sessions we write. */
  resume: boolean;
  thinking: Support;
  tools: Support;
  images: Support;
  approvals: Support;
  subagents: Support;
  /** Official hooks/event API exists (better than parsing files). */
  liveHooks: boolean;
}

export interface AgentDefinition {
  id: AgentId;
  name: string;
  vendor: string;
  kind: "cli" | "ide" | "desktop";
  color: string;
  docs?: string;
  status: "stable" | "beta" | "experimental" | "detect";
  capabilities: Capabilities;
  /** Human-readable storage locations, shown by `doctor`. */
  roots: string[];
}

export interface ProjectInfo {
  name: string;
  path: string;
  remote?: string;
  branch?: string;
}

interface EventBase {
  id: string;
  /** ISO-8601. */
  at: string;
  seq: number;
  /** True when the event belongs to a sub-agent / sidechain. */
  sidechain?: boolean;
}

export interface MessageEvent extends EventBase {
  kind: "message";
  role: Role;
  text: string;
  model?: string;
  /** Images observed but intentionally not embedded in the index. */
  images?: number;
}

export interface ThinkingEvent extends EventBase {
  kind: "thinking";
  text: string;
  signature?: string;
}

export interface ToolCallEvent extends EventBase {
  kind: "tool_call";
  callId: string;
  name: string;
  input?: unknown;
  server?: string;
}

export interface ToolResultEvent extends EventBase {
  kind: "tool_result";
  callId: string;
  output: string;
  isError?: boolean;
}

export interface FileEditEvent extends EventBase {
  kind: "file_edit";
  path: string;
  diff?: string;
}

export interface ApprovalEvent extends EventBase {
  kind: "approval";
  action: string;
  decision: string;
}

export interface SubagentEvent extends EventBase {
  kind: "subagent";
  childId: string;
  label?: string;
}

export interface CompactionEvent extends EventBase {
  kind: "compaction";
  summary: string;
}

export type SessionEvent =
  | MessageEvent
  | ThinkingEvent
  | ToolCallEvent
  | ToolResultEvent
  | FileEditEvent
  | ApprovalEvent
  | SubagentEvent
  | CompactionEvent;

export interface TokenUsage {
  input?: number;
  output?: number;
  cached?: number;
}

export interface Session {
  id: string;
  agent: AgentId;
  externalId: string;
  title: string;
  cwd?: string;
  project: ProjectInfo;
  createdAt: string;
  updatedAt: string;
  model?: string;
  sourcePath: string;
  events: SessionEvent[];
  tokens?: TokenUsage;
  warnings?: string[];
  /** Derived, redacted text used by the local search index. */
  searchText?: string;
}

export interface SessionMeta {
  id: string;
  agent: AgentId;
  externalId: string;
  title: string;
  cwd?: string;
  project: ProjectInfo;
  createdAt: string;
  updatedAt: string;
  model?: string;
  sourcePath: string;
  bytes: number;
  messageCount: number;
  toolCallCount: number;
  thinkingCount: number;
  imageCount: number;
  fileEditCount?: number;
  tokens?: TokenUsage;
  /** Lowercased, redacted, capped text used by the local search index. */
  searchText: string;
  warnings?: string[];
}

export interface SessionRef {
  agent: AgentId;
  externalId: string;
  sourcePath: string;
  cwd?: string;
  bytes?: number;
}

export interface Detection {
  installed: boolean;
  roots: string[];
  files: number;
  note?: string;
}

export interface AdapterContext {
  home: string;
  platform: NodeJS.Platform;
  env: Record<string, string | undefined>;
  config: Config;
  now: Date;
}

export interface Adapter {
  def: AgentDefinition;
  detect(ctx: AdapterContext): Promise<Detection>;
  /** Parse every readable session. Implementations must tolerate bad files. */
  scan(ctx: AdapterContext): Promise<Session[]>;
  /** Re-read one session from disk. */
  load(ctx: AdapterContext, ref: SessionRef): Promise<Session>;
}

export interface CustomSource {
  id: string;
  name: string;
  path: string;
  format?: "jsonl" | "json" | "markdown";
  cwdField?: string;
  titleField?: string;
}

export interface Config {
  /** Overrides the default ~/.agentferry data directory. */
  dataDir?: string;
  redact: boolean;
  maxFileMb: number;
  disabledAgents: string[];
  /** Extra roots searched for Aider transcripts and custom sources. */
  scanRoots: string[];
  customSources: CustomSource[];
  /** Keep archived sessions (Qwen, etc.). */
  includeArchived: boolean;
}

export interface AgentStatus {
  id: AgentId;
  installed: boolean;
  roots: string[];
  files: number;
  sessions: number;
  note?: string;
  error?: string;
  ms?: number;
}

export interface MigrationLink {
  id: string;
  sourceSessionId: string;
  sourceAgent: AgentId;
  targetSessionId: string;
  targetAgent: AgentId;
  mode: "native" | "handoff";
  createdAt: string;
  targetPath?: string;
  resumeCommand?: string;
  lossScore?: number;
  handoffPath?: string;
}

export interface IndexData {
  version: 1;
  scannedAt: string;
  sessions: SessionMeta[];
  agents: AgentStatus[];
  links: MigrationLink[];
}

export interface WriteResult {
  mode: "native" | "handoff";
  targetAgent: AgentId;
  targetSessionId: string;
  targetPath: string;
  resumeCommand?: string;
  handoffPath?: string;
  note?: string;
}

export interface LossCounts {
  messages: number;
  toolCalls: number;
  toolResults: number;
  thinking: number;
  images: number;
  fileEdits: number;
  approvals: number;
  subagents: number;
  totalEvents: number;
}

export interface LossReport {
  target: AgentId;
  mode: "native" | "handoff";
  counts: LossCounts;
  preserved: string[];
  lossy: string[];
  lost: string[];
  notes: string[];
  /** 0–100, share of events that survive with their meaning intact. */
  score: number;
}

export interface SearchHit {
  session: SessionMeta;
  score: number;
  snippet: string;
}
