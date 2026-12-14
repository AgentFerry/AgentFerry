package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/server/internal/proto"
)

// TestCleanPushKeepsTheGoodOnes: one unusable project, session or removal is
// named in the failures and dropped; everything else is left for the store.
func TestCleanPushKeepsTheGoodOnes(t *testing.T) {
	in := proto.Push{
		Projects: []proto.Project{
			{Key: "  D:\\work\\good  ", Name: "good\x00 name", Agents: []string{"claude\x00"}},
			{Key: "   ", Name: "no key"},
			{Key: "D:\\nul\x00key"},
		},
		Sessions: []proto.Session{
			{Agent: "claude", Key: "s1", Title: "a\x00title", Payload: json.RawMessage(`{"parts":[]}`)},
			{Agent: "", Key: "s2"},
			{Agent: "claude", Key: ""},
			{Agent: "cl\x00aude", Key: "s3"},
			{Agent: "claude", Key: "s4", Payload: json.RawMessage(`[1,2]`)},
			{Agent: "claude", Key: "s5", Payload: json.RawMessage(`not json`)},
			{Agent: "codex", Key: "s6", Payload: json.RawMessage(" \n {\"parts\":[]}\t")},
		},
		Removed: []proto.Removed{
			{Kind: "session", Key: "claude:s1"},
			{Kind: "SESSION", Key: "codex:s2"},
			{Kind: "session", Key: "no-colon"},
			{Kind: "project", Key: "D:\\gone"},
			{Kind: "bogus", Key: "x"},
			{Kind: "project", Key: ""},
		},
	}

	failed := cleanPush(&in)

	if len(failed) != 10 {
		t.Fatalf("want 9 failures, got %d: %+v", len(failed), failed)
	}
	if len(in.Projects) != 1 || in.Projects[0].Key != `D:\work\good` {
		t.Fatalf("projects: %+v", in.Projects)
	}
	if strings.ContainsRune(in.Projects[0].Name, 0) || strings.ContainsRune(in.Projects[0].Agents[0], 0) {
		t.Fatalf("NUL left in project: %+v", in.Projects[0])
	}
	if len(in.Sessions) != 2 {
		t.Fatalf("sessions: %+v", in.Sessions)
	}
	if strings.ContainsRune(in.Sessions[0].Title, 0) {
		t.Fatalf("NUL left in title: %q", in.Sessions[0].Title)
	}
	if in.Sessions[1].Agent != "codex" || in.Sessions[1].Key != "s6" {
		t.Fatalf("second session: %+v", in.Sessions[1])
	}
	if len(in.Removed) != 3 {
		t.Fatalf("removals: %+v", in.Removed)
	}
	if in.Removed[1].Kind != "session" {
		t.Fatalf("kind not normalized: %+v", in.Removed[1])
	}
	// Every failure names its kind and reason, so the client can say which
	// item it was; a session that had no key cannot name one.
	for _, f := range failed {
		if f.Kind == "" || f.Reason == "" {
			t.Fatalf("incomplete failure: %+v", f)
		}
	}
}

// TestCleanPushLeavesAValidPushAlone: the ordinary case loses nothing.
func TestCleanPushLeavesAValidPushAlone(t *testing.T) {
	in := proto.Push{
		Projects: []proto.Project{{Key: "D:\\p", Name: "p", Agents: []string{"claude"}}},
		Sessions: []proto.Session{{Agent: "claude", Key: "s", Title: "t", Payload: json.RawMessage(`{"parts":[{"role":"user","text":"hi"}]}`)}},
		Removed:  []proto.Removed{{Kind: "session", Key: "claude:s"}},
	}
	if failed := cleanPush(&in); len(failed) != 0 {
		t.Fatalf("failures: %+v", failed)
	}
	if len(in.Projects) != 1 || len(in.Sessions) != 1 || len(in.Removed) != 1 {
		t.Fatalf("something was dropped: %+v", in)
	}
}
