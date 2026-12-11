package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/projectfork"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

func TestProjectSessionsRevIgnoresARename(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	dir := t.TempDir()
	id := "rev-one"
	f := filepath.Join(claude, "projects", "-rev", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"user","timestamp":"2026-09-20T12:00:00Z","message":{"role":"user","content":"work here"},"cwd":%q,"sessionId":%q}`, dir, id)
	if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	list := sessions.List(sessions.All)
	got := projectSessions(list, dir, "claude")
	if len(got) != 1 || got[0].Rev == "" {
		t.Fatalf("%+v", got)
	}
	earlier := got[0]
	earlier.Title = "Earlier"
	earlier.At = got[0].At.Add(time.Hour)
	later := got[0]
	later.Title = "Later"
	later.At = got[0].At.Add(2 * time.Hour)
	if kind := projectfork.ClassifySessions([]projectfork.FerrySession{got[0]}, []projectfork.FerrySession{got[0]}, []projectfork.FerrySession{earlier}, []projectfork.FerrySession{later}); kind != "meta" {
		t.Fatalf("kind %s rev %s", kind, got[0].Rev)
	}
	wins := projectfork.MetaWinners([]projectfork.FerrySession{got[0]}, []projectfork.FerrySession{got[0]}, []projectfork.FerrySession{earlier}, []projectfork.FerrySession{later})
	if len(wins) != 1 || wins[0].Title != "Later" || wins[0].Other != "Earlier" {
		t.Fatalf("%+v", wins)
	}
}

func TestWinningTitleShowsOnTheProjectRow(t *testing.T) {
	dir := t.TempDir()
	if err := projectfork.SaveLinkForTest(dir, projectfork.Link{
		From: "claude", To: "kimi", Bidirectional: true,
		Meta: []projectfork.MetaWin{{ID: "s-1", Title: "Later", Other: "Earlier"}},
	}); err != nil {
		t.Fatal(err)
	}
	s := sessions.Session{Agent: "claude", ID: "s-1", Title: "Earlier"}
	p := projectJSON{Latest: projectSession(s), Recent: []projectSessionJSON{projectSession(s)}}
	applyWinningTitles(dir, &p)
	if p.Latest.Title != "Later" || p.Recent[0].Title != "Later" {
		t.Fatalf("%+v", p)
	}
	if s.Title != "Earlier" {
		t.Fatal("the session file title was changed")
	}
}

func TestProjectListShowsSyncArrows(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	dir := filepath.Join("/workspace", "af-arrow")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	id := "arrow-1"
	f := filepath.Join(claude, "projects", "-arrow", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"user","timestamp":"2026-09-20T12:00:00Z","message":{"role":"user","content":"work here"},"cwd":%q,"sessionId":%q}`, dir, id)
	if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kimiHome := filepath.Join(h, ".kimi-code")
	t.Setenv("KIMI_CODE_HOME", kimiHome)
	kid := "kimi-arrow"
	wire := filepath.Join(kimiHome, "sessions", "slug", kid, "agents", "main", "wire.jsonl")
	if err := os.MkdirAll(filepath.Dir(wire), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wire, []byte(`{"type":"turn.prompt","time":1710000000000,"origin":{"kind":"user"}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state := fmt.Sprintf(`{"title":"Copied","cwd":%q,"createdAt":"2026-09-20T12:00:00Z"}`, dir)
	if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(wire))), "state.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := projectfork.SaveLinkForTest(dir, projectfork.Link{
		From: "claude", To: "kimi", Bidirectional: true,
		Source: projectfork.Side{Items: []projectfork.SideItem{{ID: id}}},
		Target: projectfork.Side{Items: []projectfork.SideItem{{ID: kid}}},
	}); err != nil {
		t.Fatal(err)
	}
	sessionsReset(t)
	mux := http.NewServeMux()
	projectRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/projects", nil))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.Bytes())
	}
	var body struct {
		Projects []projectJSON `json:"projects"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var found *projectJSON
	for i := range body.Projects {
		if filepath.Clean(body.Projects[i].Cwd) == filepath.Clean(dir) {
			found = &body.Projects[i]
		}
	}
	arrows := map[string]string{}
	if found != nil {
		note := func(j projectSessionJSON) {
			if j.ID != "" {
				arrows[j.Agent+"/"+j.ID] = j.Arrow
			}
		}
		note(found.Latest)
		for _, j := range found.Recent {
			note(j)
		}
		for _, a := range found.Agents {
			note(a.Latest)
			for _, j := range a.Recent {
				note(j)
			}
		}
	}
	if arrows["claude/"+id] != "out" || arrows["kimi/"+kid] != "in" || found == nil || found.Fidelity != sessions.LevelFull {
		t.Fatalf("arrows %v project %+v", arrows, found)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/projects/fidelity", strings.NewReader(`{"cwd":"`+dir+`","fidelity":0}`))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("fidelity %d %s", w.Code, w.Body.Bytes())
	}
	if n, ok := sessions.ProjectFidelity(dir); !ok || n != 0 {
		t.Fatalf("saved %d %v", n, ok)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agentferry", "level")); !os.IsNotExist(err) {
		t.Fatal("the level file was written into the project")
	}
}

func TestProjectListNamesTheFolder(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	dir := filepath.Join("/workspace", "af-proj-app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	id := "name-one"
	f := filepath.Join(claude, "projects", "-app", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"user","timestamp":"2026-09-20T12:00:00Z","message":{"role":"user","content":"work here"},"cwd":%q,"sessionId":%q}`, dir, id)
	if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sessionsReset(t)
	mux := http.NewServeMux()
	projectRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/projects", nil))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.Bytes())
	}
	var body struct {
		Projects []projectJSON `json:"projects"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var found *projectJSON
	for i := range body.Projects {
		if filepath.Clean(body.Projects[i].Cwd) == filepath.Clean(dir) {
			found = &body.Projects[i]
		}
	}
	if found == nil || found.Name != "af-proj-app" || found.Latest.Title == "Later" {
		t.Fatalf("%+v", body.Projects)
	}
	if err := projectfork.SaveLinkForTest(dir, projectfork.Link{
		Meta: []projectfork.MetaWin{{ID: id, Title: "Later", Other: found.Latest.Title}},
	}); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/projects", nil))
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	found = nil
	for i := range body.Projects {
		if filepath.Clean(body.Projects[i].Cwd) == filepath.Clean(dir) {
			found = &body.Projects[i]
		}
	}
	if found == nil || found.Latest.Title != "Later" {
		t.Fatalf("winning title did not reach the project list: %+v", body.Projects)
	}
	raw, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "Later") {
		t.Fatal("the session file was rewritten")
	}
}
