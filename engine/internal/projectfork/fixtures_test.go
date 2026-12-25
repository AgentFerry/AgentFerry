package projectfork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestProjectFerryHandlesANonASCIIFolder checks a folder whose name is not
// ASCII still writes the target's files, its list entry and its carried
// conversation (F-274).
func TestProjectFerryHandlesANonASCIIFolder(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "项目 测试")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# 规则\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	got, err := Apply(Request{
		Dir: dir, From: "claude", To: "codex", Home: home, Project: true,
		Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "你好", At: when}},
	}, func(rel Relay) (Session, error) {
		return Session{Agent: "codex", ID: "new-" + rel.ID}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Tally.Written != 1 || got.Official == nil || got.Official.Native != nativeConfirmed {
		t.Fatalf("tally %+v official %+v", got.Tally, got.Official)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "AGENTS.md")); err != nil || !strings.Contains(string(b), "# 规则") {
		t.Fatalf("AGENTS.md %q %v", b, err)
	}
	listed, err := ReadOfficial(home, "codex")
	if err != nil || !officialHas(listed, dir) {
		t.Fatalf("list %+v %v", listed, err)
	}
}

// TestProjectFerryRefusesAnOccupiedTargetFile checks that a folder where the
// target instruction path is a directory fails before writing over anything
// (F-274).
func TestProjectFerryRefusesAnOccupiedTargetFile(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(filepath.Join(dir, "AGENTS.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Apply(Request{Dir: dir, From: "claude", To: "codex", Home: home, Project: true}, nil)
	if err == nil {
		t.Fatal("a folder where AGENTS.md is a directory was treated as written")
	}
	if fi, statErr := os.Stat(filepath.Join(dir, "AGENTS.md")); statErr != nil || !fi.IsDir() {
		t.Fatalf("AGENTS.md changed: %v %v", fi, statErr)
	}
	if b, readErr := os.ReadFile(filepath.Join(dir, "CLAUDE.md")); readErr != nil || string(b) != "# rules\n" {
		t.Fatalf("CLAUDE.md changed: %q %v", b, readErr)
	}
}
