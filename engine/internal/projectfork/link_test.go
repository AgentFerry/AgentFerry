package projectfork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIncrementalSkipsAnUnchangedSummary(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	ss := []FerrySession{{Agent: "claude", ID: "s-1", Title: "Rename foo", At: when}}
	req := Request{Dir: dir, From: "claude", To: "kimi", Incremental: true, Sessions: ss}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	again, err := Apply(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if again.Tally.Written != 0 || again.Tally.Skipped != 1 || len(again.Tally.Reasons) == 0 {
		t.Fatalf("%+v", again.Tally)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if string(after) != string(body) {
		t.Fatal("an unchanged summary was written again")
	}
}

func TestBidirectionalConflictWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	ss := []FerrySession{{Agent: "claude", ID: "s-1", Title: "Rename foo", At: when}}
	other := []FerrySession{{Agent: "kimi", ID: "k-1", Title: "There", At: when}}
	req := Request{Dir: dir, From: "claude", To: "kimi", Bidirectional: true, Sessions: ss, Other: other}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(src)
	req.Sessions = []FerrySession{{Agent: "claude", ID: "s-2", Title: "Changed", At: when.Add(time.Hour)}}
	req.Other = []FerrySession{{Agent: "kimi", ID: "k-2", Title: "Also", At: when.Add(time.Hour)}}
	if _, err := Apply(req, nil); err == nil || !strings.Contains(err.Error(), "both sides") {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(src)
	if string(after) != string(before) {
		t.Fatal("a conflict wrote the source")
	}
	left := req
	left.Leave = true
	if _, err := Apply(left, nil); err != nil {
		t.Fatal(err)
	}
	link, ok := readLink(dir)
	if !ok || link.Bidirectional {
		t.Fatalf("left %+v %v", link, ok)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("leaving deleted the source")
	}
}
