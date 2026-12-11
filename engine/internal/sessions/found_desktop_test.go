package sessions

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// Desktop installed and not yet opened has none of its folders (#1482);
// it is still one of the agents the consent asks about, so its sessions
// show the moment there are some.
func TestFoundInstalledDesktop(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Desktop's install test is Windows'")
	}
	setup(t)
	local := filepath.Join(t.TempDir(), "local")
	t.Setenv("LOCALAPPDATA", local)
	if err := os.MkdirAll(filepath.Join(local, "AnthropicClaude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "AnthropicClaude", "claude.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(Found(), "claude-desktop") {
		t.Fatalf("installed Desktop not found among %v", Found())
	}
}
