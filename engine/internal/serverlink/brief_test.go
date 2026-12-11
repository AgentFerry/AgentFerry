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
