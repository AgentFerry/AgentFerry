package projectfork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func emptyHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(h, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(h, ".codex"))
	t.Setenv("QWEN_HOME", filepath.Join(h, ".qwen"))
	return h
}

func TestOfficialListIsReadBack(t *testing.T) {
	home := emptyHome(t)
	for _, agent := range []string{"claude", "gemini", "codex", "qwen"} {
		t.Run(agent, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "CLAUDE.md")
			if err := os.WriteFile(src, []byte("# rules\n\nUse pnpm.\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if agent == "codex" {
				if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("model = \"keep\"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
			req := Request{
				Dir: dir, From: "opencode", To: agent, Home: home,
				Sessions: []FerrySession{
					{Agent: "claude", ID: "s-1", Title: "Rename foo", At: when},
					{Agent: "claude", ID: "s-2", Title: "Run tests", At: when.Add(time.Minute)},
				},
			}
			got, err := Apply(req, func(Relay) (Session, error) {
				t.Fatal("default delivery must not copy sessions")
				return Session{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(src); err != nil {
				t.Fatal("the source instructions were removed")
			}
			if got.Delivery != "L1+L2+L4" {
				t.Fatalf("delivery %q", got.Delivery)
			}
			if err := got.Tally.Balanced(); err != nil {
				t.Fatal(err)
			}
			if got.Tally.Source != 2 || got.Tally.Written != 0 || got.Tally.Skipped != 2 || got.Tally.Failed != 0 || len(got.Tally.Reasons) == 0 {
				t.Fatalf("tally %+v", got.Tally)
			}
			if len(got.Steps) != 6 || !got.Steps[5].Done {
				t.Fatalf("steps %+v", got.Steps)
			}
			listed, err := ReadOfficial(home, agent)
			if err != nil {
				t.Fatal(err)
			}
			if !officialHas(listed, dir) {
				t.Fatalf("official list = %+v, want %s", listed, dir)
			}
			names := []string{"QWEN.md", "AGENTS.md", "GEMINI.md", "CLAUDE.md"}
			var body []byte
			for _, n := range names {
				b, err := os.ReadFile(filepath.Join(dir, n))
				if err == nil {
					body = b
					break
				}
			}
			if !Marked(string(body)) || !strings.Contains(string(body), "Use pnpm.") || !strings.Contains(string(body), "Recall stays read-only") {
				t.Fatalf("target file %q", body)
			}
			listPath, _ := officialPath(home, agent)
			lb, _ := os.ReadFile(listPath)
			if !Marked(string(lb)) {
				t.Fatalf("list %s", lb)
			}
			if agent == "codex" && !strings.Contains(string(lb), "model = \"keep\"") {
				t.Fatalf("codex config lost its own key: %s", lb)
			}
			if _, err := Undo(dir, ""); err != nil {
				t.Fatal(err)
			}
			after, err := ReadOfficial(home, agent)
			if err != nil {
				t.Fatal(err)
			}
			if officialHas(after, dir) {
				t.Fatalf("undo left %s in the official list", dir)
			}
		})
	}
}

func TestFullImportResumesAndKeepsTheSource(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	req := Request{
		Dir: dir, From: "claude", To: "gemini", Home: home, Full: true,
		Sessions: []FerrySession{
			{Agent: "claude", ID: "s-1", Title: "Rename foo", At: when},
			{Agent: "claude", ID: "s-2", Title: "Run tests", At: when.Add(time.Minute)},
		},
	}
	calls := 0
	write := func(s Relay) (Session, error) {
		calls++
		p := filepath.Join(dir, s.ID+".txt")
		if err := os.WriteFile(p, []byte(s.Title+"\n"+s.Last.UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
			return Session{}, err
		}
		return Session{Agent: "gemini", ID: s.ID, Path: p, Original: s.Last}, nil
	}
	got, err := Apply(req, write)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || got.Tally.Written != 2 || got.Delivery != "full" {
		t.Fatalf("calls %d tally %+v delivery %s", calls, got.Tally, got.Delivery)
	}
	if !got.Sessions[0].Original.Equal(when) || got.Sessions[0].Imported.Year() < 2024 {
		t.Fatalf("times %+v", got.Sessions[0])
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("full import removed the source")
	}
	again, err := Apply(req, write)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || again.Tally.Written != 0 || again.Tally.Skipped != 2 {
		t.Fatalf("resume calls %d tally %+v", calls, again.Tally)
	}
	if err := again.Tally.Balanced(); err != nil {
		t.Fatal(err)
	}
}

func TestProjectFerryRefusesAnAgentWithoutAList(t *testing.T) {
	home := emptyHome(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Apply(Request{Dir: dir, From: "claude", To: "kimi", Home: home}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Official != nil || got.Steps[2].Done || got.Steps[2].Note == "" {
		t.Fatalf("steps %+v official %+v", got.Steps, got.Official)
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini", "projects.json")); !os.IsNotExist(err) {
		t.Fatal("a list was written for an agent that has none")
	}
}
