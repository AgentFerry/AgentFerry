package projectfork

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSwitchClaudeToCodex: the plan, the switch and its undo — Claude Code's
// instructions, skills and conversation go to Codex in the same folder;
// Codex's TOML MCP file is named as unsupported, not written.
func TestSwitchClaudeToCodex(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "CLAUDE.md"), "# House rules\n\nUse pnpm.\n")
	mustWrite(t, filepath.Join(dir, ".claude", "skills", "pdf", "SKILL.md"), "---\nname: pdf\n---\nRead PDFs.\n")
	mustWrite(t, filepath.Join(dir, ".mcp.json"), `{"mcpServers":{"docs":{"command":"npx","args":["-y","docs-mcp"],"env":{"TOKEN":"x"}}}}`)
	carried := filepath.Join(t.TempDir(), "session.jsonl")
	mustWrite(t, carried, "{}\n")

	req := Request{Dir: dir, From: "claude", To: "codex", Carry: true,
		Relay: &Relay{Agent: "claude", ID: "abc", Title: "the conversation", Last: time.Now()}}
	p, err := Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	if p.Relay == nil || !hasAction(p.Items, Conversation, Add) {
		t.Fatalf("plan = %+v, want the conversation offered", p)
	}
	if !hasItem(p.Items, Instructions, Add, "AGENTS.md") {
		t.Errorf("items = %+v, want the instructions added to AGENTS.md", p.Items)
	}
	if !hasItem(p.Items, Skills, Add, ".agents/skills/pdf") {
		t.Errorf("items = %+v, want the skill copied to .agents/skills", p.Items)
	}
	if !hasItem(p.Items, MCP, Unsupported, "") {
		t.Errorf("items = %+v, want Codex's MCP named unsupported", p.Items)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("plan wrote AGENTS.md")
	}

	applied, err := Apply(req, func(Relay) (Session, error) {
		return Session{Agent: "codex", ID: "new", Path: carried, Command: "codex resume new"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if applied.Session == nil || applied.Session.ID != "new" {
		t.Errorf("applied = %+v, want the carried session", applied)
	}
	agents, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agents), "Use pnpm.") || !strings.Contains(string(agents), blockBegin+"claude") {
		t.Errorf("AGENTS.md = %q, want the source text in a marked block", agents)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "pdf", "SKILL.md")); err != nil {
		t.Errorf("skill not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".codex", "config.toml")); !os.IsNotExist(err) {
		t.Errorf("Codex's TOML file was written")
	}
	if _, err := os.Stat(filepath.Join(dir, ".agentferry", "forks", applied.Fork.ID+".json")); err != nil {
		t.Errorf("manifest not written: %v", err)
	}

	// the plan again: the instructions block and the skill are there now
	p2, err := Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	if !hasItem(p2.Items, Instructions, Skip, "AGENTS.md") {
		t.Errorf("items = %+v, want the block seen", p2.Items)
	}
	if !hasItem(p2.Items, Skills, Skip, ".agents/skills/pdf") {
		t.Errorf("items = %+v, want the skill seen", p2.Items)
	}
	if p2.Undo == nil || p2.Undo.ID != applied.Fork.ID {
		t.Errorf("undo = %+v, want the switch just made", p2.Undo)
	}

	u, err := Undo(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if u.Session != "new" {
		t.Errorf("undo = %+v, want the carried session removed", u)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("undo left AGENTS.md")
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents")); !os.IsNotExist(err) {
		t.Errorf("undo left .agents")
	}
	if _, err := os.Stat(carried); !os.IsNotExist(err) {
		t.Errorf("undo left the carried session")
	}
	if _, err := os.Stat(filepath.Join(dir, ".agentferry")); !os.IsNotExist(err) {
		t.Errorf("undo left .agentferry")
	}
}

// TestSwitchKeepsTheTargetsOwnText: a file the target already has keeps
// every line of it, and undo puts the file back exactly.
func TestSwitchKeepsTheTargetsOwnText(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "CLAUDE.md"), "from Claude\n")
	mustWrite(t, filepath.Join(dir, "AGENTS.md"), "the user's own Codex notes")
	before, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))

	req := Request{Dir: dir, From: "claude", To: "codex"}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if !strings.HasPrefix(string(after), string(before)) || !strings.Contains(string(after), "from Claude") {
		t.Errorf("AGENTS.md = %q, want the user's text kept and the source appended", after)
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	back, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if string(back) != string(before) {
		t.Errorf("AGENTS.md = %q after undo, want %q", back, before)
	}
}

