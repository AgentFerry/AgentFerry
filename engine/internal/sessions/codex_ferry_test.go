package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// codexFerryHome makes a clean Codex folder with the app's own catalog and
// state schemas, the shape of Codex 26.1023's migrations, and one carried
// rollout under it. Nothing here is a database agentferry invented.
func codexFerryHome(t *testing.T, id string) (home, rollout string) {
	t.Helper()
	home = t.TempDir()
	codex := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codex)
	for _, d := range []string{filepath.Join(codex, "sqlite"), filepath.Join(codex, "sessions", "2026", "12", "14")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rollout = filepath.Join(codex, "sessions", "2026", "12", "14", "rollout-2026-12-14T10-00-00-"+id+".jsonl")
	if err := os.WriteFile(rollout, []byte(`{"type":"session_meta","payload":{"id":"`+id+`","cwd":"/work/app"}}`+"\n"), 0o644); err != nil {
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
	return home, rollout
}

// A carried rollout is put into both of Codex's own lists, with the values
// those lists really read: seconds as REAL in the catalog, seconds as
// INTEGER in the state database, the cwd and the title the app shows.
func TestCodexFerryThreadListsANativeSession(t *testing.T) {
	id := "01a183bb-6c1e-7a52-9f0e-2b7d5c3e8a41"
	home, rollout := codexFerryHome(t, id)
	codex := filepath.Join(home, ".codex")
	when := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	got, err := CodexFerryThread(codex, id, rollout, "/work/app", "Ferry me", when)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Catalog) != 1 || len(got.State) != 1 {
		t.Fatalf("native rows %+v", got)
	}
	catalog, state, err := CodexListsThread(codex, id)
	if err != nil || !catalog || !state {
		t.Fatalf("native lists %v %v %v", catalog, state, err)
	}
	db := cxOpenDB(t, filepath.Join(codex, "sqlite", "codex.db"))
	var title string
	var created float64
	if err := db.QueryRow(`SELECT display_title, source_created_at FROM local_thread_catalog WHERE host_id = 'local' AND thread_id = ?`, id).Scan(&title, &created); err != nil {
		t.Fatal(err)
	}
	if title != "Ferry me" || created != float64(when.Unix()) {
		t.Fatalf("catalog %q %v", title, created)
	}
	if n := cxRevision(t, db); n != 8 {
		t.Fatalf("catalog_revision %d, want 8", n)
	}
	st := cxOpenDB(t, filepath.Join(codex, "state_5.sqlite"))
	var path, cwd string
	var at int64
	if err := st.QueryRow(`SELECT rollout_path, cwd, created_at FROM threads WHERE id = ?`, id).Scan(&path, &cwd, &at); err != nil {
		t.Fatal(err)
	}
	if path != rollout || cwd != "/work/app" || at != when.Unix() {
		t.Fatalf("state row %q %q %d", path, cwd, at)
	}
	// Undo takes only the rows this ferry wrote out of both lists.
	for _, rows := range [][]CodexCatalogRow{got.Catalog, got.State} {
		if err := CodexDropFerryThread(rows); err != nil {
			t.Fatal(err)
		}
	}
	catalog, state, err = CodexListsThread(codex, id)
	if err != nil || catalog || state {
		t.Fatalf("after undo %v %v %v", catalog, state, err)
	}
}

// A Codex that has no catalog or state database keeps the CLI's rollout
// and the config.toml list; nothing is invented or claimed as a native row.
func TestCodexFerryThreadWithoutAnAppLeavesItAlone(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codex)
	if err := os.MkdirAll(filepath.Join(codex, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	rollout := filepath.Join(codex, "sessions", "rollout.jsonl")
	if err := os.WriteFile(rollout, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := CodexFerryThread(codex, "thread-1", rollout, "/work/app", "Title", time.Now())
	if err != nil || len(got.Catalog) != 0 || len(got.State) != 0 {
		t.Fatalf("a Codex CLI must not get invented databases: %+v %v", got, err)
	}
	if catalogs, states := CodexNativeLists(); len(catalogs) != 0 || len(states) != 0 {
		t.Fatalf("native lists %v %v", catalogs, states)
	}
}

// Another version of the app, whose tables agentferry does not know, is
// left alone rather than guessed at.
func TestCodexFerryThreadLeavesAnUnknownSchema(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codex)
	if err := os.MkdirAll(filepath.Join(codex, "sqlite"), 0o755); err != nil {
		t.Fatal(err)
	}
	rollout := filepath.Join(codex, "rollout.jsonl")
	if err := os.WriteFile(rollout, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	db := cxOpenDB(t, filepath.Join(codex, "sqlite", "codex.db"))
	if _, err := db.Exec(`CREATE TABLE local_thread_catalog (host_id TEXT, thread_id TEXT)`); err != nil {
		t.Fatal(err)
	}
	got, err := CodexFerryThread(codex, "thread-1", rollout, "/work/app", "Title", time.Now())
	if err != nil || len(got.Catalog) != 0 {
		t.Fatalf("unknown schema %+v %v", got, err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM local_thread_catalog`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("wrote into an unknown schema: %d %v", n, err)
	}
}
