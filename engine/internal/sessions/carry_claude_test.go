package sessions

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// claudeAgentFerrySetup says claude-agentferry is set up (there) and no other
// agent is installed to convert to.
func claudeAgentFerrySetup(t *testing.T, there bool) {
	oldThere, oldAgent := claudeAgentFerryThere, agentThere
	claudeAgentFerryThere = func(string) bool { return there }
	agentThere = func(string) bool { return false }
	t.Cleanup(func() { claudeAgentFerryThere, agentThere = oldThere, oldAgent })
}

// inFolderWant is the line a terminal of this system runs run by in cwd.
func inFolderWant(cwd, run string) string {
	if runtime.GOOS == "windows" {
		return "Set-Location -LiteralPath 'C:\\work\\it''s app'; " + run
	}
	return `cd '/work/it'\''s app' && ` + run
}

// A Claude Code session is carried on in claude-agentferry (baranwang on X):
// the same file, picked up by `claude-agentferry --resume <id>` in the
// session's folder, quoted for this system's shell, nothing converted.
// Offered only with claude-agentferry set up, and never for a session in WSL,
// one only read, or another agent's.
func TestClaudeSessionCarriedToClaudeAgentFerry(t *testing.T) {
	claudeAgentFerrySetup(t, true)
	cwd := "/work/it's app"
	if runtime.GOOS == "windows" {
		cwd = `C:\work\it's app`
	}
	const id = "0b5a7b2e-1c4d-4f7e-9a3b-2d1e5f6a7b8c"
	s := Session{Agent: "claude", ID: id, Cwd: cwd, Path: "/p/" + id + ".jsonl"}
	got := carries(s)
	want := []Carry{{Agent: ClaudeAgentFerry, Command: inFolderWant(cwd, "claude-agentferry --resume "+id)}}
	if !slices.Equal(got, want) {
		t.Fatalf("carries %+v, want %+v", got, want)
	}
	if r := resumeCommand("", "claude", id, cwd, s.Path); r != inFolderWant(cwd, "claude --resume "+id) {
		t.Fatalf("plain claude resumes with %q", r)
	}
	// claude-agentferry comes before the agents a session is converted for
	agentThere = func(a string) bool { return a == "codex" }
	if got := carries(s); len(got) != 2 || got[0].Agent != ClaudeAgentFerry || got[1] != (Carry{Agent: "codex", Convert: true}) {
		t.Fatalf("with Codex too: %+v", got)
	}
	agentThere = func(string) bool { return false }
	for _, other := range []Session{
		{Agent: "claude", ID: id, Cwd: cwd, Path: s.Path, WSL: "Ubuntu"},
		{Agent: "claude", ID: id, Cwd: cwd, Path: s.Path, ReadOnly: true},
		{Agent: "claude", ID: "not an id; rm -rf ~", Cwd: cwd, Path: s.Path},
		{Agent: "codex", ID: id, Cwd: cwd, Path: s.Path},
		{Agent: "cindy", ID: id, Cwd: cwd, Path: s.Path},
	} {
		c := carries(other)
		// AgentFerry keeps a read-only Claude session's own
		// claude-agentferry carry: it only reads the source, so a
		// file-less row can still be opened there. No conversion is
		// offered for one that has no readable transcript.
		if other.ReadOnly && (len(c) != 1 || c[0].Agent != ClaudeAgentFerry) {
			t.Fatalf("read-only carry %+v, want claude-agentferry alone", c)
		} else if !other.ReadOnly && c != nil {
			t.Fatalf("%+v carried: %+v", other, c)
		}
	}
	claudeAgentFerrySetup(t, false)
	if c := carries(s); c != nil {
		t.Fatalf("carried with claude-agentferry not set up: %+v", c)
	}
}

// A Claude Code session whose last turn went through agentferry's gateway is
// claude-agentferry's: Resume is claude-agentferry's line and the carry is plain
// claude's. One last run in plain claude after (the gateway's last call
// long before its last turn), or never through the gateway, stays plain
// claude's. The listed carry is never written in place.
func TestClaudeSessionSideByGateway(t *testing.T) {
	claudeAgentFerrySetup(t, true)
	last := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	listed := func() Session {
		s := Session{Agent: "claude", ID: "c-1", Cwd: "/w", Path: "/w/c-1.jsonl", Last: last}
		s.Resume = resumeCommand("", "claude", s.ID, s.Cwd, s.Path)
		s.Carry = carries(s)
		return s
	}
	plain, agentferry := "cd '/w' && claude --resume c-1", "cd '/w' && claude-agentferry --resume c-1"
	if runtime.GOOS == "windows" {
		plain, agentferry = "Set-Location -LiteralPath '/w'; claude --resume c-1", "Set-Location -LiteralPath '/w'; claude-agentferry --resume c-1"
	}
	s := listed()
	shared := s.Carry
	ClaudeSide(&s, last.Add(-30*time.Second))
	if s.Resume != agentferry || !slices.Equal(s.Carry, []Carry{{Agent: "claude", Command: plain}}) {
		t.Fatalf("last turn through agentferry: resume %q carry %+v", s.Resume, s.Carry)
	}
	if shared[0].Agent != ClaudeAgentFerry {
		t.Fatalf("the listed carry was written in place: %+v", shared)
	}
	for what, at := range map[string]time.Time{
		"never through agentferry":        {},
		"plain claude after agentferry's": last.Add(-time.Hour),
		"plain claude six minutes after":  last.Add(-6 * time.Minute),
	} {
		s := listed()
		ClaudeSide(&s, at)
		if s.Resume != plain || !slices.Equal(s.Carry, []Carry{{Agent: ClaudeAgentFerry, Command: agentferry}}) {
			t.Fatalf("%s: resume %q carry %+v", what, s.Resume, s.Carry)
		}
	}
	// nothing to turn to without claude-agentferry set up
	claudeAgentFerrySetup(t, false)
	s = listed()
	ClaudeSide(&s, last)
	if s.Resume != plain || s.Carry != nil {
		t.Fatalf("without claude-agentferry: resume %q carry %+v", s.Resume, s.Carry)
	}
}

