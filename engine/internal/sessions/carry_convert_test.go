package sessions

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/desktopdir"
)

// The fixtures are real sessions of the same project, made in a sandbox
// home: Claude Code 2.1.310 running Bash, Write, Read and Edit over two
// turns, and Codex 0.162.1 running exec_command (apply_patch among them)
// over two. Only the attachments' text (the system prompt and instruction
// files Claude Code attached) is taken out; their lines stay, as the chain
// of parents runs through them.
const (
	carryCwd    = "/Users/yetone/workspace/projects/agentferry-wt/carry-sb/proj"
	carryClaude = "5b0c7a1e-3f2d-4c8b-9a6e-1d2c3b4a5f60"
	carryCodex  = "01a1712c-4d18-79a3-8dad-145c6b40351e"
)

func carrySetup(t *testing.T) (claudeSrc, codexSrc string) {
	claude, codex := setup(t)
	name, err := claudeProjectName(carryCwd)
	if err != nil {
		t.Fatal(err)
	}
	claudeSrc = filepath.Join(claude, "projects", name, carryClaude+".jsonl")
	codexSrc = filepath.Join(codex, "sessions", "2026", "10", "25", "rollout-2026-10-25T11-48-11-"+carryCodex+".jsonl")
	for src, to := range map[string]string{"testdata/carry/claude-tools.jsonl": claudeSrc, "testdata/carry/codex-tools.jsonl": codexSrc} {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Dir(to), 0o755)
		if err := os.WriteFile(to, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(codex, "config.toml"), []byte("model_provider = \"agentferry\"\n"), 0o644)
	old := agentThere
	agentThere = func(string) bool { return true }
	t.Cleanup(func() {
		agentThere = old
		carriedMu.Lock()
		carried = map[carryKey]CarryResult{}
		carriedMu.Unlock()
	})
	Reset()
	return
}

func readLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, l := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		var m map[string]any
		if err := json.Unmarshal(l, &m); err != nil {
			t.Fatalf("line %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func sum(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A Claude Code session is carried on in Codex: a new rollout in Codex's
// own folder, which Codex's own reader takes as a rollout (its provider the
// one Codex uses now, no base_instructions of agentferry's), the Bash call as
// Codex's exec_command with its output, the other tools as what the agent
// said, the thinking left behind, and the Claude Code file as it was.
func TestCarryClaudeToCodex(t *testing.T) {
	src, _ := carrySetup(t)
	before := sum(t, src)
	s, ok := Find("claude", carryClaude)
	if !ok {
		t.Fatal("claude session not found")
	}
	if carryNames(s.Carry) != "codex,opencode,grok,pi,omp,claude-desktop,gemini,qwen,droid,cline" {
		t.Fatalf("carry %+v", s.Carry)
	}
	r, err := CarryOver(s, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if r.Agent != "codex" || !strings.HasPrefix(r.Path, filepath.Join(CodexDir(), "sessions")+string(filepath.Separator)) ||
		!strings.HasSuffix(r.Path, "-"+r.ID+".jsonl") || !strings.Contains(r.Command, "codex resume "+r.ID) {
		t.Fatalf("result %+v", r)
	}
	if sum(t, src) != before {
		t.Fatal("the source was changed")
	}
	raw := sum(t, r.Path)
	lines := readLines(t, r.Path)
	meta := lines[0]["payload"].(map[string]any)
	if lines[0]["type"] != "session_meta" || meta["id"] != r.ID || meta["cwd"] != carryCwd || meta["model_provider"] != "agentferry" || meta["base_instructions"] != nil {
		t.Fatalf("session_meta %v", lines[0])
	}
	if !strings.HasPrefix(raw, `{"timestamp":`) {
		t.Fatalf("a line's fields not in Codex's order: %.80s", raw)
	}
	for _, no := range []string{"The user wants me to", "thinking", "signature", "reasoning"} {
		if strings.Contains(raw, no) {
			t.Fatalf("%q carried over", no)
		}
	}
	var users, says []string
	var call, out map[string]any
	for _, l := range lines[1:] {
		p := l["payload"].(map[string]any)
		switch {
		case l["type"] == "event_msg" && p["type"] == "user_message":
			users = append(users, p["message"].(string))
		case l["type"] == "event_msg" && p["type"] == "agent_message":
			says = append(says, p["message"].(string))
		case p["type"] == "function_call":
			call = p
		case p["type"] == "function_call_output":
			out = p
		}
	}
	if len(users) != 2 || !strings.HasPrefix(users[0], "My dog is called Biscuit.") || !strings.HasPrefix(users[1], "Use the Read tool") {
		t.Fatalf("users %q", users)
	}
	var args struct{ Cmd, Workdir string }
	if call == nil || call["name"] != "exec_command" || json.Unmarshal([]byte(call["arguments"].(string)), &args) != nil ||
		args.Cmd != "wc -l calc.py" || args.Workdir != carryCwd || out == nil || out["call_id"] != call["call_id"] || out["output"] != "       6 calc.py" {
		t.Fatalf("call %v output %v", call, out)
	}
	joined := strings.Join(says, "\n")
	for _, want := range []string{"[Write]", "[Read]", "[Edit]", "def sub(a, b)", "calc.py has 6 lines.", "Done. Added the `sub(a, b)` function"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("%q not said in %q", want, joined)
		}
	}
	// agentferry lists it as Codex's, and reads it as Codex's
	Reset()
	c, ok := Find("codex", r.ID)
	if !ok || c.Cwd != carryCwd || !strings.HasPrefix(c.Title, "From Claude Code: My dog is called Biscuit") || len(c.Models) != 0 {
		t.Fatalf("listed %+v (found %v)", c, ok)
	}
	// asked again for the same file: Codex's catalog is a native write of
	// its own, so this is a new thread rather than a cached result.
	again, err := CarryOver(s, "codex")
	if err != nil || again.ID == r.ID || again.Path == r.Path {
		t.Fatalf("again %+v %v, want a new thread beside %+v", again, err, r)
	}
	for _, id := range []string{r.ID, again.ID} {
		if _, ok := Find("codex", id); !ok {
			t.Fatalf("Codex does not list %s", id)
		}
	}
}

// A Codex session is carried on in Claude Code: a new session in the
// project's folder of Claude Code's, its lines chained by parentUuid, the
// shell calls as Bash with their output, Codex's context and reasoning
// left behind, and no line of it counted as a call of a model.
func TestCarryCodexToClaude(t *testing.T) {
	_, src := carrySetup(t)
	before := sum(t, src)
	s, ok := Find("codex", carryCodex)
	if !ok {
		t.Fatal("codex session not found")
	}
	r, err := CarryOver(s, "claude")
	if err != nil {
		t.Fatal(err)
	}
	name, _ := claudeProjectName(carryCwd)
	if r.Path != filepath.Join(ClaudeDir(), "projects", name, r.ID+".jsonl") || !strings.Contains(r.Command, "claude --resume "+r.ID) {
		t.Fatalf("result %+v", r)
	}
	if sum(t, src) != before {
		t.Fatal("the source was changed")
	}
	raw := sum(t, r.Path)
	if !strings.HasPrefix(raw, `{"parentUuid":null,"isSidechain":false,"type":"user"`) {
		t.Fatalf("first line %.120s", raw)
	}
	for _, no := range []string{"environment_context", "skills_instructions", "Answer. Also maybe note", "Need edit.", "encrypted_content", "\\u003c"} {
		if strings.Contains(raw, no) {
			t.Fatalf("%q carried over", no)
		}
	}
	lines := readLines(t, r.Path)
	parent := any(nil)
	var users []string
	var bash, ids []string
	results := map[string]string{}
	for _, l := range lines {
		// Claude Code's own custom-title lines carry no parentUuid or uuid.
		// The fixtures in testdata/claude-forks are the same shape, and the
		// reader treats them as a title, not as a turn in the chain.
		if l["type"] == "custom-title" {
			if l["customTitle"] == "" || l["sessionId"] != r.ID {
				t.Fatalf("custom title %v", l)
			}
			continue
		}
		if l["parentUuid"] != parent || l["sessionId"] != r.ID || l["cwd"] != carryCwd {
			t.Fatalf("line %v after %v", l, parent)
		}
		parent = l["uuid"]
		m := l["message"].(map[string]any)
		if l["type"] == "user" {
			if text, ok := m["content"].(string); ok {
				users = append(users, text)
			} else {
				for _, b := range m["content"].([]any) {
					b := b.(map[string]any)
					results[b["tool_use_id"].(string)] = b["content"].(string)
				}
			}
			continue
		}
		if m["model"] != "<synthetic>" {
			t.Fatalf("assistant line %v", m)
		}
		for _, b := range m["content"].([]any) {
			b := b.(map[string]any)
			if b["type"] == "tool_use" {
				in := b["input"].(map[string]any)
				if b["name"] != "Bash" {
					t.Fatalf("tool %v", b)
				}
				bash = append(bash, in["command"].(string))
				ids = append(ids, b["id"].(string))
			}
		}
	}
	if len(users) != 2 || !strings.HasPrefix(users[0], "My favourite colour is teal.") || !strings.HasPrefix(users[1], "Now add a function mul") {
		t.Fatalf("users %q", users)
	}
	if len(bash) != 2 || bash[0] != "cat calc.py" || !strings.HasPrefix(bash[1], "apply_patch <<'PATCH'") || len(results) != 2 {
		t.Fatalf("bash %q results %q", bash, results)
	}
	for _, id := range ids {
		if !strings.Contains(results[id], "def add(a, b):") {
			t.Fatalf("result of %s: %q", id, results[id])
		}
	}
	// agentferry lists it as Claude Code's, with nothing spent
	Reset()
	c, ok := Find("claude", r.ID)
	if !ok || c.Cwd != carryCwd || !strings.HasPrefix(c.Title, "From Codex: ") || len(c.Models) != 0 || c.Cost != 0 {
		t.Fatalf("listed %+v (found %v)", c, ok)
	}
	// and it is carried back the way it came
	if carryNames(c.Carry) != "codex,opencode,grok,pi,omp,claude-desktop,gemini,qwen,droid,cline" {
		t.Fatalf("carry back %+v", c.Carry)
	}
}

// Nothing is offered for a session that can't be read here, one in WSL, or
// for an agent that isn't installed; and only what carries offers is made.
func TestCarryConvertOffered(t *testing.T) {
	carrySetup(t)
	base := Session{Agent: "claude", ID: "c", Cwd: "/w", Path: "/w/c.jsonl"}
	if c := carries(base); carryNames(c) != "codex,opencode,grok,pi,omp,claude-desktop,gemini,qwen,droid,cline" {
		t.Fatalf("carries %+v", c)
	}
	old := ompThere
	ompThere = func() bool { return false }
	t.Cleanup(func() { ompThere = old })
	for agent, want := range map[string]string{"codex": "claude,opencode,grok,pi,omp,claude-desktop,gemini,qwen,droid,cline", "opencode": "claude,codex,grok,pi,omp,claude-desktop,gemini,qwen,droid,cline", "grok": "claude,codex,opencode,pi,omp,claude-desktop,gemini,qwen,droid,cline", "pi": "claude,codex,opencode,grok,claude-desktop,gemini,qwen,droid,cline", "omp": "claude,codex,opencode,grok,pi,claude-desktop,gemini,qwen,droid,cline"} {
		var got []string
		for _, c := range carries(Session{Agent: agent, ID: "x", Cwd: "/w", Path: "/w/x"}) {
			got = append(got, c.Agent)
		}
		if strings.Join(got, ",") != want {
			t.Fatalf("%s carries to %v", agent, got)
		}
	}
	// a read-only session whose agent's conversation can still be read is
	// carried by converting the copy, as Hermes's and Alma's are; one whose
	// agent's conversations can't be read here offers nothing
	if got := carryNames(carries(Session{Agent: "claude", ID: "c", Cwd: "/w", Path: "/w/c.jsonl", ReadOnly: true})); got != "codex,opencode,grok,pi,omp,claude-desktop,gemini,qwen,droid,cline" {
		t.Fatalf("read-only claude carries %s", got)
	}
	for _, s := range []Session{
		{Agent: "widget", ID: "c", Cwd: "/w", Path: "/w/c.jsonl", ReadOnly: true},
		{Agent: "claude", ID: "c", Cwd: "/w", Path: "/w/c.jsonl", WSL: "Ubuntu"},
		{Agent: "claude", ID: "c", Path: "/w/c.jsonl"},
	} {
		if c := carries(s); c != nil {
			t.Fatalf("%+v carried: %+v", s, c)
		}
	}
	if got := carryNames(carries(Session{Agent: "cursor", ID: "o", Cwd: "/w", Path: "/w/o"})); got != "claude,codex,opencode,grok,pi,omp,claude-desktop,gemini,qwen,droid,cline" {
		t.Fatalf("cursor carries %s", got)
	}
	agentThere = func(a string) bool { return a == "claude" }
	if c := carries(base); c != nil {
		t.Fatalf("carried with no other agent: %+v", c)
	}
	agentThere = func(a string) bool { return a == "grok" }
	if c := carries(base); len(c) != 1 || c[0].Agent != "grok" {
		t.Fatalf("carried with Grok Build alone: %+v", c)
	}
	if _, err := CarryOver(base, "codex"); err == nil {
		t.Fatal("converted what wasn't offered")
	}
	if _, err := CarryOver(Session{Agent: "codex", ID: "x", Cwd: "/w", Path: "/w/x.jsonl"}, "cursor"); err == nil {
		t.Fatal("converted for an agent with no writer")
	}
}

// A pasted image goes over as the target's own image, and a compaction
// stands for what came before it: the history Codex kept in its place.
func TestCarryImagesAndCompaction(t *testing.T) {
	dir := t.TempDir()
	img := "iVBORw0KGgo="
	cc := filepath.Join(dir, "c.jsonl")
	os.WriteFile(cc, []byte(`{"parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":[{"type":"text","text":"what is this?"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+img+`"}}]},"uuid":"a","timestamp":"2026-10-25T03:50:25.170Z"}`+"\n"+
		`{"parentUuid":"a","isSidechain":false,"type":"assistant","message":{"id":"msg_1","role":"assistant","content":[{"type":"thinking","thinking":"hmm","signature":"sig"},{"type":"text","text":"a cat"}]},"uuid":"b","timestamp":"2026-10-25T03:50:26.170Z"}`+"\n"+
		`{"parentUuid":"b","isSidechain":true,"type":"user","message":{"role":"user","content":"side"},"uuid":"s","timestamp":"2026-10-25T03:50:27.170Z"}`+"\n"), 0o644)
	items, err := claudeCarryItems(cc)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Text != "what is this?" || len(items[0].Images) != 1 || items[0].Images[0] != "data:image/png;base64,"+img || items[1].Text != "a cat" {
		t.Fatalf("items %+v", items)
	}
	r, err := writeCodexCarry(dir, "/w", "", items, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got, err := codexCarryItems(r.Path)
	if err != nil || len(got) != 2 || len(got[0].Images) != 1 || got[0].Images[0] != items[0].Images[0] || got[1].Text != "a cat" {
		t.Fatalf("codex read back %+v %v", got, err)
	}

	cx := filepath.Join(dir, "x.jsonl")
	os.WriteFile(cx, []byte(`{"timestamp":"2026-10-25T03:48:11.208Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"first, long ago"}]}}`+"\n"+
		`{"timestamp":"2026-10-25T03:48:12.208Z","type":"compacted","payload":{"message":"","replacement_history":[{"type":"message","role":"user","content":[{"type":"input_text","text":"kept"}]},{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,`+img+`"}]}]}}`+"\n"+
		`{"timestamp":"2026-10-25T03:48:13.208Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"after"}]}}`+"\n"), 0o644)
	got, err = codexCarryItems(cx)
	if err != nil || len(got) != 3 || got[0].Text != "kept" || len(got[1].Images) != 1 || got[2].Text != "after" {
		t.Fatalf("compacted %+v %v", got, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	r, err = writeClaudeCarry("/w", "", got, time.Now(), "")
	if err != nil {
		t.Fatal(err)
	}
	back, err := claudeCarryItems(r.Path)
	if err != nil || len(back) != 3 || back[0].Text != "kept" || len(back[1].Images) != 1 || back[1].Images[0] != "data:image/png;base64,"+img || back[2].Text != "after" {
		t.Fatalf("claude read back %+v %v", back, err)
	}
}

// Claude Code can write a line whose parent uuid is not in the file (after
// an auto-compaction whose boundary was not written). Reading the branch
// from the leaf then holds only tool results and replies, and the whole
// session failed to carry ("nothing was said in the session"); the file's
// own order is read instead.
func TestClaudeCarryAfterMissingCompactionBoundary(t *testing.T) {
	dir := t.TempDir()
	cc := filepath.Join(dir, "c.jsonl")
	os.WriteFile(cc, []byte(
		`{"parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":[{"type":"text","text":"first question"}]},"uuid":"u1","timestamp":"2026-12-16T02:25:26.611Z"}`+"\n"+
			`{"parentUuid":"u1","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"first answer"}]},"uuid":"a1","timestamp":"2026-12-16T02:25:27.611Z"}`+"\n"+
			`{"parentUuid":"gone-boundary","isSidechain":false,"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t","content":"ok"}]},"uuid":"r1","timestamp":"2026-12-16T10:12:54.948Z"}`+"\n"+
			`{"parentUuid":"r1","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"after the break"}]},"uuid":"a2","timestamp":"2026-12-16T10:12:58.460Z"}`+"\n"), 0o644)
	items, err := claudeCarryItems(cc)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 3 || !claudeSaysSomething(items) {
		t.Fatalf("items %+v", items)
	}
	if items[0].Kind != "user" || items[0].Text != "first question" || items[1].Text != "first answer" {
		t.Fatalf("items %+v", items)
	}
	last := items[len(items)-1]
	if last.Kind != "assistant" || last.Text != "after the break" {
		t.Fatalf("last %+v (all %+v)", last, items)
	}
}

// Codex's own context is left behind, and a prompt of the user's that
// starts with a tag of theirs is carried: Pi's <file name=…> of a file
// they named, pasted HTML, and the words after an attached image (Codex
// wraps it in <image name=…> and </image>).
func TestCodexOwnWords(t *testing.T) {
	dir := t.TempDir()
	cx := filepath.Join(dir, "x.jsonl")
	line := func(text string) string {
		b, _ := json.Marshal(map[string]any{"timestamp": "2026-10-25T03:48:11.208Z", "type": "response_item",
			"payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": text}}}})
		return string(b) + "\n"
	}
	var body string
	for _, s := range []string{
		"<environment_context>\n  <cwd>/w</cwd>\n</environment_context>",
		"# AGENTS.md instructions for /w\n\n<INSTRUCTIONS>x</INSTRUCTIONS>",
		"<skill>\n<name>x</name>\n</skill>",
		"<turn_aborted>\nThe user interrupted.\n</turn_aborted>",
		"<user_shell_command>\nls\n</user_shell_command>",
		"<subagent_notification>{}</subagent_notification>",
		"<file name=\"/w/red.png\"></file>\nwhat colour is this",
		"<div>pasted</div> why is this red?",
		"<3 thanks",
	} {
		body += line(s)
	}
	// an attached image comes between Codex's own <image> and </image>
	b, _ := json.Marshal(map[string]any{"timestamp": "2026-10-25T03:48:12.208Z", "type": "response_item",
		"payload": map[string]any{"type": "message", "role": "user", "content": []any{
			map[string]any{"type": "input_text", "text": "<image name=[Image #1]>"},
			map[string]any{"type": "input_image", "image_url": carryRed},
			map[string]any{"type": "input_text", "text": "</image>"},
			map[string]any{"type": "input_text", "text": "what colour is this"}}}})
	body += string(b) + "\n"
	os.WriteFile(cx, []byte(body), 0o644)
	items, err := codexCarryItems(cx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.Text)
	}
	if strings.Join(got, "|") != "<file name=\"/w/red.png\"></file>\nwhat colour is this|<div>pasted</div> why is this red?|<3 thanks|what colour is this" {
		t.Fatalf("carried %q", got)
	}
	if n := len(items[len(items)-1].Images); n != 1 {
		t.Fatalf("the image went with %d", n)
	}
}

// Whether an agent is installed was kept by its name alone for 30 s, so
// a listing asked it for one Pi folder was answered for the last one
// looked at, and a listing a moment later, past the 30 s, offered other
// carries for the same sessions (#9593). The answer is kept for the place
// it was looked for in, and a new start (Reset) looks again.
func TestAgentThereAnswersForItsOwnFolder(t *testing.T) {
	setup(t)
	t.Setenv("PATH", t.TempDir()) // no pi command: the folder decides
	dir := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", dir)
	if !agentThere("pi") {
		t.Fatal("pi with its folder there: not installed")
	}
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(dir, "none"))
	if agentThere("pi") {
		t.Error("pi with no folder: given the other folder's answer")
	}
	if err := os.Mkdir(filepath.Join(dir, "none"), 0o755); err != nil {
		t.Fatal(err)
	}
	Reset()
	if !agentThere("pi") {
		t.Error("pi's folder made before a new start: the answer before it kept")
	}
}

func TestEveryCarryTargetReadsBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("QWEN_HOME", filepath.Join(home, ".qwen"))
	t.Setenv("FACTORY_HOME_OVERRIDE", home)
	t.Setenv("CLINE_DIR", filepath.Join(home, ".cline"))
	// The Desktop store below is the Linux one, whatever system runs the
	// test: the carry path is what this tests, not Desktop's discovery.
	oldOS := desktopdir.OS
	desktopdir.OS = "linux"
	t.Cleanup(func() { desktopdir.OS = oldOS })
	acct := filepath.Join(home, ".config", "Claude", "claude-code-sessions", "acct", "org")
	if err := os.MkdirAll(acct, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(acct, "local_existing.json"), []byte(`{"sessionId":"local_existing","cliSessionId":"existing","cwd":"/tmp/old","originCwd":"/tmp/old","createdAt":1,"lastActivityAt":1,"isArchived":false,"title":"Old"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	old := agentThere
	agentThere = func(string) bool { return true }
	t.Cleanup(func() { agentThere = old })
	oldImport := importOpenCode
	t.Cleanup(func() { importOpenCode = oldImport })
	var exported []byte
	importOpenCode = func(_, file string) (string, error) {
		b, err := os.ReadFile(file)
		exported = b
		var e struct {
			Info struct{ ID string } `json:"info"`
		}
		if err == nil {
			err = json.Unmarshal(b, &e)
		}
		return e.Info.ID, err
	}
	parts := []Part{{Role: "user", Kind: "text", Text: "hello from the ferry"}, {Role: "assistant", Kind: "text", Text: "on it"}}
	sources := []string{
		"claude", "claude-desktop", "qoder", "qoder-cn", "codex", "pi", "raft", "cindy", "stepcode", "omp",
		"cursor", "opencode", "zcode", "kimi", "agy", "antigravity", "openmausbot", "catpaw", "dim",
		"liveagent", "workbuddy", "workbuddy-ai", "codebuddy", "hermes", "devin", "grok", "gemini",
		"minimax-code", "dsh", "qwen", "cline", "droid", "alma",
	}
	for _, from := range sources {
		if !HasTranscript(from) {
			continue
		}
		for _, to := range carryWriteTargets {
			if from == to {
				continue
			}
			t.Run(from+"-"+to, func(t *testing.T) {
				cwd := filepath.Join(t.TempDir(), "app")
				if err := os.MkdirAll(cwd, 0o755); err != nil {
					t.Fatal(err)
				}
				r, err := CarryArchive(from, parts, cwd, "Hello", to)
				if err != nil {
					t.Fatal(err)
				}
				if to == "claude-desktop" && !r.Restart {
					t.Fatal("Desktop lists sessions only as it starts, so the carry must ask for a restart")
				}
				if to != "claude-desktop" && r.Restart {
					t.Fatalf("%s has no start-only list; Restart must stay unset", to)
				}
				if to == "opencode" {
					if !strings.Contains(string(exported), "hello from the ferry") || !strings.Contains(string(exported), "on it") {
						t.Fatalf("OpenCode export %s", exported)
					}
					if !strings.Contains(string(exported), `"title":"From `) && !strings.Contains(string(exported), `"title": "From `) {
						t.Fatalf("OpenCode title %s", exported)
					}
					return
				}
				Reset()
				agent := to
				if to == "claude-desktop" {
					agent = "claude"
				}
				s, ok := Find(agent, r.ID)
				if !ok {
					t.Fatalf("%s did not list %s", to, r.ID)
				}
				tr, err := TranscriptOf(s)
				if err != nil {
					t.Fatal(err)
				}
				var text string
				for _, p := range tr.Parts {
					text += p.Text + "\n"
				}
				if !strings.Contains(text, "hello from the ferry") || !strings.Contains(text, "on it") {
					t.Fatalf("transcript %q", text)
				}
				if !strings.HasPrefix(s.Title, "From ") {
					t.Fatalf("%s title %q", to, s.Title)
				}
			})
		}
	}
}

func TestGeminiCarryReadsBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	reg := filepath.Join(home, ".gemini", "projects.json")
	if err := os.MkdirAll(filepath.Dir(reg), 0o755); err != nil {
		t.Fatal(err)
	}
	const before = "{\n  \"projects\": {\n    \"/Users/me/mac-app\": \"mac-app\",\n    \"/home/me/linux-app\": \"linux-app\",\n    \"C:\\\\work\\\\garden\": \"garden\",\n    \"/other\": \"other\"\n  }\n}\n"
	if err := os.WriteFile(reg, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	items := []carryItem{
		{Kind: "user", Text: "hello gemini"},
		{Kind: "assistant", Text: "hi there"},
		{Kind: "call", Name: "read_file", ID: "t1", Input: `{"path":"a.txt"}`, Result: "file body", Done: true},
	}
	for _, cwd := range []string{"/Users/me/mac-app", "/home/me/linux-app", `C:\work\garden`, `C:/work/garden`} {
		r, err := writeGeminiCarry(cwd, "", items, now)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(reg)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != before {
			t.Fatalf("projects.json changed for %s:\n%s", cwd, got)
		}
		abs := geminiAbs(cwd)
		if !strings.Contains(filepath.ToSlash(r.Path), "/.gemini/tmp/") || !strings.HasSuffix(r.Path, ".jsonl") {
			t.Fatalf("%s path %s", cwd, r.Path)
		}
		slug := "linux-app"
		switch {
		case strings.Contains(cwd, "mac-app"):
			slug = "mac-app"
		case strings.Contains(cwd, "garden"):
			slug = "garden"
		}
		if filepath.Base(filepath.Dir(filepath.Dir(r.Path))) != slug {
			t.Fatalf("%s landed in %s", cwd, r.Path)
		}
		b, err := os.ReadFile(r.Path)
		if err != nil {
			t.Fatal(err)
		}
		var meta struct {
			Kind, SessionID, ProjectHash string
		}
		if err := json.Unmarshal(bytes.SplitN(b, []byte("\n"), 2)[0], &meta); err != nil {
			t.Fatal(err)
		}
		if meta.Kind != "main" || meta.SessionID != r.ID || meta.ProjectHash != geminiProjectHash(abs) {
			t.Fatalf("%s meta %+v hash %s", cwd, meta, geminiProjectHash(abs))
		}
		if _, err := os.Stat(filepath.Join(home, ".gemini", "tmp", slug, ".project_root")); !os.IsNotExist(err) {
			t.Fatalf("%s wrote a marker into the existing project: %v", cwd, err)
		}
	}
	again, err := writeGeminiCarry("/home/me/linux-app", "", items, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(again.Path) != filepath.Join(home, ".gemini", "tmp", "linux-app", "chats") {
		t.Fatalf("second carry %s", again.Path)
	}
	got, _ := os.ReadFile(reg)
	if string(got) != before {
		t.Fatalf("second carry rewrote projects.json:\n%s", got)
	}
	Reset()
	s, ok := Find("gemini", again.ID)
	if !ok {
		t.Fatal("gemini did not list the written session")
	}
	tr, err := TranscriptOf(s)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, p := range tr.Parts {
		parts = append(parts, p.Role+"/"+p.Kind+"/"+p.Name+": "+p.Text)
	}
	want := []string{
		"user/text/: hello gemini",
		"assistant/text/: hi there",
		`assistant/tool_use/read_file: {"path":"a.txt"}`,
		"tool/tool_result/read_file: file body",
	}
	if strings.Join(parts, "\n") != strings.Join(want, "\n") {
		t.Fatalf("transcript %q", parts)
	}
}

func TestGeminiCarryLegacyHashDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	items := []carryItem{{Kind: "user", Text: "hello gemini"}, {Kind: "assistant", Text: "hi there"}}
	for _, cwd := range []string{"/home/me/linux-app", "/Users/me/mac-app", `C:\work\garden`, `C:/work/garden`} {
		abs := geminiAbs(cwd)
		hash := geminiProjectHash(abs)
		hashDir := filepath.Join(home, ".gemini", "tmp", hash)
		if err := os.MkdirAll(hashDir, 0o755); err != nil {
			t.Fatal(err)
		}
		r, err := writeGeminiCarry(cwd, "", items, now)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Dir(r.Path) != filepath.Join(hashDir, "chats") {
			t.Fatalf("%s landed in %s, want the hash dir", cwd, r.Path)
		}
		slug := geminiSlugify(filepath.Base(abs))
		if _, err := os.Stat(filepath.Join(home, ".gemini", "tmp", slug)); !os.IsNotExist(err) {
			t.Fatalf("%s also created slug %s: %v", cwd, slug, err)
		}
		if _, err := os.Stat(filepath.Join(home, ".gemini", "projects.json")); !os.IsNotExist(err) {
			t.Fatalf("%s wrote projects.json: %v", cwd, err)
		}
		if _, err := os.Stat(filepath.Join(hashDir, ".project_root")); !os.IsNotExist(err) {
			t.Fatalf("%s wrote a marker into the hash dir: %v", cwd, err)
		}
		if err := os.RemoveAll(filepath.Join(home, ".gemini")); err != nil {
			t.Fatal(err)
		}
	}
	cwd := filepath.Join(home, "Fresh App")
	r, err := writeGeminiCarry(cwd, "", items, now)
	if err != nil {
		t.Fatal(err)
	}
	slug := geminiSlugify(filepath.Base(geminiAbs(cwd)))
	if filepath.Base(filepath.Dir(filepath.Dir(r.Path))) != slug {
		t.Fatalf("new project landed in %s, want slug %s", r.Path, slug)
	}
	marker, err := os.ReadFile(filepath.Join(home, ".gemini", "tmp", slug, ".project_root"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(marker)) != geminiAbs(cwd) {
		t.Fatalf("marker %q", marker)
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini", "projects.json")); err != nil {
		t.Fatal(err)
	}
}

func TestQwenDroidClineCarryReadBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("QWEN_HOME", filepath.Join(home, ".qwen"))
	t.Setenv("FACTORY_HOME_OVERRIDE", home)
	t.Setenv("CLINE_DIR", filepath.Join(home, ".cline"))
	cwd := filepath.Join(home, "My App")
	items := []carryItem{
		{Kind: "user", Text: "hello there"},
		{Kind: "assistant", Text: "on it"},
		{Kind: "call", Name: "read_file", ID: "t1", Input: `{"path":"a.txt"}`, Result: "file body", Done: true},
	}
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	q1, err := writeQwenCarry(cwd, "", items, now)
	if err != nil {
		t.Fatal(err)
	}
	q2, err := writeQwenCarry(cwd, "", items, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(q1.Path) != filepath.Dir(q2.Path) {
		t.Fatalf("qwen dirs %s and %s", q1.Path, q2.Path)
	}
	d, err := writeDroidCarry(cwd, "", items, now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := writeClineCarry(cwd, "", items, now)
	if err != nil {
		t.Fatal(err)
	}
	Reset()
	for _, want := range []struct{ agent, id, tool string }{
		{"qwen", q1.ID, "tool/tool_result/read_file: file body"},
		{"droid", d.ID, "tool/tool_result/read_file: file body"},
		{"cline", c.ID, "tool/tool_result/read_file: file body"},
	} {
		s, ok := Find(want.agent, want.id)
		if !ok {
			t.Fatalf("%s did not list %s", want.agent, want.id)
		}
		tr, err := TranscriptOf(s)
		if err != nil {
			t.Fatal(err)
		}
		var parts []string
		for _, p := range tr.Parts {
			parts = append(parts, p.Role+"/"+p.Kind+"/"+p.Name+": "+p.Text)
		}
		got := strings.Join(parts, "\n")
		if !strings.Contains(got, "user/text/: hello there") || !strings.Contains(got, "assistant/text/: on it") || !strings.Contains(got, want.tool) {
			t.Fatalf("%s transcript %s", want.agent, got)
		}
		if want.agent == "qwen" {
			var parents int
			for _, p := range tr.Parts {
				if p.Parent != "" {
					parents++
				}
			}
			if parents == 0 {
				t.Fatal("qwen parts lost parentUuid")
			}
		}
	}
}

// A conversation carried into Claude Desktop's Code tab is recorded as one
// Desktop ran, so the listing and the stats count it under Desktop.
func TestDesktopCarryIsListedAsDesktop(t *testing.T) {
	dir := t.TempDir()
	claude := filepath.Join(dir, "claude")
	if err := os.MkdirAll(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	Reset()
	t.Cleanup(Reset)
	cwd := filepath.Join(dir, "work")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 2, 4, 5, 6, 0, time.UTC)
	items := []carryItem{
		{Kind: "user", Text: "hello", Time: now},
		{Kind: "assistant", Text: "hi", Time: now},
	}
	got, err := writeClaudeCarry(cwd, "carried", items, now, "claude-desktop")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(got.Path)
	if err != nil {
		t.Fatal(err)
	}
	var first map[string]any
	if err := json.Unmarshal(bytes.SplitN(b, []byte("\n"), 2)[0], &first); err != nil {
		t.Fatal(err)
	}
	if first["entrypoint"] != "claude-desktop" {
		t.Fatalf("entrypoint %v, want claude-desktop", first["entrypoint"])
	}
	var listed Session
	for _, s := range List(All) {
		if s.ID == got.ID {
			listed = s
		}
	}
	if listed.App != "claude-desktop" {
		t.Fatalf("app %q, want claude-desktop", listed.App)
	}
	if _, ok := Find("claude-desktop", got.ID); !ok {
		t.Fatal("the session does not open as Claude Desktop's")
	}
}

// A Hermes conversation lives in its app's live database, listed read only.
// Carrying it to another agent writes a copy as that agent's own session and
// leaves Hermes alone, so the read-only marking must not take its carry away.
func TestHermesSessionCarriesToDesktop(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	oldOS := desktopdir.OS
	desktopdir.OS = "linux"
	t.Cleanup(func() { desktopdir.OS = oldOS })
	acct := filepath.Join(home, ".config", "Claude", "claude-code-sessions", "acct", "org")
	if err := os.MkdirAll(acct, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(acct, "local_existing.json"), []byte(`{"sessionId":"local_existing","cliSessionId":"existing","cwd":"/tmp/old","originCwd":"/tmp/old","createdAt":1,"lastActivityAt":1,"isArchived":false,"title":"Old"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".hermes")
	t.Setenv("HERMES_HOME", root)
	hermesFixture(t, root, "", "carry-1", false)
	oldThere := agentThere
	agentThere = func(string) bool { return true }
	t.Cleanup(func() { agentThere = oldThere })
	Reset()
	t.Cleanup(Reset)

	var src Session
	for _, s := range List(0) {
		if s.Agent == "hermes" {
			src = s
			break
		}
	}
	if src.ID == "" {
		t.Fatal("the Hermes session is not listed")
	}
	if !src.ReadOnly {
		t.Fatalf("Hermes session %+v, want read only", src)
	}
	var offered bool
	for _, c := range carries(src) {
		if c.Agent == "claude-desktop" && c.Convert {
			offered = true
		}
	}
	if !offered {
		t.Fatalf("carries(%s) %+v, want a conversion to Claude Desktop", src.Agent, carries(src))
	}

	r, err := CarryOver(src, "claude-desktop")
	if err != nil {
		t.Fatal(err)
	}
	if r.Agent != "claude" || !r.Restart {
		t.Fatalf("carried %+v", r)
	}
	Reset()
	got, ok := Find("claude-desktop", r.ID)
	if !ok {
		t.Fatalf("Desktop does not list %s", r.ID)
	}
	tr, err := TranscriptOf(got)
	if err != nil {
		t.Fatal(err)
	}
	var text []string
	for _, p := range tr.Parts {
		text = append(text, p.Text)
	}
	all := strings.Join(text, "\n")
	if !strings.Contains(all, "Please inspect this") || !strings.Contains(all, "Done") {
		t.Fatalf("transcript %q", all)
	}
}
