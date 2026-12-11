package projectfork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyAndUnboundLeaveTheSource(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	const original = "# rules\n\nUse pnpm.\n"
	if err := os.WriteFile(src, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	copied, err := Apply(Request{Dir: dir, From: "claude", To: "kimi", Mode: "copy"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if copied.Dir == dir {
		t.Fatal("copy wrote into the source folder")
	}
	got, err := os.ReadFile(src)
	if err != nil || string(got) != original {
		t.Fatalf("source changed: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(copied.Dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	unbound, err := Apply(Request{Dir: dir, From: "claude", To: "kimi", Mode: "unbound", Seed: "A short memory."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if unbound.Dir == dir || unbound.Dir == copied.Dir {
		t.Fatalf("unbound dir %s", unbound.Dir)
	}
	if !strings.Contains(unbound.Dir, "unbound") || !strings.Contains(filepath.Base(unbound.Dir), "from-claude") {
		t.Fatal(unbound.Dir)
	}
	if !strings.Contains(filepath.Base(copied.Dir), "from-claude") {
		t.Fatal(copied.Dir)
	}
	if filepath.Base(dir) != "app" {
		t.Fatal("share name changed")
	}
	again, _ := os.ReadFile(src)
	if string(again) != original {
		t.Fatalf("unbound changed the source: %q", again)
	}
	entries, err := os.ReadDir(unbound.Dir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("unbound folder: %v %v", entries, err)
	}
}