// A Claude Code session is picked up on the config folder it is kept in
// (baranwang on X: a session of `CLAUDE_CONFIG_DIR=~/.claude-agentferry-desktop
// claude` was resumed on ~/.claude, "No conversation found with session
// ID"). Resume and the carry both name the session's folder, plain claude
// and claude-agentferry alike, except ~/.claude while agentferry runs on it; the
// carry to claude-agentferry is offered as the session's own folder is wired
// (one whose plain claude goes through agentferry already offers none). With
// CLAUDE_CONFIG_DIR set elsewhere, ~/.claude is named too.
func TestClaudeSessionResumedOnItsFolder(t *testing.T) {
	setupCalls(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	Reset()
	home, _ := os.UserHomeDir()
	user := func(id string) string {
		return `{"type":"user","timestamp":"` + stamp(0) + `","message":{"role":"user","content":"hello"},"cwd":"/work/app","sessionId":"` + id + `"}`
	}
	for id, folder := range map[string]string{"own1": ".claude", "agentferry1": ".claude-agentferry", "desk1": ".claude-agentferry-desktop", "work1": ".claude-work"} {
		writeLines(t, filepath.Join(home, folder, "projects", "-work-app", id+".jsonl"), user(id))
	}
	// plain claude on Claude AgentFerry's folder goes through agentferry: no carry
	asked := map[string]bool{}
	old, oldAgent := claudeAgentFerryThere, agentThere
	claudeAgentFerryThere = func(dir string) bool {
		asked[filepath.Base(dir)] = true
		return filepath.Base(dir) != ".claude-agentferry-desktop"
	}
	agentThere = func(string) bool { return false }
	t.Cleanup(func() { claudeAgentFerryThere, agentThere = old, oldAgent })

	cd := "cd '/work/app' && "
	on := func(folder string) string { return "CLAUDE_CONFIG_DIR=~/" + folder + " " }
	if runtime.GOOS == "windows" {
		cd = "Set-Location -LiteralPath '/work/app'; "
		on = func(folder string) string { return `$env:CLAUDE_CONFIG_DIR="$HOME\` + folder + `"; ` }
	}
	rows := func() map[string]Session {
		out := map[string]Session{}
		for _, s := range List(0) {
			if s.Agent == "claude" {
				out[s.ID] = s
			}
		}
		return out
	}
	got := rows()
	for id, want := range map[string]struct {
		resume string
		carry  []Carry
	}{
		"own1":        {cd + "claude --resume own1", []Carry{{Agent: ClaudeAgentFerry, Command: cd + "claude-agentferry --resume own1"}}},
		"agentferry1": {cd + on(".claude-agentferry") + "claude --resume agentferry1", []Carry{{Agent: ClaudeAgentFerry, Command: cd + on(".claude-agentferry") + "claude-agentferry --resume agentferry1"}}},
		"desk1":       {cd + on(".claude-agentferry-desktop") + "claude --resume desk1", nil},
		"work1":       {cd + on(".claude-work") + "claude --resume work1", []Carry{{Agent: ClaudeAgentFerry, Command: cd + on(".claude-work") + "claude-agentferry --resume work1"}}},
	} {
		s, ok := got[id]
		if !ok {
			t.Fatalf("%s not listed: %v", id, got)
		}
		if s.Resume != want.resume || !slices.Equal(s.Carry, want.carry) {
			t.Errorf("%s: resume %q carry %+v\nwant resume %q carry %+v", id, s.Resume, s.Carry, want.resume, want.carry)
		}
	}
	for _, f := range []string{".claude", ".claude-agentferry", ".claude-agentferry-desktop", ".claude-work"} {
		if !asked[f] {
			t.Errorf("claude-agentferry's carry wasn't asked of %s's own folder: %v", f, asked)
		}
	}
	// on the side of agentferry's gateway, both lines keep the folder
	s := got["agentferry1"]
	ClaudeSide(&s, s.Last)
	if s.Resume != cd+on(".claude-agentferry")+"claude-agentferry --resume agentferry1" || s.Carry[0].Command != cd+on(".claude-agentferry")+"claude --resume agentferry1" {
		t.Errorf("agentferry's side: resume %q carry %+v", s.Resume, s.Carry)
	}

	// Claude Code set to a folder of its own: ~/.claude is named, and that
	// folder by its whole path, quoted
	own := filepath.Join(home, "it's claude")
	t.Setenv("CLAUDE_CONFIG_DIR", own)
	writeLines(t, filepath.Join(own, "projects", "-work-app", "set1.jsonl"), user("set1"))
	Reset()
	got = rows()
	quoted := "CLAUDE_CONFIG_DIR='" + strings.ReplaceAll(own, "'", `'\''`) + "' "
	if runtime.GOOS == "windows" {
		quoted = "$env:CLAUDE_CONFIG_DIR='" + strings.ReplaceAll(own, "'", "''") + "'; "
	}
	if r := got["set1"].Resume; r != cd+quoted+"claude --resume set1" {
		t.Errorf("a session of the folder set: %q", r)
	}
	if r := got["own1"].Resume; r != cd+on(".claude")+"claude --resume own1" {
		t.Errorf("~/.claude's session with another folder set: %q", r)
	}
}
