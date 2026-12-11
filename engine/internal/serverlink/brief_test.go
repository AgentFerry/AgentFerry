package serverlink

import (
	"testing"

	arch "github.com/agentferry/agentferry/engine/internal/archive"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

func TestPushBriefUsesTheSyncTuple(t *testing.T) {
	f := found{hash: "abc", a: arch.Session{Parts: []sessions.Part{
		{Role: "user", Kind: "text", Text: "hi"},
		{Role: "assistant", Kind: "text", Text: "ok"},
	}}}
	b := syncBrief(f)
	if b.MessageCount != 2 || b.LastSeq != 2 || b.LastUUID == "" || b.ContentHash != "abc" || b.MetaVersion != 1 {
		t.Fatalf("%+v", b)
	}
	other := b
	other.LastSeq = 1
	if sessions.SyncSame(b, other) {
		t.Fatal("a different last seq compared equal")
	}
	if !sessions.SyncSame(b, markBrief(partMark(f))) {
		t.Fatalf("stored mark %+v brief %+v", partMark(f), b)
	}
}
