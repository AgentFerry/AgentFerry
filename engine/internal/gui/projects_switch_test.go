package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// TestProjectSwitchRoutes: the preview names what would be carried, the
// switch writes it, and undo puts the folder back.
func TestProjectSwitchRoutes(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	dir := t.TempDir()
	id := "switch-one"
	f := filepath.Join(claude, "projects", "-switch", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"user","timestamp":"2026-09-20T12:00:00Z","message":{"role":"user","content":"work here"},"cwd":%q,"sessionId":%q}`, dir, id)
	if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n\nUse pnpm.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(dir, ".claude", "skills", "pdf", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skill, []byte("---\nname: pdf\n---\nRead PDFs.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, All: true}
	}); err != nil {
		t.Fatal(err)
	}
	sessionsReset(t)

	mux := http.NewServeMux()
	projectRoutes(mux, folderOnly{})
	call := func(method, path, body string) (int, []byte) {
		var r *http.Request
		if body == "" {
			r = httptest.NewRequest(method, path, nil)
		} else {
			r = httptest.NewRequest(method, path, strings.NewReader(body))
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code, w.Body.Bytes()
	}

	q := "/api/projects/switch?cwd=" + url.QueryEscape(dir) + "&from=claude&to=codex"
	code, b := call("GET", q, "")
	if code != 200 {
		t.Fatalf("preview: %d %s", code, b)
	}
	var plan struct {
		Items []struct {
			Kind, Action, Target string
		} `json:"items"`
		Undo any `json:"undo"`
	}
	if err := json.Unmarshal(b, &plan); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range plan.Items {
		if it.Kind == "instructions" && it.Action == "add" && it.Target == "AGENTS.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("plan = %s, want AGENTS.md to get the instructions", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("the preview wrote AGENTS.md")
	}

	body := fmt.Sprintf(`{"cwd":%q,"from":"claude","to":"codex"}`, dir)
	code, b = call("POST", "/api/projects/switch", body)
	if code != 200 {
		t.Fatalf("switch: %d %s", code, b)
	}
	agents, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agents), "Use pnpm.") {
		t.Errorf("AGENTS.md = %q, want the source instructions", agents)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "pdf", "SKILL.md")); err != nil {
		t.Errorf("skill not copied: %v", err)
	}

	code, b = call("POST", "/api/projects/switch/undo", fmt.Sprintf(`{"cwd":%q}`, dir))
	if code != 200 {
		t.Fatalf("undo: %d %s", code, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("undo left AGENTS.md")
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents")); !os.IsNotExist(err) {
		t.Errorf("undo left .agents")
	}
}

// TestProjectSwitchRefusesAnUnknownFolder: a page can't give an arbitrary
// folder to an agent.
func TestProjectSwitchRefusesAnUnknownFolder(t *testing.T) {
	h := sandboxHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(h, ".claude"))
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, All: true}
	}); err != nil {
		t.Fatal(err)
	}
	sessionsReset(t)
	mux := http.NewServeMux()
	projectRoutes(mux, folderOnly{})
	outside := t.TempDir()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects/switch?cwd="+url.QueryEscape(outside)+"&from=claude&to=codex", nil))
	if w.Code != 400 {
		t.Fatalf("code = %d %s, want a refusal", w.Code, w.Body)
	}
}

func sessionsReset(t *testing.T) {
	t.Helper()
	sessions.Reset()
	t.Cleanup(sessions.Reset)
}
