package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiTranscriptKeepsTheTimeAndAnUnknownBlock(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pi.jsonl")
	writeLines(t, file,
		`{"type":"session","id":"s","timestamp":"2026-10-02T13:50:18.588Z"}`,
		`{"type":"message","id":"u","parentId":null,"timestamp":"2026-10-02T13:50:38.712Z","message":{"role":"user","content":[{"type":"text","text":"Rename foo"},{"type":"image","source":{"type":"base64","data":"aGk="}},{"type":"widget","text":"kept"}]}}`,
		`{"type":"message","id":"a","parentId":"u","timestamp":1790949040407,"message":{"role":"assistant","model":"fixture-model","content":[{"type":"thinking","thinking":"look"},{"type":"toolCall","name":"read","arguments":{"path":"a.go"}}]}}`,
		`{"type":"message","id":"r","parentId":"a","timestamp":"2026-10-02T13:50:40.411Z","message":{"role":"toolResult","toolName":"read","content":[{"type":"text","text":"package a"}]}}`,
	)
	tr, err := TranscriptOf(Session{Agent: "pi", ID: "s", Path: file})
	if err != nil {
		t.Fatal(err)
	}
	got := joined(tr.Parts)
	for _, want := range []string{"Rename foo", "image", "unknown|widget|", "thinking", "tool_use|read|", "tool_result"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if tr.Parts[0].At == "" || tr.Parts[0].At[:4] != "2026" {
		t.Fatalf("user time = %q", tr.Parts[0].At)
	}
	var assistant bool
	for _, p := range tr.Parts {
		if p.Role == "assistant" && p.Kind == "thinking" && p.At == "" {
			t.Fatal("assistant thinking had no time")
		}
		if p.Role == "assistant" {
			assistant = true
		}
	}
	if !assistant {
		t.Fatal("no assistant part")
	}
}

func TestGeminiTranscriptKeepsToolsAndTime(t *testing.T) {
	file := filepath.Join(t.TempDir(), "session.json")
	body := `{"sessionId":"s","messages":[
	  {"id":"m1","type":"user","timestamp":"2026-01-02T03:04:05Z","content":[{"text":"plan the garden"},{"thought":"no"},{"functionResponse":{"name":"read_file","response":{"body":"soil"}}}]},
	  {"id":"m2","type":"gemini","timestamp":"2026-01-02T03:04:10Z","model":"gemini-3-pro","content":"First, the soil.",
	   "toolCalls":[{"name":"read_file","args":{"path":"/work/plot.txt"},"result":"plot","timestamp":"2026-01-02T03:04:09Z"}]}
	]}`
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var parts []Part
	if err := geminiTranscript(file, func(_ bool, p Part) bool {
		parts = append(parts, p)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	got := joined(parts)
	for _, want := range []string{"plan the garden", "thinking", "tool_result|read_file|", "First, the soil", "tool_use|read_file|", "tool|tool_result|read_file||plot"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if parts[0].At == "" {
		t.Fatal("gemini user message had no time")
	}
}

func TestDshBookkeepingIsNotConversation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.v3.jsonl")
	body := strings.Join([]string{
		`{"type":"session","version":3,"id":"dsh-1","createdAt":1790503200000,"isSeeded":false}`,
		`{"type":"turn/start","seq":1,"time":1790503201000}`,
		`{"type":"session/title","seq":2,"time":1790503202000,"data":{"title":"Title only"}}`,
		`{"type":"session/title-llm-request","seq":3,"time":1790503203000,"data":{"messages":[{"role":"user","content":[{"type":"text","text":"name this"}]}]}}`,
		`{"type":"user/message","seq":4,"time":1790503204000,"data":{"content":[{"type":"text","text":"Real question"}],"source":{"kind":"user"}}}`,
		`{"type":"turn/end","seq":5,"time":1790503205000}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var parts []Part
	if err := dshTranscript(path, nil, func(_ bool, p Part) bool {
		parts = append(parts, p)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	got := joined(parts)
	if !strings.Contains(got, "Real question") {
		t.Fatalf("the user message was dropped:\n%s", got)
	}
	for _, skip := range []string{"Title only", "name this"} {
		if strings.Contains(got, skip) {
			t.Fatalf("%q is bookkeeping and was shown:\n%s", skip, got)
		}
	}
}
