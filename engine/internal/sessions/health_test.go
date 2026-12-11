package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A scan of every store says what was found and read, and what could not
// be: a broken file is counted, not silently dropped.
func TestScanHealth(t *testing.T) {
	setup(t)
	home := os.Getenv("HOME")
	dir := filepath.Join(home, ".gemini", "tmp", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "chats")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	good := `{"sessionId":"abcd1234-0000-0000-0000-000000000001","startTime":"2026-01-02T03:04:05Z","messages":[
 {"id":"m1","type":"user","timestamp":"2026-01-02T03:04:05Z","content":"plan the garden"},
 {"id":"m2","type":"gemini","timestamp":"2026-01-02T03:04:10Z","model":"gemini-3-pro","content":"First, the soil.","tokens":{"input":100,"output":20}}]}`
	if err := os.WriteFile(filepath.Join(dir, "session-2026-01-02T03-04-abcd1234.json"), []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session-2026-01-02T03-05-broken.json"), []byte(`{"sessionId":`), 0o644); err != nil {
		t.Fatal(err)
	}

	h := ScanHealth()
	var gemini *AgentHealth
	for i := range h.Agents {
		if h.Agents[i].Agent == "gemini" {
			gemini = &h.Agents[i]
		}
	}
	if gemini == nil {
		t.Fatalf("the scan has no gemini: %+v", h.Agents)
	}
	if gemini.Files != 2 || gemini.Readable != 1 || gemini.Failed != 1 || gemini.Parseable != 1 || gemini.Unrecognized < 1 {
		t.Fatalf("gemini health = %+v", *gemini)
	}
	note := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(note, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h = ScanHealth()
	for i := range h.Agents {
		if h.Agents[i].Agent == "gemini" {
			gemini = &h.Agents[i]
		}
	}
	if gemini.NonSession < 1 {
		t.Fatalf("a settings file was not counted outside the session files: %+v", *gemini)
	}
	if h.Failed != 1 || h.Files < 2 {
		t.Fatalf("health = %+v", h)
	}
}

func TestWriteScanReport(t *testing.T) {
	setup(t)
	path := filepath.Join(t.TempDir(), "scan", "report.json")
	if err := WriteScanReport(path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var h Health
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	if h.ScannedAt.IsZero() {
		t.Fatal("report has no scan time")
	}
	if h.Parseable+h.Incomplete+h.Unrecognized+h.NonSession == 0 && h.Files == 0 {
		t.Fatalf("report counted nothing: %+v", h)
	}
}
