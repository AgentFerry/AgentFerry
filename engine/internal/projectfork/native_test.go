package projectfork

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/desktopdir"
	"github.com/agentferry/agentferry/engine/internal/sessions"
	_ "github.com/agentferry/agentferry/engine/internal/sqlitedb"
)

// nativeCodexHome puts the Codex app's real catalog and state schemas under
// a clean HOME, as the app's migrations make them, with no threads yet.
func nativeCodexHome(t *testing.T, home string) string {
	t.Helper()
	codex := filepath.Join(home, ".codex")
	for _, d := range []string{filepath.Join(codex, "sqlite"), filepath.Join(codex, "sessions", "2026", "12", "14")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, file := range map[string]string{
		filepath.Join(codex, "sqlite", "codex.db"): filepath.Join("..", "sessions", "testdata", "codex-app", "catalog.sql"),
		filepath.Join(codex, "state_5.sqlite"):     filepath.Join("..", "sessions", "testdata", "codex-app", "state_5.sql"),
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(b)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		db.Close()
	}
	db, err := sql.Open("sqlite", filepath.Join(codex, "sqlite", "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO local_thread_catalog_hosts VALUES ('local', 'local')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO local_thread_catalog_metadata VALUES (1, 7)`); err != nil {
		t.Fatal(err)
	}
	return codex
}

// The three agents' ferries are checked against the lists their own UIs
// draw from. A ferry that only wrote files it then read back itself must
// not say "confirmed" when Codex's catalog is present but empty.
func TestNativeVisibilityReadsTheTargetAgentLists(t *testing.T) {
	// seedDesktopAccount puts Desktop's signed-in account under the
	// Linux layout; the readers look up its data folders for the OS
	// they run on, so hold that switch for this test's cases.
	old := desktopdir.OS
	desktopdir.OS = "linux"
	t.Cleanup(func() { desktopdir.OS = old })
	cases := []struct {
		name, from, to string
		seed           func(*testing.T, string)
		want           string
	}{
		{name: "claude-to-codex", from: "claude", to: "codex", seed: func(t *testing.T, h string) { nativeCodexHome(t, h) }, want: nativePartial},
		{name: "codex-to-claude", from: "codex", to: "claude", want: nativePartial},
		{name: "claude-to-desktop", from: "claude", to: "claude-desktop", seed: func(t *testing.T, h string) { seedDesktopAccount(t, h, "linux") }, want: nativePartial},
		{name: "codex-to-desktop", from: "codex", to: "claude-desktop", seed: func(t *testing.T, h string) { seedDesktopAccount(t, h, "linux") }, want: nativePartial},
		{name: "desktop-to-codex", from: "claude-desktop", to: "codex", seed: func(t *testing.T, h string) { nativeCodexHome(t, h) }, want: nativePartial},
		{name: "desktop-to-claude", from: "claude-desktop", to: "claude", want: nativePartial},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := emptyHome(t)
			if c.seed != nil {
				c.seed(t, home)
			}
			dir := filepath.Join(t.TempDir(), "Work App")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n\nUse pnpm.\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
			req := Request{
				Dir: dir, From: c.from, To: c.to, Home: home, Project: true, Full: true,
				Sessions: []FerrySession{{Agent: c.from, ID: "s-1", Title: "A talk", At: when}},
			}
			got, err := Apply(req, func(rel Relay) (Session, error) {
				return Session{Agent: c.to, ID: "new-" + rel.ID, Original: rel.Last}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Official == nil || got.Tally.Written != 1 {
				t.Fatalf("ferry %+v, official %+v", got.Tally, got.Official)
			}
			read, err := nativeVisible(home, c.to, dir, carriedIDs(got.Sessions))
			if err != nil {
				t.Fatal(err)
			}
			if read.verdict != c.want {
				t.Fatalf("native verdict %q, want %q: %v", read.verdict, c.want, read.notes)
			}
			if got.Official.Native != c.want && c.to != "claude-desktop" {
				t.Fatalf("the ferry's official said %q, the independent read said %q", got.Official.Native, read.verdict)
			}
			if c.want != nativeConfirmed {
				if got.Steps[5].Done || got.Steps[5].Note == "" {
					t.Fatalf("readback step %+v", got.Steps[5])
				}
			}
		})
	}
}

func carriedIDs(ss []Session) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		out = append(out, s.ID)
	}
	return out
}

// A Codex carry's rows are recorded in the manifest, and Undo takes them
// back out of both of the app's lists while leaving their other rows.
func TestCodexFerryNativeRowsAreUndone(t *testing.T) {
	home := emptyHome(t)
	codex := nativeCodexHome(t, home)
	dir := filepath.Join(t.TempDir(), "Work App")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	id := "01a183bb-6c1e-7a52-9f0e-2b7d5c3e8a41"
	rollout := filepath.Join(codex, "sessions", "2026", "12", "14", "rollout-2026-12-14T10-00-00-"+id+".jsonl")
	if err := os.WriteFile(rollout, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	native, err := sessions.CodexFerryThread(codex, id, rollout, dir, "A talk", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rows := append(append([]sessions.CodexCatalogRow{}, native.Catalog...), native.State...)
	if len(rows) != 2 {
		t.Fatalf("native rows %+v", rows)
	}
	req := Request{Dir: dir, From: "claude", To: "codex", Home: home, Project: true, Full: true,
		Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "A talk"}}}
	got, err := Apply(req, func(Relay) (Session, error) {
		return Session{Agent: "codex", ID: id, Path: rollout, Native: rows}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Official == nil || got.Official.Native != nativeConfirmed {
		t.Fatalf("official %+v", got.Official)
	}
	catalog, state, err := sessions.CodexListsThread(codex, id)
	if err != nil || !catalog || !state {
		t.Fatalf("before undo %v %v %v", catalog, state, err)
	}
	if _, err := Undo(dir, ""); err != nil {
		t.Fatal(err)
	}
	catalog, state, err = sessions.CodexListsThread(codex, id)
	if err != nil || catalog || state {
		t.Fatalf("after undo %v %v %v: the app would still list a removed ferry", catalog, state, err)
	}
	var revision int64
	db, err := sql.Open("sqlite", codexReadURL(filepath.Join(codex, "sqlite", "codex.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow(`SELECT catalog_revision FROM local_thread_catalog_metadata WHERE id = 1`).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if revision != 9 {
		t.Fatalf("catalog_revision %d, want 9 after one add and one remove", revision)
	}
}
