package gui

// The Sessions page's Storage dialog: the folders an agent's sessions are
// read from, why, and the folder the user names in their place
// (session_stores.go, sessions/stores.go).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

func TestSessionStoresRoutes(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	write := func(dir, id, cwd string) {
		t.Helper()
		f := filepath.Join(dir, "projects", "-work-app", id+".jsonl")
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf(`{"type":"user","timestamp":"2026-09-20T12:00:00Z","message":{"role":"user","content":"hello"},"cwd":%q,"sessionId":%q}`, cwd, id)
		if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(claude, "in-default", "/work/app")

	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, All: true}
	}); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	t.Cleanup(func() { _ = settings.SetSessionStores("claude", nil) })

	mux := http.NewServeMux()
	sessionStoreRoutes(mux, folderOnly{})
	get := func() map[string]storeAgentJSON {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/session-stores", nil))
		if w.Code != 200 {
			t.Fatalf("GET /api/session-stores: %d %s", w.Code, w.Body)
		}
		var out struct {
			Agents []storeAgentJSON `json:"agents"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		rows := map[string]storeAgentJSON{}
		for _, a := range out.Agents {
			rows[a.Agent] = a
		}
		return rows
	}
	post := func(agent string, dirs []string) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"agent": agent, "dirs": dirs})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/session-stores", strings.NewReader(string(b))))
		return w
	}
	ids := func() map[string]bool {
		t.Helper()
		out := map[string]bool{}
		for _, s := range sessions.List(sessions.All) {
			if s.Agent == "claude" {
				out[s.ID] = true
			}
		}
		return out
	}

	// the agent's own chain: its variable names the folder, and that folder
	// is also where its own resolution would look
	rows := get()
	c, ok := rows["claude"]
	if !ok {
		t.Fatalf("no claude row: %+v", rows)
	}
	if !c.Several || c.Overridden {
		t.Errorf("claude = %+v, want several folders, none named by the user", c)
	}
	if len(c.Roots) != 1 || filepath.Clean(c.Roots[0]) != filepath.Clean(claude) {
		t.Errorf("roots = %v, want %s", c.Roots, claude)
	}
	if len(c.Defaults) != 1 || filepath.Clean(c.Defaults[0]) != filepath.Clean(claude) {
		t.Errorf("defaults = %v, want %s", c.Defaults, claude)
	}
	if len(c.Sources) != 1 || c.Sources[0].Kind != "variable" || c.Sources[0].Var != "CLAUDE_CONFIG_DIR" || !c.Sources[0].Exists {
		t.Errorf("sources = %+v, want CLAUDE_CONFIG_DIR's existing folder", c.Sources)
	}
	if !ids()["in-default"] {
		t.Fatalf("claude sessions = %v, want the default folder's", ids())
	}

	// a folder the user names replaces it: the listing reads that one
	moved := filepath.Join(h, "moved", "claude-store")
	write(moved, "in-moved", "/work/elsewhere")
	if w := post("claude", []string{moved}); w.Code != 200 {
		t.Fatalf("POST: %d %s", w.Code, w.Body)
	}
	got := ids()
	if !got["in-moved"] || got["in-default"] {
		t.Fatalf("after naming %s: sessions = %v, want only its own", moved, got)
	}
	c = get()["claude"]
	if !c.Overridden {
		t.Errorf("claude = %+v, want marked as named by the user", c)
	}
	if len(c.Roots) != 1 || filepath.Clean(c.Roots[0]) != filepath.Clean(moved) {
		t.Errorf("roots = %v, want %s", c.Roots, moved)
	}
	if len(c.Defaults) != 1 || filepath.Clean(c.Defaults[0]) != filepath.Clean(claude) {
		t.Errorf("defaults = %v, want the agent's own %s still told", c.Defaults, claude)
	}
	if len(c.Sources) != 2 || c.Sources[0].Kind != "setting" || c.Sources[0].Path != moved {
		t.Errorf("sources = %+v, want the named folder first, the agent's own after", c.Sources)
	}

	// empty folders puts the agent's own resolution back
	if w := post("claude", nil); w.Code != 200 {
		t.Fatalf("POST empty: %d %s", w.Code, w.Body)
	}
	if got := ids(); !got["in-default"] || got["in-moved"] {
		t.Fatalf("after resetting: sessions = %v, want the default folder's again", got)
	}
	if get()["claude"].Overridden {
		t.Error("still marked as named by the user after resetting")
	}

	// a folder that is not absolute is refused, and changes nothing
	if w := post("claude", []string{"relative/folder"}); w.Code == 200 {
		t.Fatalf("a relative folder was taken: %s", w.Body)
	}
	if get()["claude"].Overridden {
		t.Error("a refused folder was kept")
	}
}
