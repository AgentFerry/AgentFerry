package sessions

// A conversation taken from a server (an archive's parts) written into an
// agent's own store, here as Claude Code keeps it.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCarryArchive(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a session file")
	}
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
	parts := []Part{
		{Role: "user", Kind: "text", Text: "hello from the archive"},
		{Role: "assistant", Kind: "text", Text: "and hello back"},
		{Role: "assistant", Kind: "tool_use", Name: "read", Text: `{"path":"notes.md"}`},
		{Role: "tool", Kind: "tool_result", Text: "the notes"},
	}
	got, err := CarryArchive("claude", parts, cwd, "carried over", "claude")
	if err != nil {
		t.Fatalf("carry archive: %v", err)
	}
	if got.ID == "" || got.Path == "" || got.Command == "" {
		t.Fatalf("carry result = %+v", got)
	}
	b, err := os.ReadFile(got.Path)
	if err != nil {
		t.Fatalf("the new session isn't where it said: %v", err)
	}
	for _, want := range []string{"hello from the archive", "and hello back", got.ID} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("the new session doesn't hold %q: %s", want, b)
		}
	}
	// the carried conversation is listed back as a session of the agent
	list := List(All)
	found := false
	for _, s := range list {
		if s.ID == got.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the new session isn't in the listing: %+v", list)
	}
	if _, err := CarryArchive("claude", nil, cwd, "", "claude"); err == nil {
		t.Fatal("an empty conversation was carried")
	}
	if _, err := CarryArchive("claude", parts, "", "", "claude"); err == nil {
		t.Fatal("a conversation with no folder was carried")
	}
}
