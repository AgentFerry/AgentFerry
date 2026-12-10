package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

// Cowork's folders have been three levels under local-agent-mode-sessions;
// a release that changes that must not hide every session.
func TestCoworkPathsAnyDepth(t *testing.T) {
	root := t.TempDir()
	want := []string{}
	for _, depth := range []int{1, 3, 5} {
		p := root
		for i := 0; i < depth; i++ {
			p = filepath.Join(p, "acct"+string(rune('0'+i)))
		}
		if err := os.MkdirAll(filepath.Join(p, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		want = append(want, filepath.Join(p, ".claude"))
	}
	got := coworkPaths(root, ".claude", 1, 5)
	if len(got) != len(want) {
		t.Fatalf("coworkPaths = %q, want %q", got, want)
	}
	seen := map[string]bool{}
	for _, p := range got {
		if seen[p] {
			t.Fatalf("%q found twice", p)
		}
		seen[p] = true
	}
	for _, p := range want {
		if !seen[p] {
			t.Fatalf("%q missing from %q", p, got)
		}
	}
}

func TestCoworkPathsFindsMetadataAtAnyDepth(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b", "c", "d")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(deep, "local_abc.json")
	if err := os.WriteFile(meta, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := coworkPaths(root, "local_*.json", 1, 5)
	if len(got) != 1 || got[0] != meta {
		t.Fatalf("coworkPaths = %q", got)
	}
	if extra := coworkPaths(root, "local_*.json", 1, 3); len(extra) != 0 {
		t.Fatalf("a depth-limited search found %q", extra)
	}
}
