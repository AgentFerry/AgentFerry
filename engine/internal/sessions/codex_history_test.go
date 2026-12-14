package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// codexRolloutLine is one line of a rollout, as the test writes it: the
// timestamp and type Codex's own files have, with payload as given.
func codexRolloutLine(typ, at string, payload map[string]any) []byte {
	m := map[string]any{"timestamp": at, "type": typ, "payload": payload}
	return jsonLine(m)
}

// TestCodexPaginatedHistoryReadsEarlierRollouts is a codex 0.166-style
// paginated thread: the first turn is in one rollout, and the second names
// it in session_meta.history_base, with the byte where the first part ends.
// The carry must have both turns, and must stop at that byte: a later turn
// in the parent's file, after the place the child names, is not the child's
// history.
func TestCodexPaginatedHistoryReadsEarlierRollouts(t *testing.T) {
	_, home := setup(t)
	dir := filepath.Join(home, "sessions", "2026", "12", "12")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	parentID := "11111111-1111-4111-8111-111111111111"
	childID := "22222222-2222-4222-8222-222222222222"
	meta := codexRolloutLine("session_meta", "2026-12-12T10:00:00Z", map[string]any{
		"id": parentID, "cwd": "/work/proj", "timestamp": "2026-12-12T10:00:00Z",
		"originator": "codex_cli_rs", "source": "cli",
	})
	firstUser := codexRolloutLine("response_item", "2026-12-12T10:00:01Z", map[string]any{
		"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "the first question"}},
	})
	firstSay := codexRolloutLine("response_item", "2026-12-12T10:00:02Z", map[string]any{
		"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "the first answer"}},
	})
	after := codexRolloutLine("response_item", "2026-12-12T10:00:03Z", map[string]any{
		"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "after the place"}},
	})
	parent := append(append(append(meta, '\n'), firstUser...), '\n')
	parent = append(parent, firstSay...)
	parent = append(parent, '\n')
	cut := int64(len(parent))
	parent = append(parent, after...)
	parent = append(parent, '\n')
	parentPath := filepath.Join(dir, "rollout-2026-12-12T10-00-00-"+parentID+".jsonl")
	if err := os.WriteFile(parentPath, parent, 0o644); err != nil {
		t.Fatal(err)
	}
	childMeta := codexRolloutLine("session_meta", "2026-12-12T11:00:00Z", map[string]any{
		"id": childID, "cwd": "/work/proj", "timestamp": "2026-12-12T11:00:00Z",
		"originator": "codex_cli_rs", "source": "cli",
		"history_mode": "paginated",
		"history_base": map[string]any{"thread_id": parentID, "end_byte_offset": cut},
	})
	child := append(childMeta, '\n')
	child = append(child, codexRolloutLine("response_item", "2026-12-12T11:00:01Z", map[string]any{
		"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "the second question"}},
	})...)
	child = append(child, '\n')
	child = append(child, codexRolloutLine("response_item", "2026-12-12T11:00:02Z", map[string]any{
		"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "the second answer"}},
	})...)
	child = append(child, '\n')
	childPath := filepath.Join(dir, "rollout-2026-12-12T11-00-00-"+childID+".jsonl")
	if err := os.WriteFile(childPath, child, 0o644); err != nil {
		t.Fatal(err)
	}

	items, err := codexCarryItems(childPath)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, it := range items {
		said = append(said, it.Text)
	}
	got := strings.Join(said, "\n")
	for _, want := range []string{"the first question", "the first answer", "the second question", "the second answer"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q not carried: %q", want, got)
		}
	}
	if strings.Contains(got, "after the place") {
		t.Fatalf("a turn past history_base.end_byte_offset was carried: %q", got)
	}

	tr, err := TranscriptOf(Session{Agent: "codex", ID: childID, Path: childPath, Cwd: "/work/proj"})
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, p := range tr.Parts {
		parts = append(parts, p.Text)
	}
	got = strings.Join(parts, "\n")
	for _, want := range []string{"the first question", "the first answer", "the second question", "the second answer"} {
		if !strings.Contains(got, want) {
			t.Fatalf("transcript: %q not read: %q", want, got)
		}
	}
	if strings.Contains(got, "after the place") {
		t.Fatalf("transcript read past history_base.end_byte_offset: %q", got)
	}
}

