package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConsoleIsMountedBesideTheAPI(t *testing.T) {
	s := &Server{UI: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = rw.Write([]byte("<html>console</html>"))
	})}
	h := s.Handler()
	get := func(path string) *httptest.ResponseRecorder {
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, httptest.NewRequest(http.MethodGet, path, nil))
		return rw
	}

	if rw := get("/"); rw.Code != http.StatusOK || !strings.Contains(rw.Body.String(), "console") {
		t.Fatalf("root: %d %q", rw.Code, rw.Body.String())
	}
	if rw := get("/v2/info"); rw.Code != http.StatusOK || !strings.Contains(rw.Body.String(), `"agentferry-server"`) {
		t.Fatalf("/v2/info must stay JSON, got %d %q", rw.Code, rw.Body.String())
	}
	if rw := get("/ui/app.js"); rw.Code != http.StatusOK {
		t.Fatalf("/ui/app.js was not handed to the console: %d", rw.Code)
	}
	if rw := get("/v2/typo"); rw.Code != http.StatusNotFound {
		t.Fatalf("a mistyped API route must be a 404, not the console: %d %q", rw.Code, rw.Body.String())
	}
}
