package sessions

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNativeIDIsTheFileID checks every listed agent against a fixture of
// that agent's own store. The id on the session must be the id stored in
// the agent's file, not a hash of the path and not merely a non-empty label.
func TestNativeIDIsTheFileID(t *testing.T) {
	home := setupAgents(t)
	parent := filepath.Dir(filepath.Dir(home))
	copyTree(t, "testdata/opencode", filepath.Join(os.Getenv("XDG_DATA_HOME"), "opencode"))
	copyTree(t, "testdata/pi", os.Getenv("PI_CODING_AGENT_DIR"))
	copyTree(t, "testdata/workbuddy", filepath.Join(home, ".workbuddy-ai"))
	copyTree(t, "testdata/agy-sessions", filepath.Join(home, ".gemini", "antigravity-cli"))
	kimiSessionsIn(t, filepath.Join(home, ".kimi-code"))
	putDroid(t, home)
	ombFixture(t, filepath.Join(home, ".openmausbot"))
	hermesFixture(t, os.Getenv("HERMES_HOME"), "", "hermes-native-1", true)
	almaFixture(t)
	dimFixture(t, "WAL")
	catpawFixture(t)
	cur := filepath.Join(home, ".cursor")
	t.Setenv("CURSOR_CONFIG_DIR", cur)
	makeCursorChats(t, cur)
	la := filepath.Join(home, "liveagent")
	t.Setenv("LIVEAGENT_HOME", la)
	putLiveAgent(t, la, "proj/abc123", laParser...)
	devinDir := filepath.Join(parent, "devin")
	t.Setenv("DEVIN_SESSIONS_DIR", devinDir)
	cli := filepath.Join(devinDir, "cli")
	copyTree(t, "testdata/devin/cli/sessions", filepath.Join(cli, "sessions"))
	q, err := os.ReadFile("testdata/devin/cli/sessions.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(cli, "sessions.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(q)); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	mm := filepath.Join(parent, "minimax-data")
	t.Setenv("MINIMAX_DATA_DIR", mm)
	copyTree(t, "testdata/minimax-compacted", mm)
	crew := filepath.Join(home, ".kiro", "crew", "sessions")
	writeLines(t, filepath.Join(crew, "native-crew.jsonl"), crewMeta,
		`{"role":"user","content":"native id","ts":"2026-12-01T08:00:01+08:00","meta":{"human":true}}`)
	Reset()

	seen := map[string]Session{}
	for _, s := range List(All) {
		if _, ok := seen[s.Agent]; ok || s.ID == "" {
			continue
		}
		seen[s.Agent] = s
	}
	for _, agent := range listedAgents(t) {
		s, ok := seen[agent]
		if !ok {
			t.Errorf("%s: no session was listed from its own fixture", agent)
			continue
		}
		id := s.ID
		if agent == "hermes" {
			// Hermes prefixes a store hash so two profiles cannot collide.
			// The id after that prefix is the row in state.db.
			file := s.Path
			if i := strings.Index(file, "#"); i >= 0 {
				file = file[:i]
			}
			id = strings.TrimPrefix(s.ID, hermesStoreID(file)+"-")
			if id == s.ID {
				t.Errorf("hermes id %q has no store prefix before the file's id", s.ID)
			}
		}
		if !fileStoresID(s.Path, id) {
			t.Errorf("%s id %q is not stored in %s", agent, id, s.Path)
		}
		sum := sha256.Sum256([]byte(s.Path))
		if s.ID == hex.EncodeToString(sum[:]) || s.ID == hex.EncodeToString(sum[:8]) {
			t.Errorf("%s id is a hash of the path", agent)
		}
	}
}

// fileStoresID says the agent's file holds id. A database session's path
// may be "file.db#id"; the id is then the row's, so it has to be in the file.
func fileStoresID(path, id string) bool {
	file := path
	if i := strings.Index(file, "#"); i >= 0 {
		file = file[:i]
	}
	for _, p := range []string{file, file + "-wal"} {
		b, err := os.ReadFile(p)
		if err == nil && bytes.Contains(b, []byte(id)) {
			return true
		}
	}
	// Kiro Crew names a session by its file: <id>.jsonl, and keeps no
	// separate id inside the transcript.
	if base := filepath.Base(file); strings.TrimSuffix(base, ".jsonl") == id {
		return true
	}
	// Some agents name the session by a folder (agy's brain/<id>, Kimi's
	// session directory, Cursor's chat folder) and also keep that id inside
	// the file when the format has a column for it. MiniMax Code encodes the
	// id in its session folder's name.
	for p := file; p != "/" && p != "."; p = filepath.Dir(p) {
		base := filepath.Base(p)
		if base == id {
			return true
		}
		if _, enc, ok := strings.Cut(base, "-session_"); ok {
			for _, e := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
				if b, err := e.DecodeString(enc); err == nil && string(b) == id {
					return true
				}
			}
		}
	}
	return false
}
