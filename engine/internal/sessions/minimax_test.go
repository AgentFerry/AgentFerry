package sessions

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// MiniMax Code's sessions are listed and readable from its own
// messages.jsonl, as @minimax-ai/code writes it: one canonical message a
// line, with its usage, model and content parts.
func TestMiniMaxSessions(t *testing.T) {
	setup(t)
	root := t.TempDir()
	t.Setenv("MINIMAX_DATA_DIR", root)
	Reset()

	id := "mvs_test-0001"
	enc := base64.RawURLEncoding.EncodeToString([]byte(id))
	dir := filepath.Join(root, "v2", "sessions", "2026", "10", "11", "03-58-45-043-session_"+enc)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := strings.Join([]string{
		`{"message_id":"msg-1","turn_id":"turn_1","message":{"role":"user","content":[{"type":"text","text":"plant the orchard"}],"timestamp":1791717525043}}`,
		`{"message_id":"msg-2","turn_id":"turn_1","message":{"role":"assistant","provider":"custom_provider:relay","model":"m2","content":[{"type":"text","text":"Choose the row."},{"type":"toolCall","id":"tc1","name":"read_file","arguments":{"path":"/work/orchard.txt"}}],"usage":{"input":100,"output":20,"cacheRead":50,"cacheWrite":5},"timestamp":1791717526043}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "messages.jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	var got Session
	found := false
	for _, s := range List(0) {
		if s.Agent == "minimax-code" && s.ID == id {
			got, found = s, true
		}
	}
	if !found {
		t.Fatalf("the MiniMax Code session is not listed: %+v", List(0))
	}
	if got.Title != "plant the orchard" {
		t.Fatalf("title = %q", got.Title)
	}
	if !got.Transcript {
		t.Fatal("the session says its conversation can't be read")
	}
	if got.Tokens.Input != 100 || got.Tokens.Output != 20 || got.Tokens.CacheRead != 50 || got.Tokens.CacheWrite != 5 {
		t.Fatalf("tokens = %+v", got.Tokens)
	}
	if len(got.Models) != 1 || got.Models[0].Model != "m2" {
		t.Fatalf("models = %+v", got.Models)
	}

	tr, err := TranscriptOf(got)
	if err != nil {
		t.Fatal(err)
	}
	var roles []string
	for _, p := range tr.Parts {
		roles = append(roles, p.Role+"/"+p.Kind)
		if p.Role == "assistant" && p.Kind == "tool_use" && p.Name != "read_file" {
			t.Fatalf("tool part = %+v", p)
		}
	}
	if strings.Join(roles, ",") != "user/text,assistant/text,assistant/tool_use" {
		t.Fatalf("parts = %v", roles)
	}

	// the scan reads it, and counts it read
	h := ScanHealth()
	for _, a := range h.Agents {
		if a.Agent == "minimax-code" && (a.Files != 1 || a.Readable != 1 || a.Failed != 0) {
			t.Fatalf("minimax health = %+v", a)
		}
	}
}