// TestSwitchMCPToGemini: a Claude Code stdio and HTTP server are written in
// Gemini CLI's shape, a name Gemini already has is left as it is, and undo
// takes the file away when agentferry made it.
func TestSwitchMCPToGemini(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".mcp.json"), `{"mcpServers":{
		"docs":{"command":"npx","args":["-y","docs-mcp"],"env":{"TOKEN":"x"}},
		"search":{"type":"http","url":"https://mcp.example/search","headers":{"A":"b"}}}}`)
	req := Request{Dir: dir, From: "claude", To: "gemini"}
	p, err := Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	if !hasItemNamed(p.Items, MCP, Add, "docs") || !hasItemNamed(p.Items, MCP, Add, "search") {
		t.Fatalf("items = %+v, want both servers", p.Items)
	}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".gemini", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	if root.Servers["docs"]["command"] != "npx" {
		t.Errorf("docs = %+v, want the command", root.Servers["docs"])
	}
	if root.Servers["search"]["httpUrl"] != "https://mcp.example/search" {
		t.Errorf("search = %+v, want Gemini's httpUrl", root.Servers["search"])
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".gemini", "settings.json")); !os.IsNotExist(err) {
		t.Errorf("undo left the file agentferry made")
	}
}

// TestSwitchMakesASeed: a project with no instructions file gets one made
// from the seed, and the target reads it — then undo takes both away.
func TestSwitchMakesASeed(t *testing.T) {
	dir := t.TempDir()
	req := Request{Dir: dir, From: "claude", To: "codex", Seed: "# demo\n\nFolder: somewhere\nRecent work:\n- the parser"}
	p, err := Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	if !hasItem(p.Items, Instructions, Add, "CLAUDE.md") || !hasItem(p.Items, Instructions, Add, "AGENTS.md") {
		t.Fatalf("items = %+v, want the seed and the target's file", p.Items)
	}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if err != nil || !strings.Contains(string(seed), "the parser") {
		t.Errorf("CLAUDE.md = %q, %v, want the seed", seed, err)
	}
	agents, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil || !strings.Contains(string(agents), "the parser") {
		t.Errorf("AGENTS.md = %q, %v, want the seed carried over", agents, err)
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"CLAUDE.md", "AGENTS.md"} {
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Errorf("undo left %s", f)
		}
	}
}

func TestPlanSameAgent(t *testing.T) {
	dir := t.TempDir()
	if _, err := Plan(Request{Dir: dir, From: "claude", To: "claude"}); err == nil {
		t.Fatal("switching an agent to itself was planned")
	}
}

// TestPlanNamesWhatItCantCarry: a model choice and an agent-specific ignore
// file are in the plan as unsupported, so the preview says they stay; a
// settings file with neither is not mentioned.
func TestPlanNamesWhatItCantCarry(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"model":"opus","permissions":{"deny":["Bash(rm)"]}}`)
	mustWrite(t, filepath.Join(dir, "CLAUDE.md"), "rules\n")
	mustWrite(t, filepath.Join(dir, ".cursorignore"), "build/\n")

	p, err := Plan(Request{Dir: dir, From: "claude", To: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasItemFrom(p.Items, Settings, Unsupported, ".claude/settings.json") {
		t.Errorf("items = %+v, want the model setting named", p.Items)
	}
	if hasAction(p.Items, Ignore, Unsupported) {
		t.Errorf("items = %+v, want no ignore file of Claude's named", p.Items)
	}
	// Cursor's own ignore file is the one a switch from Cursor can't carry.
	pc, err := Plan(Request{Dir: dir, From: "cursor", To: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasItemFrom(pc.Items, Ignore, Unsupported, ".cursorignore") {
		t.Errorf("items = %+v, want the ignore file named", pc.Items)
	}

	// Cursor is the agent whose ignore file it is; Codex has none to name.
	p2, err := Plan(Request{Dir: dir, From: "codex", To: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if hasAction(p2.Items, Settings, Unsupported) || hasAction(p2.Items, Ignore, Unsupported) {
		t.Errorf("items = %+v, want nothing of Codex's named", p2.Items)
	}

	plain := t.TempDir()
	mustWrite(t, filepath.Join(plain, ".claude", "settings.json"), `{"permissions":{"allow":["Read"]}}`)
	p3, err := Plan(Request{Dir: plain, From: "claude", To: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if hasAction(p3.Items, Settings, Unsupported) {
		t.Errorf("items = %+v, want a settings file without a model left out", p3.Items)
	}
}

func TestModelNameCopiesWithoutKeys(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"model":"opus","env":{"ANTHROPIC_AUTH_TOKEN":"sk-own"}}`)
	p, err := Plan(Request{Dir: dir, From: "claude", To: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasItem(p.Items, Settings, Add, ".codex/config.toml") {
		t.Fatalf("items %+v", p.Items)
	}
	if _, err := Apply(Request{Dir: dir, From: "claude", To: "codex"}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".codex", "config.toml"))
	if err != nil || !strings.Contains(string(b), `model = "opus"`) || strings.Contains(string(b), "sk-own") {
		t.Fatalf("toml %q %v", b, err)
	}
	src, err := os.ReadFile(filepath.Join(dir, ".claude", "settings.json"))
	if err != nil || !strings.Contains(string(src), "sk-own") {
		t.Fatalf("source %q %v", src, err)
	}
}

