package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/filememo"
)

// appliedOf is asked for every agent on every drift poll: an unchanged
// applied.json is parsed once, and agentferry's own record is read at once.
func TestAppliedOfParsesAnUnchangedFileOnce(t *testing.T) {
	stashHome(t)
	p := appliedPath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(`{"codex":{"fields":{"model":"agentferry/a"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	os.Chtimes(p, old, old)
	if got := appliedOf("codex").Fields["model"]; got != "agentferry/a" {
		t.Fatalf("model = %q", got)
	}
	release := filememo.Hold()
	defer release()
	appliedOf("codex")
	if n := testing.AllocsPerRun(20, func() { appliedOf("codex") }); n > 2 {
		t.Fatalf("%v allocations for an unchanged file", n)
	}
	record("codex", "model", "agentferry/b")
	if got := appliedOf("codex").Fields["model"]; got != "agentferry/b" {
		t.Fatalf("after record, model = %q", got)
	}
	os.Remove(p)
	filememo.Look(p)
	if got := appliedOf("codex"); got.Fields != nil {
		t.Fatalf("gone file: %+v", got)
	}
}
