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
)

func writeClaudeSession(t *testing.T, claude, id, cwd string) {
	t.Helper()
	f := filepath.Join(claude, "projects", "-scan", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"user","timestamp":"2026-09-20T12:00:00Z","message":{"role":"user","content":"work here"},"cwd":%q,"sessionId":%q}`, cwd, id)
	if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTranscriptFingerprintAndNativeOrigin(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	dir := filepath.Join("/workspace", "af-fp-app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	id := "fp-one"
	writeClaudeSession(t, claude, id, dir)
	sessionsReset(t)
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	get := func(path string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.Bytes())
		}
		return w.Body.Bytes()
	}
	q := "/api/sessions/transcript?agent=claude&id=" + url.QueryEscape(id)
	var first, second struct {
		Fingerprint sessions.Fingerprint `json:"fingerprint"`
	}
	if err := json.Unmarshal(get(q), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(get(q), &second); err != nil {
		t.Fatal(err)
	}
	if first.Fingerprint.MessageCount < 1 || first.Fingerprint.ContentHash == "" || first.Fingerprint.ContentHash != second.Fingerprint.ContentHash {
		t.Fatalf("%+v %+v", first.Fingerprint, second.Fingerprint)
	}
	var list struct {
		Sessions []struct {
			ID     string `json:"id"`
			Origin string `json:"origin"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(get("/api/sessions"), &list); err != nil {
		t.Fatal(err)
	}
	var origin string
	for _, s := range list.Sessions {
		if s.ID == id {
			origin = s.Origin
		}
	}
	if origin != sessions.OriginNative {
		t.Fatalf("origin %q in %+v", origin, list.Sessions)
	}
}

func TestProjectListFoldsOneFolder(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	writeClaudeSession(t, claude, "slash-a", `C:\Work\App`)
	writeClaudeSession(t, claude, "slash-b", `C:/Work/App`)
	base := filepath.Join("/workspace", "af-same-dir")
	link := filepath.Join("/workspace", "af-same-link")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(link)
	if err := os.Symlink(base, link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Remove(link)
		os.RemoveAll(base)
	})
	writeClaudeSession(t, claude, "ino-a", base)
	writeClaudeSession(t, claude, "ino-b", link)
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
	var slash, inode *projectJSON
	for i := range body.Projects {
		p := &body.Projects[i]
		if p.Cwd == sessions.CanonicalStorePath(`C:\Work\App`) {
			slash = p
		}
		if p.Sessions == 2 && (p.Cwd == sessions.CanonicalStorePath(base) || p.Cwd == sessions.CanonicalStorePath(link)) {
			inode = p
		}
	}
	if slash == nil || slash.Sessions != 2 {
		t.Fatalf("slash forms stayed apart: %+v", body.Projects)
	}
	if inode == nil {
		t.Fatalf("a directory and its link stayed apart: %+v", body.Projects)
	}
}

func TestProjectListSplitsARepoSubdirectoryAndFoldsWSL(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	root := filepath.Join("/workspace", "af-id-root")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	cfg := "[remote \"origin\"]\n\turl = https://github.com/acme/app.git\n"
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeClaudeSession(t, claude, "root-one", root)
	writeClaudeSession(t, claude, "sub-one", sub)
	writeClaudeSession(t, claude, "wsl-win", `\\wsl$\Ubuntu\home\me\app`)
	writeClaudeSession(t, claude, "wsl-linux", "/home/me/app")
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
	var rootN, subN, wslN int
	for _, p := range body.Projects {
		switch filepath.Clean(p.Cwd) {
		case filepath.Clean(root):
			rootN = p.Sessions
		case filepath.Clean(sub):
			subN = p.Sessions
		}
		if p.Sessions == 2 && (strings.Contains(p.Cwd, "home/me/app") || strings.Contains(p.Cwd, "wsl://")) {
			wslN = p.Sessions
		}
	}
	if rootN != 1 || subN != 1 {
		t.Fatalf("repo root and subdirectory: %+v", body.Projects)
	}
	if wslN != 2 {
		t.Fatalf("wsl paths stayed apart: %+v", body.Projects)
	}
}
