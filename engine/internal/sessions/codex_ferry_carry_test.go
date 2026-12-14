package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A real carry into Codex, from a Claude Code fixture, lands in the app's
// own catalog and state database: the app would list it without anyone
// opening the rollout first. This is the check the old code's comment
// ("Codex adds the thread to its state database itself when it opens it")
// left out.
func TestCarryIntoCodexListsItInTheApp(t *testing.T) {
	_, codexSrc := carrySetup(t)
	codex := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(codexSrc)))))
	if err := os.MkdirAll(filepath.Join(codex, "sqlite"), 0o755); err != nil {
		t.Fatal(err)
	}
	catalog := cxOpenDB(t, filepath.Join(codex, "sqlite", "codex.db"))
	cxExecFile(t, catalog, "catalog.sql")
	if _, err := catalog.Exec(`INSERT INTO local_thread_catalog_hosts VALUES ('local', 'local')`); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Exec(`INSERT INTO local_thread_catalog_metadata VALUES (1, 7)`); err != nil {
		t.Fatal(err)
	}
	state := cxOpenDB(t, filepath.Join(codex, "state_5.sqlite"))
	cxExecFile(t, state, "state_5.sql")
	// cxMakeState's own rows are not needed: the app's databases are empty
	// before this carry, so any row is this carry's.
	s, ok := Find("claude", carryClaude)
	if !ok {
		t.Fatal("the Claude Code fixture's session was not listed")
	}
	r, err := CarryOver(s, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if r.Native == nil || len(r.Native.Catalog) != 1 || len(r.Native.State) != 1 {
		t.Fatalf("carry %+v", r)
	}
	inCatalog, inState, err := CodexListsThread(codex, r.ID)
	if err != nil || !inCatalog || !inState {
		t.Fatalf("Codex's own lists: catalog %v state %v err %v", inCatalog, inState, err)
	}
	var title, cwd string
	if err := catalog.QueryRow(`SELECT display_title, cwd FROM local_thread_catalog WHERE thread_id = ?`, r.ID).Scan(&title, &cwd); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(title, "From Claude Code:") || cwd != s.Cwd {
		t.Fatalf("catalog row %q %q", title, cwd)
	}
	var rollout, stateCwd string
	if err := state.QueryRow(`SELECT rollout_path, cwd FROM threads WHERE id = ?`, r.ID).Scan(&rollout, &stateCwd); err != nil {
		t.Fatal(err)
	}
	if rollout != r.Path || stateCwd != s.Cwd {
		t.Fatalf("state row %q %q, want %q %q", rollout, stateCwd, r.Path, s.Cwd)
	}
	if n := cxRevision(t, catalog); n != 8 {
		t.Fatalf("catalog_revision %d, want 8", n)
	}
}
