package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Gemini CLI's sessions were found and their usage counted, but never
// listed: these are its two file forms (a rewritten snapshot and the
// append-only one) and a named project's folder.
func TestGeminiSessions(t *testing.T) {
	setup(t)
	home := os.Getenv("HOME")
	tmp := filepath.Join(home, ".gemini", "tmp")
	dir := filepath.Join(tmp, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "chats")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	snapshot := `{"sessionId":"abcd1234-0000-0000-0000-000000000001","projectHash":"h",
"startTime":"2026-01-02T03:04:05Z","lastUpdated":"2026-01-02T03:05:00Z","messages":[
 {"id":"m1","type":"user","timestamp":"2026-01-02T03:04:05Z","content":"plan the garden"},
 {"id":"m2","type":"gemini","timestamp":"2026-01-02T03:04:10Z","model":"gemini-3-pro","content":"First, the soil.",
  "tokens":{"input":100,"output":20,"cached":40,"thoughts":5},
  "toolCalls":[{"name":"read_file","args":"{\"path\":\"/work/plot.txt\"}","status":"success","timestamp":"2026-01-02T03:04:09Z"}]},
 {"id":"m3","type":"user","timestamp":"2026-01-02T03:04:30Z","content":"and the seeds"}]}`
	if err := os.WriteFile(filepath.Join(dir, "session-2026-01-02T03-04-abcd1234.json"), []byte(snapshot), 0o644); err != nil {
		t.Fatal(err)
	}
	appendOnly := `{"kind":"main","sessionId":"efgh5678-0000-0000-0000-000000000002","startTime":"2026-01-03T04:05:00Z","lastUpdated":"2026-01-03T04:06:00Z"}
{"id":"a1","type":"user","timestamp":"2026-01-03T04:05:00Z","content":"fix the fence"}
{"id":"a2","type":"gemini","timestamp":"2026-01-03T04:06:00Z","model":"gemini-3-pro","content":"The posts are rotten."}
`
	if err := os.WriteFile(filepath.Join(dir, "session-2026-01-03T04-05-efgh5678.jsonl"), []byte(appendOnly), 0o644); err != nil {
		t.Fatal(err)
	}
	// a named project, from projects.json
	named := filepath.Join(tmp, "garden", "chats")
	if err := os.MkdirAll(named, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(tmp), "projects.json"),
		[]byte(`{"projects":{"C:\\work\\garden":"garden"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(named, "session-2026-01-04T05-06-zzzz9999.json"),
		[]byte(`{"sessionId":"zzzz9999-0000-0000-0000-000000000003","startTime":"2026-01-04T05:06:00Z","messages":[{"id":"g1","type":"user","timestamp":"2026-01-04T05:06:00Z","content":"<session_context>context</session_context> weed the beds"}]}`),
		0o644); err != nil {
		t.Fatal(err)
	}
	Reset()
	ss := List(0)
	if n := count(ss, "gemini"); n != 3 {
		t.Fatalf("want 3 Gemini sessions, got %d", n)
	}
	s := find(t, ss, "gemini", "abcd1234-0000-0000-0000-000000000001")
	if s.Title != "plan the garden" || !s.Transcript || s.Path == "" {
		t.Errorf("snapshot: title %q transcript %v path %q", s.Title, s.Transcript, s.Path)
	}
	if want := (Tokens{Input: 60, Output: 25, CacheRead: 40}); s.Tokens != want {
		t.Errorf("snapshot spent %+v, want %+v", s.Tokens, want)
	}
	if !s.Start.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) || s.Last.Before(s.Start) {
		t.Errorf("snapshot ran %v to %v", s.Start, s.Last)
	}
	tr, err := TranscriptOf(s)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range tr.Parts {
		got = append(got, p.Role+"/"+p.Kind+"/"+p.Name+": "+p.Text)
	}
	want := []string{
		"user/text/: plan the garden",
		"assistant/text/: First, the soil.",
		`assistant/tool_use/read_file: {"path":"/work/plot.txt"}`,
		"user/text/: and the seeds",
	}
	if len(got) != len(want) {
		t.Fatalf("want %q, got %q", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("part %d is %q, want %q", i, got[i], want[i])
		}
	}
	if a := find(t, ss, "gemini", "efgh5678-0000-0000-0000-000000000002"); a.Title != "fix the fence" {
		t.Errorf("append-only: title %q", a.Title)
	}
	if s.CwdFrom != "hashed-dir" {
		t.Errorf("hashed folder: cwd_from %q, want hashed-dir", s.CwdFrom)
	}
	if g := find(t, ss, "gemini", "zzzz9999-0000-0000-0000-000000000003"); g.Cwd != `C:\work\garden` || g.CwdFrom != "project-list" {
		t.Errorf("named project: cwd %q from %q", g.Cwd, g.CwdFrom)
	}
	// the tags of a context block are not part of the name
	if g := find(t, ss, "gemini", "zzzz9999-0000-0000-0000-000000000003"); g.Title != "context weed the beds" {
		t.Errorf("named project: title %q", g.Title)
	}
	if !strings.HasSuffix(find(t, ss, "gemini", "zzzz9999-0000-0000-0000-000000000003").Path, "session-2026-01-04T05-06-zzzz9999.json") {
		t.Error("named project: read from the wrong file")
	}
}
