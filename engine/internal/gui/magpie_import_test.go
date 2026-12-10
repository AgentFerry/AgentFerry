package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/settings"
)

// Settings › Sync's From Magpie: the preview writes nothing, the run brings
// the folder in, and a second look says there is nothing left to bring.
func TestMagpieImportRoutes(t *testing.T) {
	sandboxHome(t)
	src := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("providers.json", `[{"id":"p1","name":"Magpie's"}]`)
	write("memory/m1.md", "a memory")

	mux := http.NewServeMux()
	magpieImportRoutes(mux, pickFolder{dir: src})
	call := func(method, path, body string, code int) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// nothing in the sandbox's home: not found, and not an error
	if v := call("GET", "/api/import/magpie", "", 200); v["found"] != false || v["error"] != nil {
		t.Fatalf("before: %v", v)
	}
	// the picker names a folder
	if v := call("POST", "/api/import/magpie/choose", `{"from":""}`, 200); v["found"] != true || v["source"] != src {
		t.Fatalf("chosen: %v", v)
	}
	// preview writes nothing
	p := call("POST", "/api/import/magpie/preview", `{"from":"`+filepath.ToSlash(src)+`"}`, 200)
	if p["added"] == nil || p["added"].(float64) < 2 {
		t.Fatalf("preview: %v", p)
	}
	if _, err := os.Stat(filepath.Join(settings.Dir(), "providers.json")); !os.IsNotExist(err) {
		t.Fatal("preview wrote providers.json")
	}
	// the run brings them in
	r := call("POST", "/api/import/magpie/run", `{"from":"`+filepath.ToSlash(src)+`"}`, 200)
	if r["added"].(float64) < 2 {
		t.Fatalf("run: %v", r)
	}
	if b, err := os.ReadFile(filepath.Join(settings.Dir(), "memory", "m1.md")); err != nil || string(b) != "a memory" {
		t.Fatalf("memory = %q, %v", b, err)
	}
	// and a second look has nothing to add
	again := call("POST", "/api/import/magpie/preview", `{"from":"`+filepath.ToSlash(src)+`"}`, 200)
	if again["added"].(float64) != 0 || again["kept"].(float64) == 0 {
		t.Fatalf("again: %v", again)
	}
}
