package projectfork

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestIncrementalFerryWritesOnlyChangedSessions checks the fingerprint
// dedupe (F-279) and the incremental summary (F-304): an unchanged
// conversation is skipped, a changed one and a new one are written.
func TestIncrementalFerryWritesOnlyChangedSessions(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	req := Request{
		Dir: dir, From: "claude", To: "codex", Home: home, Project: true,
		Sessions: []FerrySession{
			{Agent: "claude", ID: "s-1", Title: "One", At: when, Rev: "rev-a", Messages: 2, LastID: "m-1"},
			{Agent: "claude", ID: "s-2", Title: "Two", At: when.Add(time.Minute), Rev: "rev-b", Messages: 2, LastID: "m-2"},
		},
	}
	var carried []string
	writer := func(rel Relay) (Session, error) {
		carried = append(carried, rel.ID)
		return Session{Agent: "codex", ID: "new-" + rel.ID, Original: rel.Last}, nil
	}
	first, err := Apply(req, writer)
	if err != nil {
		t.Fatal(err)
	}
	if first.Tally.Written != 2 || first.Reconcile == nil || first.Reconcile.Source != 2 {
		t.Fatalf("first %+v reconcile %+v", first.Tally, first.Reconcile)
	}
	if len(first.Sessions) != 2 || first.Sessions[0].OriginLinkID == "" || first.Sessions[0].OriginSessionID != "s-1" || first.Sessions[0].WrittenBy != "agentferry" {
		t.Fatalf("carried origin %+v", first.Sessions)
	}
	// F-307: the target ids are recorded as ferry writes, not source.
	ferried := FerriedIDs(dir, "codex")
	if !ferried["new-s-1"] || !ferried["new-s-2"] {
		t.Fatalf("ferried %+v", ferried)
	}
	// The same summary is skipped whole.
	req.Incremental = true
	carried = nil
	again, err := Apply(req, writer)
	if err != nil || len(carried) != 0 || again.Tally.Written != 0 || again.Tally.Skipped != 2 {
		t.Fatalf("unchanged calls %v tally %+v err %v", carried, again.Tally, err)
	}
	// s-1 unchanged, s-2 changed, s-3 new: only s-2 and s-3 are written.
	req.Sessions = append(req.Sessions, FerrySession{Agent: "claude", ID: "s-3", Title: "Three", At: when.Add(2 * time.Minute), Rev: "rev-c", Messages: 1, LastID: "m-3"})
	req.Sessions[1] = FerrySession{Agent: "claude", ID: "s-2", Title: "Two", At: when.Add(2 * time.Minute), Rev: "rev-b2", Messages: 3, LastID: "m-4"}
	carried = nil
	third, err := Apply(req, writer)
	if err != nil {
		t.Fatal(err)
	}
	if len(carried) != 2 || carried[0] != "s-2" || carried[1] != "s-3" {
		t.Fatalf("changed calls %v", carried)
	}
	if third.Tally.Written != 2 || third.Tally.Skipped != 1 || third.Tally.Failed != 0 {
		t.Fatalf("tally %+v", third.Tally)
	}
	if err := third.Tally.Balanced(); err != nil {
		t.Fatal(err)
	}
	// The new link remembers the changed fingerprint, so a fourth run is
	// up to date again.
	carried = nil
	fourth, err := Apply(req, writer)
	if err != nil || len(carried) != 0 || fourth.Tally.Written != 0 {
		t.Fatalf("fourth calls %v tally %+v err %v", carried, fourth.Tally, err)
	}
}

// TestReconcileNamesEveryUnconfirmedConversation checks that a shortfall
// between what a ferry wrote and what the target lists is named per
// conversation, never rounded away (F-281).
func TestReconcileNamesEveryUnconfirmedConversation(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	got, err := Apply(Request{
		Dir: dir, From: "claude", To: "codex", Home: home, Project: true,
		Sessions: []FerrySession{
			{Agent: "claude", ID: "s-1", Title: "One", At: when},
			{Agent: "claude", ID: "s-2", Title: "Two", At: when.Add(time.Minute)},
		},
	}, func(rel Relay) (Session, error) {
		return Session{Agent: "codex", ID: "new-" + rel.ID}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := got.Reconcile
	if rec == nil || rec.Ok || len(rec.Missing) != 2 || rec.Note == "" {
		t.Fatalf("reconcile %+v", rec)
	}
	// The target's own store has neither conversation in this clean home.
	if rec.Target != 0 || rec.Missing[0] != "s-1" || rec.Missing[1] != "s-2" {
		t.Fatalf("reconcile %+v", rec)
	}
}