// A paginated rollout whose earlier history is not on this computer is
// unknown, not empty: both the carry and the transcript say so rather than
// showing only the later turns.
func TestCodexPaginatedHistoryMissingAncestorIsAnError(t *testing.T) {
	_, home := setup(t)
	dir := filepath.Join(home, "sessions", "2026", "12", "12")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	childID := "33333333-3333-4333-8333-333333333333"
	child := codexRolloutLine("session_meta", "2026-12-12T11:00:00Z", map[string]any{
		"id": childID, "cwd": "/work/proj", "timestamp": "2026-12-12T11:00:00Z",
		"originator": "codex_cli_rs", "source": "cli",
		"history_mode": "paginated",
		"history_base": map[string]any{"thread_id": "44444444-4444-4444-8444-444444444444", "end_byte_offset": 100},
	})
	child = append(child, '\n')
	child = append(child, codexRolloutLine("response_item", "2026-12-12T11:00:01Z", map[string]any{
		"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "only the later turn"}},
	})...)
	path := filepath.Join(dir, "rollout-2026-12-12T11-00-00-"+childID+".jsonl")
	if err := os.WriteFile(path, child, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := codexCarryItems(path); err == nil {
		t.Fatal("the carry read a partial history as if it were whole")
	}
	if _, err := TranscriptOf(Session{Agent: "codex", ID: childID, Path: path}); err == nil {
		t.Fatal("the transcript read a partial history as if it were whole")
	}
}

// carryItemsFromParts pairs a result with the call the file's own id names,
// even when the results come back in another order, and pairs a result with
// no id with the oldest call still waiting for one. A call's input is its
// Args, the whole input, not Text, the display-sized version.
func TestCarryItemsFromPartsPairsToolCalls(t *testing.T) {
	items := carryItemsFromParts([]Part{
		{Kind: "tool_use", Name: "A", CallID: "a", Args: `{"x":1}`, Text: "short a"},
		{Kind: "tool_use", Name: "B", CallID: "b", Args: `{"y":2}`, Text: "short b"},
		{Kind: "tool_result", CallID: "b", Text: "result b"},
		{Kind: "tool_result", CallID: "a", Text: "result a"},
	})
	items = pairCarry(items)
	if len(items) != 2 || items[0].Result != "result a" || items[1].Result != "result b" {
		t.Fatalf("paired %+v", items)
	}
	if items[0].Input != `{"x":1}` || items[1].Input != `{"y":2}` {
		t.Fatalf("inputs %q %q", items[0].Input, items[1].Input)
	}

	// no ids in the file: results go to the calls in the order they were
	// made, not all to the last one
	items = pairCarry(carryItemsFromParts([]Part{
		{Kind: "tool_use", Name: "A", Text: "a"},
		{Kind: "tool_use", Name: "B", Text: "b"},
		{Kind: "tool_result", Text: "result a"},
		{Kind: "tool_result", Text: "result b"},
	}))
	if len(items) != 2 || items[0].Result != "result a" || items[1].Result != "result b" {
		t.Fatalf("paired without ids %+v", items)
	}
}

// A transcript the scanner stopped partway through says so, so the caller
// can tell the user the target has only part of the conversation.
func TestCarryItemsFromTranscriptReportsACut(t *testing.T) {
	items, cut, err := carryItemsFromTranscript(Transcript{
		Parts: []Part{{Role: "user", Kind: "text", Text: "a question"}},
		Cut:   true,
	})
	if err != nil || len(items) != 1 || !cut {
		t.Fatalf("items %+v cut %v err %v", items, cut, err)
	}
}

// A carry whose written session the target's own reader cannot open is an
// error: the session the user is told about must be one that agent lists.
func TestVerifyCarryRejectsASessionItsAgentCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := verifyCarry(CarryResult{Agent: "claude", ID: "x", Path: filepath.Join(dir, "missing.jsonl")}); err == nil {
		t.Fatal("a missing file verified")
	}
	empty := filepath.Join(dir, "empty.jsonl")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyCarry(CarryResult{Agent: "claude", ID: "x", Path: empty}); err == nil {
		t.Fatal("an empty session verified")
	}
}

// The file a carry wrote is read back through the target's reader: the
// carried Codex session verifies.
func TestVerifyCarryAcceptsACarriedSession(t *testing.T) {
	_, _ = carrySetup(t)
	s, ok := Find("claude", carryClaude)
	if !ok {
		t.Fatal("claude session not found")
	}
	r, err := CarryOver(s, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyCarry(r); err != nil {
		t.Fatal(err)
	}
}
