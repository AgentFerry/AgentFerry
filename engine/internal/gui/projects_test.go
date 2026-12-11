package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// TestProjectsRoutes: the Projects page's list is the agents' sessions by
// the folder they ran in, across agents, newest first — the scans' projects
// first. A subagent's thread is part of the conversation over it, and the
// folders apps and the system made are left out.
func TestProjectsRoutes(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	codex := filepath.Join(h, ".codex")
	t.Setenv("CODEX_HOME", codex)
	write := func(dir, id, cwd, at, text string) {
		t.Helper()
		f := filepath.Join(claude, "projects", dir, id+".jsonl")
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":%q},"cwd":%q,"sessionId":%q}`, at, text, cwd, id)
		if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("-work-app", "app-new", "/work/app", "2026-09-20T12:00:00Z", "the newer session")
	write("-work-app", "app-old", "/work/app", "2026-09-19T12:00:00Z", "the older session")
	write("-work-other", "other-one", "/work/other", "2026-09-18T12:00:00Z", "another project")
	// a folder the system made, and a session with no folder at all
	write("-tmp", "tmp-one", "/tmp/scratch", "2026-09-21T12:00:00Z", "scratch work")
	write("-none", "none-one", "", "2026-09-21T12:00:00Z", "no folder")
	// the same project run in by a second agent: each agent's own sessions
	// are counted and listed apart
	const codexID = "019b0001-aaaa-7bbb-8ccc-000000000003"
	day := filepath.Join(codex, "sessions", "2026", "09", "22")
	if err := os.MkdirAll(day, 0o700); err != nil {
		t.Fatal(err)
	}
	codexLines := `{"timestamp":"2026-09-22T12:00:00.000Z","type":"session_meta","payload":{"id":"` + codexID + `","timestamp":"2026-09-22T12:00:00.000Z","cwd":"/work/app","originator":"codex_cli_rs","cli_version":"0.99.0","source":"cli","model_provider":"openai"}}` + "\n" +
		`{"timestamp":"2026-09-22T12:00:01.000Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"the Codex session"}]}}` + "\n" +
		`{"timestamp":"2026-09-22T12:00:01.100Z","type":"event_msg","payload":{"type":"user_message","message":"the Codex session","images":[]}}` + "\n"
	if err := os.WriteFile(filepath.Join(day, "rollout-2026-09-22T12-00-00-"+codexID+".jsonl"), []byte(codexLines), 0o600); err != nil {
		t.Fatal(err)
	}
	// sessions are read only once the reader allows it
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, All: true}
	}); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	projectRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects", nil))
	if w.Code != 200 {
		t.Fatalf("/api/projects: %d %s", w.Code, w.Body)
	}
	var out struct {
		Projects []projectJSON `json:"projects"`
		Home     string        `json:"home"`
		Reads    readsJSON     `json:"reads"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.Reads.Asked || !out.Reads.All {
		t.Errorf("reads = %+v, want the allowance this test made", out.Reads)
	}
	var real []projectJSON
	var loose *projectJSON
	for i := range out.Projects {
		if out.Projects[i].Unattributed {
			p := out.Projects[i]
			loose = &p
			continue
		}
		real = append(real, out.Projects[i])
	}
	if loose == nil || loose.Sessions != 1 || len(loose.Recent) != 1 || loose.Recent[0].ID != "none-one" || loose.Cwd != "" {
		t.Fatalf("unattributed = %+v, want the session that recorded no folder", loose)
	}
	if len(real) != 2 {
		t.Fatalf("projects = %+v, want the two real ones", real)
	}
	p := real[0]
	if p.Cwd != "/work/app" || p.Sessions != 3 {
		t.Fatalf("first project = %+v, want /work/app with 3 sessions", p)
	}
	if p.Latest.ID != codexID || p.Latest.Agent != "codex" {
		t.Errorf("latest = %+v, want the Codex session", p.Latest)
	}
	if len(p.Recent) != 3 || p.Recent[0].ID != codexID || p.Recent[1].ID != "app-new" {
		t.Errorf("recent = %+v, want all three, newest first", p.Recent)
	}
	if len(p.Agents) != 2 {
		t.Fatalf("agents = %+v, want claude and codex", p.Agents)
	}
	byAgent := map[string]projectAgentJSON{}
	for _, a := range p.Agents {
		byAgent[a.Agent] = a
	}
	if a := byAgent["claude"]; a.Count != 2 || a.Latest.ID != "app-new" || len(a.Recent) != 2 || a.Recent[1].ID != "app-old" {
		t.Errorf("claude's row = %+v, want its own 2 sessions, newest first", a)
	}
	if a := byAgent["codex"]; a.Count != 1 || a.Latest.ID != codexID || len(a.Recent) != 1 {
		t.Errorf("codex's row = %+v, want its own session", a)
	}
	if real[1].Cwd != "/work/other" {
		t.Errorf("second project = %+v, want /work/other", real[1])
	}
	if out.Home == "" {
		t.Error("no home folder for the page to show paths against")
	}
}
