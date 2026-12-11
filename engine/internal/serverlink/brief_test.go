package serverlink

import (
	"testing"
	"time"

	arch "github.com/agentferry/agentferry/engine/internal/archive"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

func TestPushBriefUsesTheSyncTuple(t *testing.T) {
	when := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	f := found{
		hash: "abc", key: "claude:1",
		s: sessions.Session{Agent: "claude", ID: "1", Nickname: "Nick"},
		a: arch.Session{
			Title: "Hello", Cwd: "/work/app", Start: when, Last: when,
			Parts: []sessions.Part{
				{Role: "user", Kind: "text", Text: "hi", Seq: 4},
				{Role: "assistant", Kind: "text", Text: "ok", Seq: 11},
			},
		},
	}
	b := syncBrief(f)
	if b.MessageCount != 2 || b.LastSeq != 11 || b.LastUUID == "" || b.ContentHash != "abc" || b.MetaVersion == 0 {
		t.Fatalf("%+v", b)
	}
	if b.LastSeq == b.MessageCount {
		t.Fatal("last seq collapsed to the part count")
	}
	other := b
	other.LastSeq = 4
	if sessions.SyncSame(b, other) {
		t.Fatal("a different last seq compared equal")
	}
	renamed := f
	renamed.a.Title = "Renamed"
	renamed.hash = f.hash
	if metaVersion(renamed) == metaVersion(f) || sessions.SyncSame(b, syncBrief(renamed)) {
		t.Fatal("a title change compared equal")
	}
	later := f
	later.a.Last = when.Add(time.Hour)
	if metaVersion(later) != metaVersion(f) {
		t.Fatal("a new message time changed the metadata version")
	}
	if !sessions.SyncSame(b, markBrief(partMark(f))) {
		t.Fatalf("stored mark %+v brief %+v", partMark(f), b)
	}
}

func TestPushBriefWithoutASequence(t *testing.T) {
	f := found{hash: "abc", a: arch.Session{Title: "Hello", Parts: []sessions.Part{
		{Role: "user", Kind: "text", Text: "hi"},
		{Role: "assistant", Kind: "text", Text: "ok"},
	}}}
	b := syncBrief(f)
	if b.MessageCount != 2 || b.LastSeq != 0 {
		t.Fatalf("a source with no sequence got %+v", b)
	}
}

func TestCountMetaMarkFrom9f6cd2bIsNotPushedAgain(t *testing.T) {
	// 9f6cd2b stored LastSeq as the part count and MetaVersion as 1.
	parts := []sessions.Part{
		{Role: "user", Kind: "text", Text: "hi"},
		{Role: "assistant", Kind: "text", Text: "ok", Seq: 11},
	}
	f := found{hash: "abc", key: "dsh:1", s: sessions.Session{Title: "Hello"}, a: arch.Session{Title: "Hello", Parts: parts}}
	old := PartMark{
		Count: 2, MessageCount: 2, LastSeq: 2, LastUUID: lastPartID(parts),
		ContentHash: "abc", MetaVersion: 1,
	}
	if sessions.SyncSame(markBrief(old), syncBrief(f)) {
		t.Fatal("the count-and-constant mark matched the new brief")
	}
	conf := &Conf{Pushed: map[string]string{f.key: f.hash}, Parts: map[string]PartMark{f.key: old}}
	if !unchanged(conf, false, f) {
		t.Fatal("an unchanged session from 9f6cd2b was pushed again")
	}
	f.hash = "def"
	if unchanged(conf, false, f) {
		t.Fatal("a changed body was skipped")
	}
}

func TestOldMarkFallsBackToThePushHash(t *testing.T) {
	parts := []sessions.Part{{Role: "user", Kind: "text", Text: "hi", Seq: 4}}
	f := found{hash: "abc", key: "claude:1", a: arch.Session{Title: "Hello", Parts: parts}}
	old := PartMark{MessageCount: 1, LastUUID: lastPartID(parts), ContentHash: "abc"}
	if sessions.SyncSame(markBrief(old), syncBrief(f)) {
		t.Fatal("a mark from before last seq and meta version matched the new tuple")
	}
	conf := &Conf{
		Pushed: map[string]string{"claude:1": "abc"},
		Parts:  map[string]PartMark{"claude:1": old},
	}
	if !unchanged(conf, false, f) {
		t.Fatal("the stored hash did not skip a second push")
	}
	f.hash = "def"
	if unchanged(conf, false, f) {
		t.Fatal("a new body was treated as already pushed")
	}
}
