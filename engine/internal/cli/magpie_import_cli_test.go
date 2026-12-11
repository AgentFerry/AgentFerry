package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/settings"
)

// TestImportMagpieCli checks the command users run, not only the package: a
// folder of Magpie's files goes into AgentFerry's folder, providers merged,
// and a dry run writes nothing.
func TestImportMagpieCli(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	src := filepath.Join(home, "magpie")
	writeFile := func(rel, body string) {
		t.Helper()
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("providers.json", `[{"id":"p1","name":"Magpie's provider"}]`)
	writeFile("memory/m1.md", "a memory")
	writeFile("settings.json", `{"theme":"dark"}`)

	dst := settings.Dir()
	if err := magpieImportCmd([]string{"--from", src, "--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "providers.json")); !os.IsNotExist(err) {
		t.Fatal("a dry run wrote providers.json")
	}

	if err := magpieImportCmd([]string{"--from", src, "-y"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dst, "providers.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Magpie's provider") {
		t.Fatalf("providers.json = %s", b)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "memory", "m1.md")); err != nil || string(b) != "a memory" {
		t.Fatalf("memory = %q, %v", b, err)
	}

	// a second run adds nothing and changes no file
	before, _ := os.ReadFile(filepath.Join(dst, "providers.json"))
	if err := magpieImportCmd([]string{"--from", src, "-y"}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dst, "providers.json"))
	if string(before) != string(after) {
		t.Fatal("a second import changed providers.json")
	}
}
