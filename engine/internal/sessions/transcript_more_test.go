package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func joined(parts []Part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Role)
		b.WriteString("|")
		b.WriteString(p.Kind)
		b.WriteString("|")
		b.WriteString(p.Name)
		b.WriteString("|")
		b.WriteString(p.By)
		b.WriteString("|")
		b.WriteString(p.Text)
		b.WriteString("\n")
	}
	return b.String()
}

func TestDroidTranscriptKeepsTheConversation(t *testing.T) {
	home := setupAgents(t)
	t.Setenv("FACTORY_HOME_OVERRIDE", "")
	putDroid(t, home)
	Reset()
	s := find(t, List(0), "droid", droidMain)
	if !s.Transcript {
		t.Fatal("droid should be readable")
	}
	tr, err := TranscriptOf(s)
	if err != nil {
		t.Fatal(err)
	}
	got := joined(tr.Parts)
	for _, want := range []string{
		"user|text||",
		"Fix the   login bug",
		"assistant|text|||Reading",
		"assistant|tool_use|Read|",
		"tool|tool_result|||ok",
		"subagent|Look around",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	var stamped bool
	for _, p := range tr.Parts {
		if p.At != "" {
			stamped = true
		}
	}
	if !stamped {
		t.Fatal("a droid message's timestamp was dropped")
	}
}

func TestClineTranscriptKeepsTheConversation(t *testing.T) {
	setupAgents(t)
	id := "c0000000-0000-4000-8000-0000000000c1"
	dir := filepath.Join(ClineSessionDir(), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"session_id":"` + id + `","started_at":"2026-09-27T08:00:00.000Z","cwd":"/work/cline","prompt":"Fix it","metadata":{"fork":{"forkedAt":"2026-09-27T08:00:10.000Z"}}}`
	if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	// The message before the fork is the session it was copied from.
	early := time.Date(2026, 9, 27, 7, 0, 0, 0, time.UTC).UnixMilli()
	later := time.Date(2026, 9, 27, 9, 0, 0, 0, time.UTC).UnixMilli()
	msgs := fmt.Sprintf(`{"messages":[
	  {"role":"user","ts":%d,"content":[{"type":"text","text":"copied from the parent"}]},
	  {"role":"user","ts":%d,"content":[{"type":"text","text":"Fix the login"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGk="}}]},
	  {"role":"assistant","ts":%d,"modelInfo":{"id":"claude-sonnet"},"content":[{"type":"thinking","thinking":"look"},{"type":"tool_use","name":"Read","input":{"path":"a.go"}},{"type":"mystery","blob":1},{"type":"text","text":"Done"}]},
	  {"role":"user","ts":%d,"content":[{"type":"tool_result","content":"file text"}]}
	]}`, early, later, later+1000, later+2000)
	path := filepath.Join(dir, id+".messages.json")
	if err := os.WriteFile(path, []byte(msgs), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := fmt.Sprintf(`{"messages":[{"role":"user","ts":%d,"content":[{"type":"text","text":"subagent looked"}]}]}`, later+500)
	if err := os.WriteFile(filepath.Join(dir, "agent-1.messages.json"), []byte(sub), 0o644); err != nil {
		t.Fatal(err)
	}
	var parts []Part
	if err := clineTranscript(path, func(_ bool, p Part) bool {
		parts = append(parts, p)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	got := joined(parts)
	if strings.Contains(got, "copied from the parent") {
		t.Fatalf("the forked copy was shown:\n%s", got)
	}
	for _, want := range []string{"Fix the login", "image", "thinking|", "tool_use|Read|", "unknown|mystery|", "Done", "tool_result|", "file text", "subagent|subagent looked"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
}

func TestDshTranscriptKeepsWhatTheFileStores(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.v3.jsonl")
	body := strings.Join([]string{
		`{"type":"session","version":3,"id":"dsh-1","createdAt":1790503200000,"cwd":"/work/dsh","isSeeded":true,"delegationDepth":0}`,
		`{"type":"user/message","seq":1,"time":1790503201000,"data":{"content":[{"type":"text","text":"seeded prompt"}],"source":{"kind":"user"}}}`,
		`{"type":"session/end-seed","seq":2,"time":1790503202000,"data":{"inherited":true}}`,
		`{"type":"user/message","seq":3,"time":1790503203000,"data":{"content":[{"type":"text","text":"Real question"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGk="}}],"source":{"kind":"user"}}}`,
		`{"type":"tool/call","seq":4,"time":1790503204000,"data":{"name":"Read","arguments":"{\"path\":\"a.go\"}"}}`,
		`{"type":"assistant/message","seq":5,"time":1790503205000,"data":{"message":{"source":{"model":"deepseek-v4"}},"usage":{"inputTokens":10,"outputTokens":2}}}`,
		`{"type":"widget/note","seq":6,"time":1790503206000,"data":{"content":[{"type":"text","text":"kept unknown"}]}}`,
		`{"text":"streamed reply"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var parts []Part
	if err := dshTranscript(path, func(_ bool, p Part) bool {
		parts = append(parts, p)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	got := joined(parts)
	if strings.Contains(got, "seeded prompt") {
		t.Fatalf("the seeded parent was shown:\n%s", got)
	}
	for _, want := range []string{"Real question", "image", "tool_use|Read|", "assistant/message", "not the reply text", "unknown|widget/note|", "streamed reply"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
}

func TestAlmaTranscriptKeepsTheChat(t *testing.T) {
	setup(t)
	almaFixture(t)
	s := almaSession(t, List(0), "thA")
	if !s.Transcript {
		t.Fatal("alma should be readable")
	}
	tr, err := TranscriptOf(s)
	if err != nil {
		t.Fatal(err)
	}
	got := joined(tr.Parts)
	for _, want := range []string{"Please fix the build", "thinking|", "hm", "tool_use|Bash|", "tool_result|Bash||ok", "image", "subagent|", "tool_use|Read|"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "Summary of the chat so far") {
		t.Fatalf("a compaction note was shown as something said:\n%s", got)
	}
}

func TestUntimedSessionsSortAfterTimed(t *testing.T) {
	late := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	ss := []Session{{ID: "none"}, {ID: "start", Start: start}, {ID: "last", Last: late}}
	ss = append([]Session(nil), ss...)
	sortSessions(ss)
	if ss[0].ID != "last" || ss[1].ID != "start" || ss[2].ID != "none" {
		t.Fatalf("order %s %s %s", ss[0].ID, ss[1].ID, ss[2].ID)
	}
	if !RecordedAt(Session{}).IsZero() {
		t.Fatal("a session with no time has one")
	}
	only := Session{Start: start}
	if !RecordedAt(only).Equal(start) {
		t.Fatal("start should stand in when last was not recorded")
	}
}

func TestDshFixtureSeqIsNotThePartCount(t *testing.T) {
	path := filepath.Join("testdata", "dsh", "sessions", "work-dsh-3f2a", "dsh-a", "session.jsonl")
	var parts []Part
	if err := dshTranscript(path, func(_ bool, p Part) bool {
		parts = append(parts, p)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	seq := LastRecordedSeq(parts)
	if seq == 0 || seq == len(parts) {
		t.Fatalf("last seq %d from %d parts: %+v", seq, len(parts), parts)
	}
}

func sortSessions(ss []Session) {
	for i := 1; i < len(ss); i++ {
		j := i
		for j > 0 && Newer(ss[j], ss[j-1]) {
			ss[j], ss[j-1] = ss[j-1], ss[j]
			j--
		}
	}
}
