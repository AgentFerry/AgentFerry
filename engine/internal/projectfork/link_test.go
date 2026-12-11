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
	if _, err := Apply(req, nil); err != nil {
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

func TestForkKeepsBothSides(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	ss := []FerrySession{{Agent: "claude", ID: "s-1", Title: "One", At: when}}
	other := []FerrySession{{Agent: "kimi", ID: "s-1", Title: "One", At: when}}
	req := Request{Dir: dir, From: "claude", To: "kimi", Bidirectional: true, Sessions: ss, Other: other}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	req.Sessions = []FerrySession{{Agent: "claude", ID: "s-1", Title: "From Claude", At: when.Add(time.Hour)}}
	req.Other = []FerrySession{{Agent: "kimi", ID: "s-1", Title: "From Kimi", At: when.Add(2 * time.Hour)}}
	if _, err := Apply(req, nil); err == nil || !strings.Contains(err.Error(), "fork") {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if string(after) != string(before) {
		t.Fatal("a fork overwrote the source")
	}
	link, ok := readLink(dir)
	if !ok || len(link.Forks) != 1 || link.Forks[0] != "s-1" || SessionArrow(dir, "s-1") != "fork" {
		t.Fatalf("fork arrow %+v %v", link, ok)
	}
}

func TestMetadataLastWriteWinsKeepsTheOtherTitle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	ss := []FerrySession{{Agent: "claude", ID: "s-1", Title: "One", At: when, Rev: "body"}}
	other := []FerrySession{{Agent: "kimi", ID: "s-1", Title: "One", At: when, Rev: "body"}}
	req := Request{Dir: dir, From: "claude", To: "kimi", Bidirectional: true, Sessions: ss, Other: other}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(src)
	req.Sessions = []FerrySession{{Agent: "claude", ID: "s-1", Title: "Earlier", At: when.Add(time.Hour), Rev: "body"}}
	req.Other = []FerrySession{{Agent: "kimi", ID: "s-1", Title: "Later", At: when.Add(2 * time.Hour), Rev: "body"}}
	got, err := Apply(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tally.Reasons) == 0 || !strings.Contains(got.Tally.Reasons[0], "last-write-wins") {
		t.Fatalf("%+v", got.Tally)
	}
	after, _ := os.ReadFile(src)
	if string(after) != string(before) {
		t.Fatal("a title change rewrote the source")
	}
	link, ok := readLink(dir)
	if !ok || len(link.Meta) != 1 || link.Meta[0].Title != "Later" || link.Meta[0].Other != "Earlier" {
		t.Fatalf("%+v", link.Meta)
	}
}

func TestDeleteWhileTheOtherEditsWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	ss := []FerrySession{{Agent: "claude", ID: "s-1", Title: "One", At: when}}
	other := []FerrySession{{Agent: "kimi", ID: "s-1", Title: "One", At: when}}
	req := Request{Dir: dir, From: "claude", To: "kimi", Bidirectional: true, Sessions: ss, Other: other}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	req.Sessions = nil
	req.Other = []FerrySession{{Agent: "kimi", ID: "s-1", Title: "Kept editing", At: when.Add(time.Hour)}}
	if _, err := Apply(req, nil); err == nil || !strings.Contains(err.Error(), "delete-edit") {
		t.Fatal(err)
	}
}

func TestAnotherAgentInTheFolderIsNamed(t *testing.T) {
	dir := t.TempDir()
	p, err := Plan(Request{Dir: dir, From: "claude", To: "kimi", Sessions: []FerrySession{{Agent: "cursor", ID: "c-1", Title: "There"}}})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, it := range p.Items {
		if strings.Contains(it.Note, "cursor") && strings.Contains(it.Note, "not overwritten") {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", p.Items)
	}
}
