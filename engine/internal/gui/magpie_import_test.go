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

func TestMagpieOfferOnFirstLaunch(t *testing.T) {
	h := sandboxHome(t)
	magpieFirstRun.Store(true)
	t.Cleanup(func() { magpieFirstRun.Store(false) })
	mux := http.NewServeMux()
	magpieImportRoutes(mux, pickFolder{})
	call := func(method, path, body string) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if v := call("GET", "/api/import/magpie/offer", ""); v["ask"] != false {
		t.Fatalf("no folder should not ask: %v", v)
	}
	asked := filepath.Join(settings.Dir(), "magpie-import-asked")
	if b, err := os.ReadFile(asked); err != nil || !strings.Contains(string(b), "none") {
		t.Fatalf("skipped first launch not remembered: %q %v", b, err)
	}
	os.Remove(asked)
	magpie := filepath.Join(h, ".config", "magpie")
	if err := os.MkdirAll(magpie, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(magpie, "providers.json"), []byte(`[{"id":"p1","name":"Magpie"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := call("GET", "/api/import/magpie/offer", ""); v["ask"] != true || v["shown"] == "" {
		t.Fatalf("found Magpie should ask: %v", v)
	}
	if _, err := os.Stat(filepath.Join(settings.Dir(), "providers.json")); !os.IsNotExist(err) {
		t.Fatal("the offer copied providers before the user confirmed")
	}
	if v := call("POST", "/api/import/magpie/asked", `{"choice":"later"}`); v["ok"] != true {
		t.Fatalf("later: %v", v)
	}
	if v := call("GET", "/api/import/magpie/offer", ""); v["ask"] != false {
		t.Fatalf("asked again: %v", v)
	}
}

// An install that already had settings when this process started is not a
// fresh install to whatsnew, but a Magpie folder whose import was never
// offered still gets one ask (and only one).
func TestMagpieOfferOnAnExistingInstall(t *testing.T) {
	h := sandboxHome(t)
	magpieFirstRun.Store(false)
	magpie := filepath.Join(h, ".config", "magpie")
	if err := os.MkdirAll(magpie, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(magpie, "providers.json"), []byte(`[{"id":"p1","name":"Magpie"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(settings.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings.Dir(), "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	magpieImportRoutes(mux, pickFolder{})
	call := func(method, path, body string) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if v := call("GET", "/api/import/magpie/offer", ""); v["ask"] != true || v["source"] != magpie {
		t.Fatalf("existing install should still be asked once: %v", v)
	}
	if _, err := os.Stat(filepath.Join(settings.Dir(), "providers.json")); !os.IsNotExist(err) {
		t.Fatal("the offer copied providers before the user confirmed")
	}
	if v := call("POST", "/api/import/magpie/asked", `{"choice":"import"}`); v["ok"] != true {
		t.Fatalf("import: %v", v)
	}
	if v := call("GET", "/api/import/magpie/offer", ""); v["ask"] != false {
		t.Fatalf("offered again after a choice: %v", v)
	}
}
