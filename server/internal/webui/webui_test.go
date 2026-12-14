package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rw := httptest.NewRecorder()
	Handler().ServeHTTP(rw, httptest.NewRequest(http.MethodGet, path, nil))
	return rw
}

func TestConsoleAtRoot(t *testing.T) {
	rw := get(t, "/")
	if rw.Code != http.StatusOK {
		t.Fatalf("status = %d", rw.Code)
	}
	if ct := rw.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content type = %q", ct)
	}
	body := rw.Body.String()
	for _, want := range []string{"<title>AgentFerry Server</title>", `/ui/app.js`, `/ui/app.css`, `/ui/mark.svg`} {
		if !strings.Contains(body, want) {
			t.Fatalf("index is missing %q", want)
		}
	}
	csp := rw.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP %q is missing %q", csp, want)
		}
	}
	if rw.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options = %q", rw.Header().Get("X-Frame-Options"))
	}
	if rw.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("Cache-Control = %q", rw.Header().Get("Cache-Control"))
	}
}

func TestStaticFiles(t *testing.T) {
	cases := map[string]string{
		"/ui/app.css":  "text/css",
		"/ui/app.js":   "text/javascript",
		"/ui/mark.svg": "image/svg+xml",
	}
	for path, want := range cases {
		rw := get(t, path)
		if rw.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", path, rw.Code)
		}
		if ct := rw.Header().Get("Content-Type"); !strings.HasPrefix(ct, want) {
			t.Fatalf("%s: content type = %q, want %q", path, ct, want)
		}
		if rw.Body.Len() == 0 {
			t.Fatalf("%s is empty", path)
		}
	}
}

func TestOnlyTheConsoleIsServed(t *testing.T) {
	for _, path := range []string{"/v2/typo", "/ui/../app.js", "/ui/nope", "/index.html"} {
		rw := get(t, path)
		if rw.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", path, rw.Code)
		}
		if got := rw.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("%s: missing nosniff", path)
		}
	}
}

func TestIndexHasNoInlineScript(t *testing.T) {
	body := get(t, "/").Body.String()
	if strings.Contains(body, "<script>") || strings.Contains(body, "onclick=") {
		t.Fatalf("the console must work under script-src 'self': %s", body)
	}
}
