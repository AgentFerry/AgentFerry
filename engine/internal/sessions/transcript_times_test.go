package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDshReplyTextLivesOnTheMessage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.v4.jsonl")
	body := strings.Join([]string{
		`{"type":"session","version":4,"id":"dsh-r","createdAt":1792664870000,"isSeeded":false}`,
		`{"type":"assistant/message","seq":1,"time":1792664874092,"data":{"message":{"role":"assistant","content":[{"type":"text","text":"Done."}],"source":{"model":"group/flash"}},"usage":{"inputTokens":1,"outputTokens":1}}}`,
		`{"type":"assistant/message","seq":2,"time":1792664875000,"data":{"message":{"source":{"model":"group/flash"}},"stream":[{"type":"text-chunks","texts":["From ","the stream."]}]}}`,
		`{"type":"assistant/message","seq":3,"time":1792664876000,"data":{"message":{"source":{"model":"group/flash"}},"usage":{"inputTokens":1,"outputTokens":1}}}`,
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
	if !strings.Contains(got, "assistant|text||Done.") && !strings.Contains(got, "assistant|text|||Done.") {
		t.Fatalf("message.content was not the reply:\n%s", got)
	}
	if !strings.Contains(got, "From the stream.") {
		t.Fatalf("stream texts were not the reply:\n%s", got)
	}
	if strings.Count(got, "not the reply text") != 1 {
		t.Fatalf("only the event with neither content nor stream should say the reply is absent:\n%s", got)
	}
}

func TestCodexTranscriptKeepsAnImage(t *testing.T) {
	file := filepath.Join(t.TempDir(), "rollout.jsonl")
	writeLines(t, file,
		`{"type":"session_meta","timestamp":"2026-10-02T12:00:00Z","payload":{"id":"x"}}`,
		`{"type":"response_item","timestamp":"2026-10-02T12:00:01Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"look"},{"type":"input_image","image_url":"data:image/png;base64,aGk="}]}}`,
		`{"type":"response_item","timestamp":"2026-10-02T12:00:02Z","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Seen."}]}}`,
	)
	tr, err := TranscriptOf(Session{Agent: "codex", ID: "x", Path: file})
	if err != nil {
		t.Fatal(err)
	}
	got := joined(tr.Parts)
	for _, want := range []string{"look", "image", "Seen."} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if tr.Parts[0].At == "" || tr.Parts[0].At[:4] != "2026" {
		t.Fatalf("codex time = %q", tr.Parts[0].At)
	}
}

func TestAgyTranscriptKeepsCreatedAt(t *testing.T) {
	file := filepath.Join(t.TempDir(), "steps.jsonl")
	writeLines(t, file,
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-10-02T13:50:38.712Z","content":"<USER_REQUEST>Rename foo</USER_REQUEST>"}`,
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-10-02T13:50:40.000Z","content":"Renamed.","thinking":"look","tool_calls":[{"name":"bash","args":{"command":"mv"}}]}`,
	)
	var parts []Part
	if err := agyTranscript(file, nil, func(_ bool, p Part) bool {
		parts = append(parts, p)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if len(parts) < 2 || parts[0].At == "" || parts[1].At == "" {
		t.Fatalf("agy times: %+v", parts)
	}
	if !strings.Contains(parts[0].Text, "Rename foo") {
		t.Fatalf("user: %+v", parts[0])
	}
}
