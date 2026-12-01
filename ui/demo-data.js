/* Demo fixture for ui/demo.html — lets the dashboard render without a server. */
(() => {
  "use strict";
  const now = Date.now();
  const at = (minutesAgo) => new Date(now - minutesAgo * 60000).toISOString();
  const project = (name, path, branch, remote) => ({ name, path, branch, remote });

  const AGENT_SPECS = [
    ["claude-code", "Claude Code", "Anthropic", "#d97757", "native", "native", "stable", true, ["~/.claude/projects"]],
    ["codex", "Codex CLI", "OpenAI", "#10a37f", "native", "native", "stable", true, ["~/.codex/sessions"]],
    ["cursor", "Cursor", "Anysphere", "#7c6cff", "structured", "none", "beta", true, ["Cursor/User/workspaceStorage"]],
    ["codebuddy", "CodeBuddy", "Tencent", "#2f6bff", "structured", "none", "beta", true, ["~/.codebuddy/projects"]],
    ["workbuddy", "WorkBuddy", "Tencent", "#00a6a6", "structured", "none", "beta", true, ["~/.workbuddy/projects"]],
    ["deepseek-harness", "DeepSeek Harness", "DeepSeek", "#4d6bfe", "structured", "none", "beta", true, ["~/.dsh/sessions"]],
    ["pi", "Pi", "pi.dev", "#f5b400", "structured", "none", "beta", true, ["~/.pi/agent/sessions"]],
    ["qwen-code", "Qwen Code", "Alibaba", "#615ced", "structured", "none", "beta", false, ["~/.qwen/projects"]],
    ["kimi-code", "Kimi Code", "Moonshot AI", "#16b8a6", "experimental", "none", "experimental", false, ["~/.kimi-code/sessions"]],
    ["gemini-cli", "Gemini CLI", "Google", "#4285f4", "structured", "none", "stable", true, ["~/.gemini/tmp"]],
    ["copilot-cli", "Copilot CLI", "GitHub", "#8a8f98", "structured", "none", "beta", true, ["~/.copilot/session-state"]],
    ["opencode", "OpenCode", "SST", "#f97316", "structured", "none", "stable", true, ["~/.local/share/opencode/storage"]],
    ["cline", "Cline", "Cline", "#4aa3ff", "structured", "none", "stable", true, ["<editor>/User/globalStorage/saoudrizwan.claude-dev/tasks"]],
    ["roo-code", "Roo Code", "Roo", "#8b5cf6", "structured", "none", "beta", false, ["<editor>/User/globalStorage/rooveterinaryinc.roo-cline/tasks"]],
    ["continue", "Continue", "Continue", "#7c3aed", "structured", "none", "beta", false, ["~/.continue/sessions"]],
    ["aider", "Aider", "Aider", "#14b8a6", "structured", "none", "beta", false, ["<scan root>/.aider.chat.history.md"]],
    ["goose", "Goose", "Block", "#f59e0b", "structured", "none", "beta", false, ["~/.local/share/goose/sessions"]],
    ["crush", "Crush", "Charm", "#ec4899", "structured", "none", "beta", false, ["<project>/.crush/crush.db"]],
    ["zed", "Zed", "Zed Industries", "#3b82f6", "structured", "none", "beta", true, ["Zed/threads/threads.db"]],
    ["vscode-chat", "VS Code Chat", "Microsoft", "#007acc", "experimental", "none", "experimental", true, ["Code/User/workspaceStorage/*/chatSessions"]],
    ["windsurf", "Windsurf", "Codeium", "#0ea5e9", "experimental", "none", "experimental", false, ["Windsurf/User/workspaceStorage"]],
    ["trae", "Trae", "ByteDance", "#ef4444", "experimental", "none", "experimental", false, ["Trae/User/workspaceStorage"]],
    ["qoder", "Qoder", "Alibaba", "#6366f1", "experimental", "none", "experimental", false, ["Qoder/User/workspaceStorage"]],
    ["kiro", "Kiro", "AWS", "#a855f7", "experimental", "none", "experimental", false, ["Kiro/User/workspaceStorage"]],
    ["antigravity", "Antigravity", "Google", "#22d3ee", "experimental", "none", "experimental", false, ["Antigravity/User/workspaceStorage"]],
    ["mimo-code", "MiMo Code", "Xiaomi", "#ff6900", "none", "none", "detect", false, ["~/.config/mimocode"]],
    ["amp", "Amp", "Sourcegraph", "#ff7a00", "none", "none", "detect", false, ["~/.amp"]],
    ["t3-code", "T3 Code", "T3", "#64748b", "none", "none", "detect", false, ["~/.t3"]],
    ["devin", "Devin", "Cognition", "#6366f1", "none", "none", "detect", false, ["~/.devin"]],
  ];

  const sessionSpecs = [
    {
      agent: "claude-code",
      ext: "7f3a9c2e-4b11-4c8d-9a21-1f6e0c3b8a44",
      title: "Ferry Claude sessions into Codex without losing the thread",
      cwd: "D:\\work\\agentferry",
      project: project("agentferry", "D:\\work\\agentferry", "feat/session-ferry", "github.com/xiaohong/agentferry"),
      model: "claude-sonnet-4-5",
      createdAgo: 260,
      updatedAgo: 12,
      sourcePath: "C:\\Users\\xiaohong\\.claude\\projects\\D--work-agentferry\\7f3a9c2e-4b11-4c8d-9a21-1f6e0c3b8a44.jsonl",
      events: [
        { kind: "message", role: "user", at: at(190), text: "I want a local-first tool that shows every coding-agent conversation on this machine — Claude Code, Codex, Cursor, CodeBuddy, dsh — and lets me ferry one conversation into another agent without deleting the source." },
        { kind: "thinking", at: at(189), text: "The hard part isn't parsing JSONL. It's semantic alignment: thinking blocks, tool-call IDs, approval state, and what resume actually replays. Native write must be opt-in and verified." },
        { kind: "message", role: "assistant", at: at(187), text: "Split it into three layers: (1) a canonical session model, (2) per-agent adapters with a published capability matrix, (3) writers that only claim what they can verify. Ship the library first — native write for Claude and Codex, handoff packets for the long tail." },
        { kind: "tool_call", at: at(185), name: "Read", callId: "call_01H7K2", input: { path: "src/types.ts", limit: 220 } },
        { kind: "tool_result", at: at(184), callId: "call_01H7K2", output: "export interface SessionEvent { kind: 'message' | 'thinking' | 'tool_call' | 'tool_result' | 'file_edit' | 'approval' | 'subagent' | 'compaction' }" },
        { kind: "tool_call", at: at(181), name: "Write", callId: "call_01H7K9", input: { path: "src/migrate.ts", bytes: 18422 } },
        { kind: "tool_result", at: at(180), callId: "call_01H7K9", output: "Wrote 1 file. 0 errors. 12 tests discovered." },
        { kind: "message", role: "assistant", at: at(176), text: "The migration path now does three things: analyze loss before writing, write a native copy when the target supports it, and fall back to a handoff session when it does not. The source file is opened read-only." },
        { kind: "file_edit", at: at(174), path: "src/migrate.ts" },
        { kind: "message", role: "user", at: at(38), text: "Make sure a ferry never mutates the source. I want to keep working in Claude and also open the copy in Codex." },
        { kind: "message", role: "assistant", at: at(36), text: "Enforced: adapters only read; writers create new sessions with new UUIDs; the provenance link is stored separately. The UI shows the continuity score before you confirm." },
        { kind: "tool_call", at: at(33), name: "Bash", callId: "call_01H8AA", input: { command: "npm test -- --grep migrate", timeout: 120000 } },
        { kind: "tool_result", at: at(32), callId: "call_01H8AA", output: "12 passing (2.1s)\n  native write → codex\n  handoff fallback → cursor\n  source checksum unchanged" },
        { kind: "compaction", at: at(30), summary: "Built canonical model, nine adapters, loss report, native writers and handoff fallback. Remaining: Windows path encoding, Codex rollout version check, dashboard polish." },
        { kind: "message", role: "assistant", at: at(14), text: "All tests green. I'd still verify `codex resume` against your installed version before treating native write as stable. The loss report calls that out." },
      ],
    },
    {
      agent: "claude-code",
      ext: "2c9d0a51-8e4f-4a7b-b1c2-5d9e3f7a6b10",
      title: "Loss report: what actually survives a move",
      cwd: "D:\\work\\agentferry",
      project: project("agentferry", "D:\\work\\agentferry", "feat/loss-report", "github.com/xiaohong/agentferry"),
      model: "claude-sonnet-4-5",
      createdAgo: 900,
      updatedAgo: 95,
      sourcePath: "C:\\Users\\xiaohong\\.claude\\projects\\D--work-agentferry\\2c9d0a51-8e4f-4a7b-b1c2-5d9e3f7a6b10.jsonl",
      events: [
        { kind: "message", role: "user", at: at(150), text: "Design the continuity report. I want users to see exactly what changes before they press the button." },
        { kind: "thinking", at: at(148), text: "Thinking blocks lose signatures across vendors. Tool results get truncated. Images and approval state usually disappear. Score is a communication device, not a guarantee." },
        { kind: "message", role: "assistant", at: at(146), text: "Three buckets: kept, kept but changed, and not carried. Score each event family against the target's capability matrix. Native Claude keeps thinking; Codex gets reasoning summaries; Cursor handoff gets a recent excerpt." },
        { kind: "tool_call", at: at(143), name: "Write", callId: "call_02B1", input: { path: "src/loss.ts" } },
        { kind: "tool_result", at: at(142), callId: "call_02B1", output: "Wrote src/loss.ts (7.2 KB)" },
        { kind: "message", role: "assistant", at: at(98), text: "The report now names the tradeoff instead of hiding it. That is the differentiator: certainty, not magic." },
      ],
    },
    {
      agent: "codex",
      ext: "5b0e7a12-3c9d-4f88-9e21-aa74d2c18b03",
      title: "Fix Windows .cmd shim resolution in the installer",
      cwd: "D:\\work\\claude-mem",
      project: project("claude-mem", "D:\\work\\claude-mem", "fix/win-shim", "github.com/thedotmack/claude-mem"),
      model: "gpt-5-codex",
      createdAgo: 320,
      updatedAgo: 62,
      sourcePath: "C:\\Users\\xiaohong\\.codex\\sessions\\2026\\11\\30\\rollout-2026-11-30T09-12-04-5b0e7a12-3c9d-4f88-9e21-aa74d2c18b03.jsonl",
      events: [
        { kind: "message", role: "user", at: at(90), text: "The installer fails with '\"codex.cmd\" is not recognized'. It works on macOS. Find the spawn path that mangles the Windows shim." },
        { kind: "thinking", at: at(88), text: "spawnSync with shell:false on Windows will not resolve .cmd. Node's spawn needs shell:true or the full shim path. Quoting is a second bug." },
        { kind: "message", role: "assistant", at: at(86), text: "Two issues: the probe uses `where codex` but spawns `codex` without a shell, and the arguments get double-quoted when the .cmd shim re-parses them. Resolve the shim path first, then spawn with `shell: true` only on win32." },
        { kind: "tool_call", at: at(83), name: "shell", callId: "call_9f21", input: { command: ["rg", "spawnSync", "src/"] } },
        { kind: "tool_result", at: at(82), callId: "call_9f21", output: "src/integrations/codex.ts:41: spawnSync('codex', args, { stdio: 'pipe' })" },
        { kind: "file_edit", at: at(78), path: "src/integrations/codex.ts" },
        { kind: "message", role: "assistant", at: at(66), text: "Patched and added a Windows-only test that exercises a fake .cmd shim. The failure now reproduces before the fix and passes after." },
      ],
    },
    {
      agent: "codex",
      ext: "a18c3f90-77b2-4d1e-8c44-0e6b2d9a51fe",
      title: "Codex rollout format: verify resume after native write",
      cwd: "D:\\work\\agentferry",
      project: project("agentferry", "D:\\work\\agentferry", "feat/codex-writer", "github.com/xiaohong/agentferry"),
      model: "gpt-5-codex",
      createdAgo: 700,
      updatedAgo: 140,
      sourcePath: "C:\\Users\\xiaohong\\.codex\\sessions\\2026\\11\\30\\rollout-2026-11-30T06-41-19-a18c3f90-77b2-4d1e-8c44-0e6b2d9a51fe.jsonl",
      events: [
        { kind: "message", role: "user", at: at(190), text: "Write a rollout by hand and see whether `codex resume` actually lists it. If it doesn't, native write is a lie." },
        { kind: "message", role: "assistant", at: at(186), text: "Minimal rollout: session_meta, turn_context, response_item messages, event_msg user/agent messages. The filename must carry the same UUID as session_meta.payload.id." },
        { kind: "tool_call", at: at(182), name: "shell", callId: "call_3ab7", input: { command: ["codex", "resume", "a18c3f90-77b2-4d1e-8c44-0e6b2d9a51fe"], cwd: "D:\\work\\agentferry" } },
        { kind: "tool_result", at: at(181), callId: "call_3ab7", output: "Resuming session a18c3f90…\n> context loaded" },
        { kind: "message", role: "assistant", at: at(145), text: "Resume works on 0.55.0. I still mark it best-effort: the rollout schema is internal and has changed twice this year." },
      ],
    },
    {
      agent: "cursor",
      ext: "composer-4f8c2e1a",
      title: "Composer: unify session schema across editors",
      cwd: "C:\\Users\\xiaohong\\code\\atlas",
      project: project("atlas", "C:\\Users\\xiaohong\\code\\atlas", "main", "github.com/xiaohong/atlas"),
      model: "claude-4.5-sonnet",
      createdAgo: 400,
      updatedAgo: 190,
      sourcePath: "C:\\Users\\xiaohong\\AppData\\Roaming\\Cursor\\User\\workspaceStorage\\9a1c2f\\state.vscdb",
      events: [
        { kind: "message", role: "user", at: at(230), text: "Cursor stores chat data under a different SQLite key than VS Code. Can we normalize both into one index?" },
        { kind: "message", role: "assistant", at: at(226), text: "Yes, but treat Cursor as read-only. Its composer JSON is undocumented and changes between releases. Scan `workspaceStorage/*/state.vscdb`, filter keys containing chat/composer, then extract `allComposers[].conversation`." },
        { kind: "tool_call", at: at(222), name: "read_file", callId: "call_cursor_1", input: { path: "Cursor/User/workspaceStorage/9a1c2f/state.vscdb" } },
        { kind: "tool_result", at: at(221), callId: "call_cursor_1", output: "ItemTable: 412 rows. composerData: 1.8 MB. workbench.panel.aichat…: 220 KB." },
        { kind: "message", role: "assistant", at: at(192), text: "The generic extractor gets the conversations, but tool calls are lossy. I'll label Cursor as structured-read, handoff-only for writes." },
      ],
    },
    {
      agent: "codebuddy",
      ext: "cb-20261130-8f21",
      title: "CodeBuddy 项目会话导出与 resume 调研",
      cwd: "D:\\work\\research\\codebuddy",
      project: project("codebuddy-research", "D:\\work\\research\\codebuddy", "main", ""),
      model: "hunyuan-code",
      createdAgo: 500,
      updatedAgo: 240,
      sourcePath: "C:\\Users\\xiaohong\\.codebuddy\\projects\\D--work-research-codebuddy\\cb-20261130-8f21.jsonl",
      events: [
        { kind: "message", role: "user", at: at(300), text: "CodeBuddy 的会话到底在 ~/.codebuddy/projects 还是 sessions？我想导入它，但不想把 subagent 的记录算成主对话。" },
        { kind: "message", role: "assistant", at: at(294), text: "完整转写在 projects/<project-slug>/<session-id>.jsonl；sessions/ 只放活着的会话。subagents 在 <session-id>/subagents/agent-*.jsonl，应当跳过，否则主会话会被重复计数。" },
        { kind: "tool_call", at: at(290), name: "Bash", callId: "call_cb1", input: { command: "find ~/.codebuddy/projects -name '*.jsonl' | head" } },
        { kind: "tool_result", at: at(289), callId: "call_cb1", output: "projects/D--work-research-codebuddy/cb-20261130-8f21.jsonl\nprojects/.../subagents/agent-01.jsonl" },
        { kind: "message", role: "assistant", at: at(244), text: "解析格式和 Claude Code 很像：message / function_call / reasoning / ai-title。时间戳是毫秒。可以复用 Claude-like 适配器，但要跳过 subagents 目录。" },
      ],
    },
    {
      agent: "codebuddy",
      ext: "cb-20261129-2a77",
      title: "CodeBuddy history.jsonl 与 projects 目录差异",
      cwd: "D:\\work\\research\\codebuddy",
      project: project("codebuddy-research", "D:\\work\\research\\codebuddy", "main", ""),
      model: "hunyuan-code",
      createdAgo: 1600,
      updatedAgo: 700,
      sourcePath: "C:\\Users\\xiaohong\\.codebuddy\\projects\\D--work-research-codebuddy\\cb-20261129-2a77.jsonl",
      events: [
        { kind: "message", role: "user", at: at(760), text: "history.jsonl 能不能当索引？它看起来只有输入，没有回答。" },
        { kind: "message", role: "assistant", at: at(752), text: "只能当 resume 的提示索引，不能当转写。真正的对话在 projects/*.jsonl。索引器以 projects 为准，history.jsonl 可以用来补标题和最近活跃时间。" },
        { kind: "tool_call", at: at(748), name: "Read", callId: "call_cb2", input: { path: "~/.codebuddy/history.jsonl", lines: 20 } },
        { kind: "tool_result", at: at(747), callId: "call_cb2", output: "{\"display\":\"CodeBuddy 的会话到底在...\",\"timestamp\":1796000000000}" },
      ],
    },
    {
      agent: "workbuddy",
      ext: "wb-20261130-31c9",
      title: "WorkBuddy 工作区数据库与软删除恢复",
      cwd: "D:\\work\\research\\workbuddy",
      project: project("workbuddy-research", "D:\\work\\research\\workbuddy", "main", ""),
      model: "hunyuan-code",
      createdAgo: 800,
      updatedAgo: 320,
      sourcePath: "C:\\Users\\xiaohong\\.workbuddy\\projects\\D--work-research-workbuddy\\wb-20261130-31c9.jsonl",
      events: [
        { kind: "message", role: "user", at: at(360), text: "WorkBuddy 删掉的会话还能找回来吗？workbuddy.db 里好像有 deleted_at。" },
        { kind: "message", role: "assistant", at: at(354), text: "先别写库。以只读方式打开 workbuddy.db，查 sessions 表里的 cwd/title/deleted_at，再用 projects/<slug>/<id>.jsonl 重建转写。软删除只是标记，不要 UPDATE。" },
        { kind: "tool_call", at: at(350), name: "Bash", callId: "call_wb1", input: { command: "sqlite3 ~/.workbuddy/workbuddy.db 'select id,title,deleted_at from sessions limit 5'" } },
        { kind: "tool_result", at: at(349), callId: "call_wb1", output: "wb-31c9|工作区迁移|NULL\nwb-2a77|旧会话恢复|1796000000000" },
      ],
    },
    {
      agent: "deepseek-harness",
      ext: "session-6b2e91a4",
      title: "Read concatenated zstd frames in dsh sessions",
      cwd: "D:\\work\\agentferry",
      project: project("agentferry", "D:\\work\\agentferry", "feat/dsh", "github.com/xiaohong/agentferry"),
      model: "deepseek-v3.2",
      createdAgo: 1500,
      updatedAgo: 420,
      sourcePath: "C:\\Users\\xiaohong\\.dsh\\sessions\\D--work-agentferry\\session-6b2e91a4\\session.v4.jsonl.zstd",
      events: [
        { kind: "message", role: "user", at: at(470), text: "dsh 的 session.v4.jsonl.zstd 解出来只有第一行。是文件坏了还是解码器只读了一帧？" },
        { kind: "thinking", at: at(468), text: "dsh appends one independent zstd frame per batch. Node's zstdDecompressSync stops after the first frame. Need a streaming decoder that walks concatenated frames." },
        { kind: "message", role: "assistant", at: at(464), text: "Not corrupt: the file is a concatenation of independent frames. Use a decoder that consumes every frame (fzstd), then parse the resulting JSONL. Header line is still `{type:\"session\",...}`." },
        { kind: "tool_call", at: at(460), name: "Bash", callId: "call_dsh1", input: { command: "zstd -dc session.v4.jsonl.zstd | head -2" } },
        { kind: "tool_result", at: at(459), callId: "call_dsh1", output: "{\"type\":\"session\",\"version\":4,\"id\":\"session-6b2e91a4\",\"cwd\":\"D:\\\\work\\\\agentferry\"}\n{\"type\":\"turn/start\",\"seq\":1,...}" },
        { kind: "message", role: "assistant", at: at(430), text: "Adapter now picks the highest generation per session directory and ignores assistant/chunk rows when a complete assistant/message exists." },
      ],
    },
    {
      agent: "pi",
      ext: "pi-20261130-77a1",
      title: "Pi session tree: parentId branching and compaction",
      cwd: "C:\\Users\\xiaohong\\code\\pi-notes",
      project: project("pi-notes", "C:\\Users\\xiaohong\\code\\pi-notes", "main", "github.com/xiaohong/pi-notes"),
      model: "claude-sonnet-4-5",
      createdAgo: 2100,
      updatedAgo: 600,
      sourcePath: "C:\\Users\\xiaohong\\.pi\\agent\\sessions\\--C-Users-xiaohong-code-pi-notes--\\pi-20261130-77a1.jsonl",
      events: [
        { kind: "message", role: "user", at: at(660), text: "Pi 的 session 是树状的。迁移时要把 branch 也带上吗？" },
        { kind: "message", role: "assistant", at: at(652), text: "对目标 agent 没意义。Canonical 模型只保留被当前 leaf 引用的路径；分支点在报告里注明“已折叠”。不要把整棵树写进另一个 agent。" },
        { kind: "tool_call", at: at(648), name: "Read", callId: "call_pi1", input: { path: "~/.pi/agent/sessions/.../pi-20261130-77a1.jsonl", limit: 5 } },
        { kind: "tool_result", at: at(647), callId: "call_pi1", output: "{\"type\":\"session\",\"version\":3,\"id\":\"pi-20261130-77a1\",\"cwd\":\"C:\\\\Users\\\\xiaohong\\\\code\\\\pi-notes\"}" },
        { kind: "message", role: "assistant", at: at(608), text: "Pi gets structured read, handoff write. Compaction events become a readable block in the packet." },
      ],
    },
    {
      agent: "gemini-cli",
      ext: "gem-20261129-44f2",
      title: "Map ~/.gemini/projects.json hashes to cwds",
      cwd: "C:\\Users\\xiaohong\\code\\atlas",
      project: project("atlas", "C:\\Users\\xiaohong\\code\\atlas", "main", "github.com/xiaohong/atlas"),
      model: "gemini-2.5-pro",
      createdAgo: 3000,
      updatedAgo: 900,
      sourcePath: "C:\\Users\\xiaohong\\.gemini\\tmp\\a91c2f\\chats\\session-2026-11-29T14-02-11.json",
      events: [
        { kind: "message", role: "user", at: at(960), text: "Gemini CLI 的 tmp/<hash>/chats 里没有 cwd，怎么归到项目？" },
        { kind: "message", role: "assistant", at: at(952), text: "projects.json 把路径映射到哈希；另外每个 tmp 目录里有时会有 .project_root。先读映射，再退回到 .project_root，最后才用哈希当项目名。" },
        { kind: "tool_call", at: at(948), name: "Read", callId: "call_gem1", input: { path: "~/.gemini/projects.json" } },
        { kind: "tool_result", at: at(947), callId: "call_gem1", output: "{\"C:\\\\Users\\\\xiaohong\\\\code\\\\atlas\":\"a91c2f\"}" },
      ],
    },
    {
      agent: "copilot-cli",
      ext: "copilot-911c2a",
      title: "Parse events.jsonl without double-counting toolRequests",
      cwd: "D:\\work\\agentferry",
      project: project("agentferry", "D:\\work\\agentferry", "feat/copilot", "github.com/xiaohong/agentferry"),
      model: "claude-fable-5",
      createdAgo: 3600,
      updatedAgo: 1000,
      sourcePath: "C:\\Users\\xiaohong\\.copilot\\session-state\\911c2a\\events.jsonl",
      events: [
        { kind: "message", role: "user", at: at(1060), text: "Copilot 的 assistant.message 里带 toolRequests，后面又有 tool.execution_start。是不是会重复？" },
        { kind: "message", role: "assistant", at: at(1052), text: "会。用 toolCallId 去重：assistant.message 里的 toolRequests 先登记，execution_start 遇到同一个 id 就跳过。反向的旧版本没有 toolRequests，则保留 execution_start。" },
        { kind: "tool_call", at: at(1048), name: "shell", callId: "call_cp1", input: { command: ["head", "-20", "events.jsonl"] } },
        { kind: "tool_result", at: at(1047), callId: "call_cp1", output: "{\"type\":\"session.start\",\"data\":{\"sessionId\":\"911c2a\",\"context\":{\"cwd\":\"D:\\\\work\\\\agentferry\"}}}" },
      ],
    },
    {
      agent: "zed",
      ext: "zed-thread-5e81",
      title: "Zed threads.db: zstd blobs and schema drift",
      cwd: "C:\\Users\\xiaohong\\code\\zed-lab",
      project: project("zed-lab", "C:\\Users\\xiaohong\\code\\zed-lab", "main", ""),
      model: "claude-sonnet-4-5",
      createdAgo: 5000,
      updatedAgo: 1500,
      sourcePath: "C:\\Users\\xiaohong\\AppData\\Local\\Zed\\threads\\threads.db",
      events: [
        { kind: "message", role: "user", at: at(1560), text: "Zed 把 thread 存在 data BLOB 里，有的是 zstd，有的是 json。怎么稳？" },
        { kind: "message", role: "assistant", at: at(1552), text: "先看 data_type。zstd 走流式解码，json 直接读。解到 SerializedThread 后只取 thread.messages；folder_paths 给 cwd，summary 给标题。parent_id 非空的子线程标记为 sidechain。" },
        { kind: "tool_call", at: at(1548), name: "Bash", callId: "call_zed1", input: { command: "sqlite3 threads.db 'select id,data_type,length(data) from threads limit 3'" } },
        { kind: "tool_result", at: at(1547), callId: "call_zed1", output: "5e81|zstd|182344\n9a12|json|42118" },
      ],
    },
    {
      agent: "cline",
      ext: "1759200000000",
      title: "Cline task dirs: api history vs ui messages",
      cwd: "C:\\Users\\xiaohong\\code\\automation",
      project: project("automation", "C:\\Users\\xiaohong\\code\\automation", "main", ""),
      model: "claude-sonnet-4-5",
      createdAgo: 7000,
      updatedAgo: 2100,
      sourcePath: "C:\\Users\\xiaohong\\AppData\\Roaming\\Code\\User\\globalStorage\\saoudrizwan.claude-dev\\tasks\\1759200000000",
      events: [
        { kind: "message", role: "user", at: at(2160), text: "Cline 的 task 目录里有两份记录，应该信哪个？" },
        { kind: "message", role: "assistant", at: at(2152), text: "api_conversation_history.json 是发给模型的真实消息，优先用它。ui_messages.json 只用来补 cwd、标题和 token 统计。两边都读，但只生成一份事件流。" },
        { kind: "tool_call", at: at(2148), name: "Read", callId: "call_cl1", input: { path: "tasks/1759200000000/task_metadata.json" } },
        { kind: "tool_result", at: at(2147), callId: "call_cl1", output: "{\"title\":\"Fix CI cache\",\"cwd\":\"C:\\\\Users\\\\xiaohong\\\\code\\\\automation\"}" },
      ],
    },
    {
      agent: "vscode-chat",
      ext: "chat-8a7c21",
      title: "VS Code chatSessions JSON export",
      cwd: "C:\\Users\\xiaohong\\code\\atlas",
      project: project("atlas", "C:\\Users\\xiaohong\\code\\atlas", "main", "github.com/xiaohong/atlas"),
      model: "gpt-5",
      createdAgo: 9000,
      updatedAgo: 3000,
      sourcePath: "C:\\Users\\xiaohong\\AppData\\Roaming\\Code\\User\\workspaceStorage\\a11c\\chatSessions\\chat-8a7c21.json",
      events: [
        { kind: "message", role: "user", at: at(3060), text: "VS Code 1.122 的 chatSessions/*.json 里，response 是数组还是字符串？" },
        { kind: "message", role: "assistant", at: at(3052), text: "不同版本都出现过。先按数组读，元素可能是字符串或 {value}；再退回到单个 response 字段。requests[].message.text 是用户输入。" },
        { kind: "tool_call", at: at(3048), name: "Read", callId: "call_vs1", input: { path: "chatSessions/chat-8a7c21.json" } },
        { kind: "tool_result", at: at(3047), callId: "call_vs1", output: "{\"requests\":[{\"message\":{\"text\":\"...\"},\"response\":[{\"value\":\"...\"}],\"timestamp\":179...}]}" },
      ],
    },
  ];

  function makeSession(spec, index) {
    const events = spec.events.map((event, i) => ({
      id: `${spec.ext}-e${i + 1}`,
      seq: i + 1,
      ...event,
    }));
    const externalId = spec.ext;
    return {
      id: `${spec.agent}:${externalId}`,
      agent: spec.agent,
      externalId,
      title: spec.title,
      cwd: spec.cwd,
      project: spec.project,
      createdAt: at(spec.createdAgo),
      updatedAt: at(spec.updatedAgo),
      model: spec.model,
      sourcePath: spec.sourcePath,
      events,
      bytes: 18000 + index * 7311,
      tokens: { input: 12000 + index * 411, output: 3200 + index * 97 },
    };
  }

  const fullSessions = sessionSpecs.map(makeSession);
  const targetSpecs = [
    ["codex", 92, "native"],
    ["claude-code", 88, "native"],
    ["cursor", 63, "handoff"],
    ["codebuddy", 61, "handoff"],
    ["workbuddy", 60, "handoff"],
    ["deepseek-harness", 64, "handoff"],
    ["pi", 66, "handoff"],
    ["qwen-code", 59, "handoff"],
    ["kimi-code", 57, "handoff"],
    ["gemini-cli", 58, "handoff"],
    ["copilot-cli", 60, "handoff"],
    ["opencode", 62, "handoff"],
    ["cline", 55, "handoff"],
    ["zed", 56, "handoff"],
    ["aider", 52, "handoff"],
    ["goose", 58, "handoff"],
    ["crush", 57, "handoff"],
    ["vscode-chat", 54, "handoff"],
  ];

  const counts = {
    messages: 42,
    toolCalls: 18,
    toolResults: 12,
    thinking: 6,
    images: 2,
    fileEdits: 3,
    approvals: 1,
    subagents: 0,
    totalEvents: 84,
  };

  function makeLoss(target, score, mode) {
    if (mode === "native") {
      return {
        target,
        mode,
        counts,
        preserved: ["42 messages", "18 tool calls", "12 tool results", "6 reasoning blocks"],
        lossy: ["3 file edits → paths kept, diffs may flatten", "2 images → reference only"],
        lost: ["1 approval state"],
        notes: [
          "Native write is best-effort: the target's own resume path is used, then verified.",
          "The source transcript is untouched; this is a fork, not a move.",
        ],
        score,
      };
    }
    return {
      target,
      mode,
      counts,
      preserved: ["task intent", "project and branch", "recent conversation"],
      lossy: [
        "42 messages → recent excerpt",
        "18 tool calls → summarized",
        "6 reasoning blocks → flattened",
      ],
      lost: ["2 images", "1 approval state"],
      notes: [
        "Handoff mode writes a compact packet instead of the full native transcript.",
        "The original session is never modified. The target gets a copy you can resume.",
      ],
      score,
    };
  }

  const agentById = new Map(AGENT_SPECS.map((spec) => [spec[0], spec]));
  const targets = targetSpecs.map(([id, score, mode]) => {
    const spec = agentById.get(id);
    const target = {
      id,
      name: spec ? spec[1] : id,
      vendor: spec ? spec[2] : "",
      color: spec ? spec[3] : "#93a09a",
      write: mode === "native" ? "native" : "none",
      resume: mode === "native",
      mode,
      loss: makeLoss(id, score, mode),
    };
    if (mode === "native") {
      target.handoffLoss = makeLoss(id, Math.max(40, score - 22), "handoff");
    }
    return target;
  });

  const links = [
    {
      id: "link-demo-1",
      sourceSessionId: "claude-code:7f3a9c2e-4b11-4c8d-9a21-1f6e0c3b8a44",
      sourceAgent: "claude-code",
      targetSessionId: "codex:ferry-7f3a9c2e",
      targetAgent: "codex",
      mode: "native",
      createdAt: at(35),
      lossScore: 92,
      resumeCommand: "codex resume ferry-7f3a9c2e",
    },
    {
      id: "link-demo-2",
      sourceSessionId: "deepseek-harness:session-6b2e91a4",
      sourceAgent: "deepseek-harness",
      targetSessionId: "claude-code:ferry-6b2e91a4",
      targetAgent: "claude-code",
      mode: "handoff",
      createdAt: at(170),
      lossScore: 74,
      resumeCommand: "claude --resume ferry-6b2e91a4",
    },
    {
      id: "link-demo-3",
      sourceSessionId: "codebuddy:cb-20261130-8f21",
      sourceAgent: "codebuddy",
      targetSessionId: "codex:ferry-cb8f21",
      targetAgent: "codex",
      mode: "handoff",
      createdAt: at(410),
      lossScore: 58,
      resumeCommand: "codex resume ferry-cb8f21",
    },
  ];

  function metaOf(session) {
    const messages = session.events.filter((e) => e.kind === "message");
    const tools = session.events.filter((e) => e.kind === "tool_call");
    const thinking = session.events.filter((e) => e.kind === "thinking");
    const images = messages.reduce((n, e) => n + (e.images || 0), 0);
    const files = session.events.filter((e) => e.kind === "file_edit");
    const searchText = session.events
      .filter((e) => e.kind === "message" || e.kind === "thinking")
      .map((e) => e.text)
      .join("\n")
      .slice(0, 12000);
    return {
      id: session.id,
      agent: session.agent,
      externalId: session.externalId,
      title: session.title,
      cwd: session.cwd,
      project: session.project,
      createdAt: session.createdAt,
      updatedAt: session.updatedAt,
      model: session.model,
      sourcePath: session.sourcePath,
      bytes: session.bytes,
      messageCount: messages.length,
      toolCallCount: tools.length,
      thinkingCount: thinking.length,
      imageCount: images,
      fileEditCount: files.length,
      tokens: session.tokens,
      searchText,
    };
  }

  const metas = fullSessions.map(metaOf);
  const details = {};
  for (const session of fullSessions) {
    const meta = metaOf(session);
    details[session.id] = {
      session,
      links: {
        outgoing: links.filter((link) => link.sourceSessionId === session.id),
        incoming: links.filter((link) => link.targetSessionId === session.id),
      },
      targets,
      counts: {
        messages: meta.messageCount,
        tools: meta.toolCallCount,
        thinking: meta.thinkingCount,
        files: meta.fileEditCount,
      },
      redacted: true,
    };
  }

  const sessionsByAgent = {};
  for (const meta of metas) sessionsByAgent[meta.agent] = (sessionsByAgent[meta.agent] || 0) + 1;

  const agents = AGENT_SPECS.map(([id, name, vendor, color, read, write, status, installed, roots]) => ({
    id,
    name,
    vendor,
    color,
    status,
    capabilities: {
      read,
      write,
      resume: write === "native",
      thinking: write === "native" ? "native" : "lossy",
      tools: "lossy",
      images: "none",
      approvals: "none",
      subagents: "none",
      liveHooks: false,
    },
    installed,
    files: installed ? 2 + ((id.length * 7) % 19) : 0,
    sessions: sessionsByAgent[id] || 0,
    note: installed ? undefined : undefined,
    roots,
  }));

  const projectsMap = new Map();
  for (const meta of metas) {
    const key = meta.project.path || meta.project.name;
    const entry = projectsMap.get(key) || { ...meta.project, count: 0 };
    entry.count++;
    projectsMap.set(key, entry);
  }
  const projects = [...projectsMap.values()].sort((a, b) => b.count - a.count);

  window.__FERRY_DATA__ = {
    bootstrap: {
      app: {
        name: "AgentFerry",
        version: "0.1.0",
        dataDir: "C:\\Users\\xiaohong\\.agentferry",
        platform: "win32",
        node: "v22.23.5",
        redact: true,
      },
      agents,
      projects,
      sessions: metas,
      totalSessions: metas.length,
      links,
      scannedAt: at(7),
      scan: { running: false, agents: [], totalSessions: metas.length },
      truncated: false,
    },
    details,
    targets,
    links,
  };
  window.__FERRY_DEMO__ = true;
})();