func TestModelCopyUndoKeepsExistingJSON(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"model":"opus"}`)
	const original = "{\n  // keep this comment\n  \"permissions\": {\"deny\": [\"Bash\"]},\n  \"env\": {\"ANTHROPIC_AUTH_TOKEN\": \"sk-own\"}\n}\n"
	mustWrite(t, filepath.Join(dir, "opencode.json"), original)
	if _, err := Apply(Request{Dir: dir, From: "claude", To: "opencode"}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !strings.Contains(s, `"model": "opus"`) || !strings.Contains(s, "// keep this comment") || !strings.Contains(s, "sk-own") {
		t.Fatalf("settings:\n%s", s)
	}
	if strings.Index(s, `"permissions"`) > strings.Index(s, `"env"`) {
		t.Fatalf("key order:\n%s", s)
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	back, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	if err != nil || string(back) != original {
		t.Fatalf("undo left %q %v", back, err)
	}
}

func TestModelCopyUndoRemovesAFileItCreated(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"model":"opus"}`)
	if _, err := Apply(Request{Dir: dir, From: "claude", To: "codex"}, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".codex", "config.toml")
	if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), `model = "opus"`) {
		t.Fatalf("created %q %v", b, err)
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("undo kept the file it created: %v", err)
	}
}

func TestModelCopyLeavesCodexTablesAtTheTopLevel(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"model":"opus"}`)
	const original = "approval_policy = \"never\"\n\n[mcp_servers.foo]\ncommand = \"run\"\n"
	mustWrite(t, filepath.Join(dir, ".codex", "config.toml"), original)
	p, err := Plan(Request{Dir: dir, From: "claude", To: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasItem(p.Items, Settings, Add, ".codex/config.toml") {
		t.Fatalf("items %+v", p.Items)
	}
	if _, err := Apply(Request{Dir: dir, From: "claude", To: "codex"}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Index(s, `model = "opus"`) < 0 || strings.Index(s, `model = "opus"`) > strings.Index(s, "[mcp_servers.foo]") {
		t.Fatalf("model landed inside a table:\n%s", s)
	}
	if !strings.Contains(s, "approval_policy = \"never\"") || !strings.Contains(s, `command = "run"`) {
		t.Fatalf("toml changed:\n%s", s)
	}
}

func TestPlainModelIgnoresTOMLInsideATable(t *testing.T) {
	if got := plainModel(".codex/config.toml", []byte("[profiles.opus]\nmodel = \"opus\"\n")); got != "" {
		t.Fatalf("nested model read as top level: %q", got)
	}
	if got := plainModel(".codex/config.toml", []byte("model = \"opus\" # chosen\n")); got != "opus" {
		t.Fatalf("top level model %q", got)
	}
}

func TestModelCopyEditsTheTargetsExistingSettingsFile(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"model":"opus"}`)
	mustWrite(t, filepath.Join(dir, "opencode.jsonc"), "{\n  // keep this comment\n  \"theme\": \"dark\"\n}\n")
	p, err := Plan(Request{Dir: dir, From: "claude", To: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasItem(p.Items, Settings, Add, "opencode.jsonc") {
		t.Fatalf("items %+v", p.Items)
	}
	if _, err := Apply(Request{Dir: dir, From: "claude", To: "opencode"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "opencode.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("created a second settings file: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "opencode.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"model": "opus"`) || !strings.Contains(s, "// keep this comment") || !strings.Contains(s, `"theme": "dark"`) {
		t.Fatalf("settings:\n%s", s)
	}
}

func TestIgnoreRulesCopyToTheTargetsFile(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".cursorignore"), "build/\n")
	p, err := Plan(Request{Dir: dir, From: "cursor", To: "cline"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasItem(p.Items, Ignore, Add, ".clineignore") {
		t.Fatalf("items %+v", p.Items)
	}
	if _, err := Apply(Request{Dir: dir, From: "cursor", To: "cline"}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".clineignore"))
	if err != nil || !strings.Contains(string(b), "build/") || !strings.Contains(string(b), LoopMark) {
		t.Fatalf("copied %q %v", b, err)
	}
	src, err := os.ReadFile(filepath.Join(dir, ".cursorignore"))
	if err != nil || string(src) != "build/\n" {
		t.Fatalf("source %q %v", src, err)
	}
	again, err := Plan(Request{Dir: dir, From: "cursor", To: "cline"})
	if err != nil || !hasItem(again.Items, Ignore, Skip, ".clineignore") {
		t.Fatalf("second %+v %v", again.Items, err)
	}
}

func TestHandoffKeepsLabeledSections(t *testing.T) {
	got := collectHandoff("plain sentence stays out\n## Goal\nship the parser\n## Decisions\nkeep the folder name\n- Decision: use the override\n坑：不要覆盖\n## Next steps\nread it back\n1. Goal: also the numbered line\n")
	want := map[string][]string{
		"Goal":       {"ship the parser", "also the numbered line"},
		"Decisions":  {"keep the folder name", "use the override"},
		"Pitfalls":   {"不要覆盖"},
		"Next steps": {"read it back"},
	}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for _, part := range got {
		if strings.Join(part.lines, "|") != strings.Join(want[part.name], "|") {
			t.Fatalf("%s %+v", part.name, part.lines)
		}
	}
}

func mustWrite(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasAction(items []Item, kind, action string) bool {
	for _, it := range items {
		if it.Kind == kind && it.Action == action {
			return true
		}
	}
	return false
}

func hasItem(items []Item, kind, action, target string) bool {
	for _, it := range items {
		if it.Kind == kind && it.Action == action && (target == "" || it.Target == target) {
			return true
		}
	}
	return false
}

func hasItemNamed(items []Item, kind, action, name string) bool {
	for _, it := range items {
		if it.Kind == kind && it.Action == action && it.Name == name {
			return true
		}
	}
	return false
}

func hasItemFrom(items []Item, kind, action, source string) bool {
	for _, it := range items {
		if it.Kind == kind && it.Action == action && it.Source == source {
			return true
		}
	}
	return false
}

// TestNoSkillsOrSubagentsFromAnAgentWithoutProjectFolders: Claude Desktop
// reads skills and subagents user-wide only, so a project of its has no
// project skills or subagents folder; its top-level folders and files are
// not skills and subagents, and must not be copied as such (node_modules and
// package.json went to .agents/skills and .codex/agents before this held).
func TestNoSkillsOrSubagentsFromAnAgentWithoutProjectFolders(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "package.json"), "{}\n")
	mustWrite(t, filepath.Join(dir, "README.md"), "# app\n")
	mustWrite(t, filepath.Join(dir, "node_modules", ".bin", "cli"), "#!/bin/sh\n")
	mustWrite(t, filepath.Join(dir, "deploy", "run.sh"), "#!/bin/sh\n")

	p, err := Plan(Request{Dir: dir, From: "claude-desktop", To: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range p.Items {
		if it.Kind == Skills || it.Kind == Subagents {
			t.Fatalf("items = %+v, want none of its top-level folders or files as skills or subagents", it)
		}
	}
}
