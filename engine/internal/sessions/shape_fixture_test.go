package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

// A shape is one listed agent's own empty store file and a broken one.
// The empty file is the agent's format with nothing said. The broken file
// is that same kind of file, cut off. Generic jsonl in a temp folder is
// not a shape.
type agentShape struct {
	root   func() string
	empty  string
	broken string
	body   string // empty file body; broken is always a cut-off "{"
}

func TestEachAgentHasAShapeFixture(t *testing.T) {
	setup(t)
	home := os.Getenv("HOME")
	id := "aaaaaaaa-bbbb-4ccc-8ddd-0000000000e1"
	bid := "aaaaaaaa-bbbb-4ccc-8ddd-0000000000b1"
	emptyClaude := `{"type":"system","subtype":"init","timestamp":"2026-01-02T00:00:00.000Z","uuid":"u-empty","sessionId":"` + id + `"}` + "\n"
	shapes := []agentShape{
		{func() string { return os.Getenv("CLAUDE_CONFIG_DIR") }, "projects/-empty/" + id + ".jsonl", "projects/-empty/" + bid + ".jsonl", emptyClaude},
		{func() string { return os.Getenv("CODEX_HOME") }, "sessions/2026/01/02/rollout-2026-01-02T00-00-00-" + id + ".jsonl", "sessions/2026/01/02/rollout-2026-01-02T00-00-01-" + bid + ".jsonl", ""},
		{func() string { return os.Getenv("PI_CODING_AGENT_DIR") }, "sessions/--empty--/2026-01-02T00-00-00-000Z_" + id + ".jsonl", "sessions/--empty--/2026-01-02T00-00-01-000Z_" + bid + ".jsonl", "{\"type\":\"session\"}\n"},
		{func() string { return filepath.Join(home, ".omp", "agent") }, "sessions/--empty--/2026-01-02T00-00-00-000Z_" + id + ".jsonl", "sessions/--empty--/2026-01-02T00-00-01-000Z_" + bid + ".jsonl", "{\"type\":\"session\"}\n"},
		{func() string { return filepath.Join(home, ".factory") }, "sessions/" + id + ".jsonl", "sessions/" + bid + ".jsonl", `{"type":"session_start","id":"` + id + `","cwd":"","title":""}` + "\n"},
		{func() string { return filepath.Join(home, ".cline", "data", "sessions") }, id + "/" + id + ".messages.json", bid + "/" + bid + ".messages.json", "[]"},
		{func() string { return filepath.Join(home, ".qoder") }, "projects/-empty/" + id + ".jsonl", "projects/-empty/" + bid + ".jsonl", emptyClaude},
		{func() string { return filepath.Join(home, ".qoder-cn") }, "projects/-empty/" + id + ".jsonl", "projects/-empty/" + bid + ".jsonl", emptyClaude},
		{func() string { return filepath.Join(home, ".workbuddy") }, "projects/-empty/" + id + ".jsonl", "projects/-empty/" + bid + ".jsonl", emptyClaude},
		{func() string { return filepath.Join(home, ".workbuddy-ai") }, "projects/-empty/" + id + ".jsonl", "projects/-empty/" + bid + ".jsonl", emptyClaude},
		{func() string { return filepath.Join(home, ".codebuddy") }, "projects/-empty/" + id + ".jsonl", "projects/-empty/" + bid + ".jsonl", emptyClaude},
		{func() string { return filepath.Join(home, ".grok") }, "sessions/-empty/" + id + "/updates.jsonl", "sessions/-empty/" + bid + "/updates.jsonl", ""},
		{func() string { return filepath.Join(home, ".dsh") }, "sessions/bucket/" + id + "/session.jsonl", "sessions/bucket/" + bid + "/session.jsonl", `{"type":"session","id":"` + id + `"}` + "\n"},
		{func() string { return filepath.Join(home, ".kimi-code", "sessions") }, "empty_000/" + id + "/agents/main/wire.jsonl", "broken_000/" + bid + "/agents/main/wire.jsonl", ""},
		{func() string { return filepath.Join(home, ".gemini", "antigravity-cli") }, "brain/" + id + "/.system_generated/logs/transcript_full.jsonl", "brain/" + bid + "/.system_generated/logs/transcript_full.jsonl", ""},
		{func() string { return filepath.Join(home, "liveagent") }, "sessions/proj/" + id + "/session.jsonl", "sessions/proj/" + bid + "/session.jsonl", ""},
	}
	t.Setenv("LIVEAGENT_HOME", filepath.Join(home, "liveagent"))
	t.Setenv("KIMI_CODE_HOME", filepath.Join(home, ".kimi-code"))
	for _, s := range shapes {
		root := s.root()
		writeShape(t, filepath.Join(root, s.empty), s.body)
		writeShape(t, filepath.Join(root, s.broken), "{")
	}
	// Agents whose store is a database or a folder the reader names itself.
	// The empty file is a store with one session and nothing said, or the
	// fixture's empty session. The broken file is that format cut off.
	ocRoot := filepath.Join(os.Getenv("XDG_DATA_HOME"), "opencode", "storage")
	writeShape(t, filepath.Join(ocRoot, "session", "aa", "ses_emptyaaaaaaaaaaaa.json"), `{"id":"ses_emptyaaaaaaaaaaaa","directory":"","title":"","time":{"created":1,"updated":1}}`)
	writeShape(t, filepath.Join(ocRoot, "session", "aa", "ses_brokenbbbbbbbbbbbb.json"), "{")
	hermesFixture(t, os.Getenv("HERMES_HOME"), "", "hermes-empty", false)
	writeShape(t, filepath.Join(os.Getenv("HERMES_HOME"), "state-broken.db"), "{")
	almaFixture(t)
	ombFixture(t, filepath.Join(home, ".openmausbot"))
	writeShape(t, filepath.Join(home, ".openmausbot", "messages-broken.db"), "{")
	catpawFixture(t)
	dimFixture(t, "WAL")
	t.Setenv("CURSOR_CONFIG_DIR", filepath.Join(home, ".cursor"))
	makeCursorChats(t, filepath.Join(home, ".cursor"))
	writeShape(t, filepath.Join(home, ".cursor", "chats", "broken", "bbbbbbbb-bbbb-4ccc-8ddd-eeeeeeeeeeee", "store.db"), "{")
	devin := filepath.Join(os.Getenv("XDG_DATA_HOME"), "devin")
	t.Setenv("DEVIN_SESSIONS_DIR", devin)
	writeShape(t, filepath.Join(devin, "cli", "sessions", "empty-devin", "log.jsonl"), "")
	writeShape(t, filepath.Join(devin, "cli", "sessions", "broken-devin", "log.jsonl"), "{")
	mm := filepath.Join(home, ".minimax-data")
	t.Setenv("MINIMAX_DATA_DIR", mm)
	writeShape(t, filepath.Join(mm, "v2", "sessions", "2026", "01", "02", "00-00-00-000-session_"+id, "messages.jsonl"), "")
	writeShape(t, filepath.Join(mm, "v2", "sessions", "2026", "01", "02", "00-00-01-000-session_"+bid, "messages.jsonl"), "{")
	zpath := filepath.Join(home, ".zcode", "cli", "db", "db.sqlite")
	if err := os.MkdirAll(filepath.Dir(zpath), 0o755); err != nil {
		t.Fatal(err)
	}
	zdb := ocMakeEmpty(t, zpath, "title_source text")
	if _, err := zdb.Exec("INSERT INTO session (id, project_id, parent_id, slug, directory, title, title_source, version, time_created, time_updated) VALUES ('ses_empty', 'p', NULL, 's', '', '', 'default', '0', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	zdb.Close()
	crew := filepath.Join(home, ".kiro", "crew", "sessions")
	writeShape(t, filepath.Join(crew, "crew-empty.jsonl"), crewMeta)
	writeShape(t, filepath.Join(crew, "crew-broken.jsonl"), "{")
	Reset()
	h := ScanHealth()
	got := map[string]AgentHealth{}
	for _, a := range h.Agents {
		got[a.Agent] = a
	}
	for _, agent := range listedAgents(t) {
		a, ok := got[agent]
		if !ok {
			t.Errorf("%s: the scan did not see its store", agent)
			continue
		}
		if a.Empty+a.Failed+a.Unrecognized+a.Files == 0 {
			t.Errorf("%s: empty and broken files were not part of the scan (%+v)", agent, a)
		}
	}
}

func writeShape(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
