package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/memory"
)

func quietStdout(t *testing.T) {
	t.Helper()
	old := os.Stdout
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = devnull
	t.Cleanup(func() {
		os.Stdout = old
		devnull.Close()
	})
}

func TestMemoryCLISavesSearchesAndForgets(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	quietStdout(t)

	if err := memoryCmd([]string{"save", "--text", "Use pnpm workspaces.", "--kind", "rule", "--scope", "global", "--tags", "build,demo", "--json"}); err != nil {
		t.Fatal(err)
	}
	got, _, err := memory.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Text != "Use pnpm workspaces." || got[0].Kind != memory.Rule {
		t.Fatalf("saved %+v", got)
	}
	if !slices.Contains(got[0].Tags, "build") || !slices.Contains(got[0].Tags, "demo") {
		t.Fatalf("tags %v", got[0].Tags)
	}

	if err := memoryCmd([]string{"update", got[0].ID, "--text", "Use pnpm with a lockfile.", "--json"}); err != nil {
		t.Fatal(err)
	}
	updated, err := memory.Get(got[0].ID)
	if err != nil || updated.Text != "Use pnpm with a lockfile." {
		t.Fatalf("updated: %v %v", updated, err)
	}

	if err := memoryCmd([]string{"search", "pnpm", "--json"}); err != nil {
		t.Fatal(err)
	}
	if err := memoryCmd([]string{"forget", got[0].ID, "--json"}); err != nil {
		t.Fatal(err)
	}
	m, err := memory.Get(got[0].ID)
	if err != nil || m.Status != memory.Archived {
		t.Fatalf("forgot: %v %v", m, err)
	}
}

func TestMemoryCLIInProjectScopesToTheFolder(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	quietStdout(t)
	dir := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := memoryCmd([]string{"save", "--text", "This project deploys on Fridays.", "--kind", "preference", "--dir", dir, "--in-project", "--json"}); err != nil {
		t.Fatal(err)
	}
	got, _, err := memory.All()
	if err != nil || len(got) != 1 {
		t.Fatalf("saved %v: %v", got, err)
	}
	if !strings.HasPrefix(got[0].Scope, "project:dir:") {
		t.Fatalf("scope %q isn't the project's", got[0].Scope)
	}
}
