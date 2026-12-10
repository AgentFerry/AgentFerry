package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// TestGoldenClients is the compatibility matrix in one place: the payloads an
// older client and a current one send (testdata/golden) must both be taken by
// this server, each answered with the protocol it negotiated, and a client
// below AGENTFERRY_MIN_CLIENT must still read but never write. It needs a real
// Postgres, as TestServerFlow does.
func TestGoldenClients(t *testing.T) {
	url := os.Getenv("AGENTFERRY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set AGENTFERRY_TEST_DATABASE_URL to run against Postgres")
	}
	ctx := context.Background()
	pg, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	h := (&Server{Store: pg, Registration: true, MaxPush: 4 << 20}).Handler()

	type headers map[string]string
	do := func(hd http.Handler, method, path, token string, body []byte, hs headers) *httptest.ResponseRecorder {
		t.Helper()
		var r *http.Request
		if body != nil {
			r = httptest.NewRequest(method, path, bytes.NewReader(body))
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range hs {
			r.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		hd.ServeHTTP(rec, r)
		return rec
	}
	expect := func(rec *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if rec.Code != code {
			t.Fatalf("%s: %d %s", what, rec.Code, rec.Body.String())
		}
	}

	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	name := "golden" + hex.EncodeToString(b[:])
	var one signedIn
	rec := do(h, "POST", "/v2/accounts/register", "", []byte(`{"username":"`+name+`","password":"a long enough password","device":{"name":"golden","platform":"linux"}}`), nil)
	expect(rec, http.StatusOK, "register")
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}

	golden := func(file string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("testdata", "golden", file))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	// a protocol 1 client: taken, and answered in the protocol it named
	rec = do(h, "POST", "/v2/sync/push", one.Token, golden("push-v1.json"), headers{
		"X-AgentFerry-Client": "0.9.0", "X-AgentFerry-Protocol": "1",
		"X-AgentFerry-Features": "sync,share,not-a-feature",
	})
	expect(rec, http.StatusOK, "protocol 1 push")
	if got := rec.Header().Get("X-AgentFerry-Protocol"); got != "1" {
		t.Fatalf("protocol 1 push negotiated %q, want 1", got)
	}
	if got := rec.Header().Get("X-AgentFerry-Features"); got != "sync,share" {
		t.Fatalf("protocol 1 push features %q, want sync,share", got)
	}

	// a protocol 2 client, with fields the 1 client never sent
	rec = do(h, "POST", "/v2/sync/push", one.Token, golden("push-v2.json"), headers{
		"X-AgentFerry-Client": "0.1.0", "X-AgentFerry-Protocol": "2",
		"X-AgentFerry-Features": "library,sync",
	})
	expect(rec, http.StatusOK, "protocol 2 push")
	if got := rec.Header().Get("X-AgentFerry-Protocol"); got != "2" {
		t.Fatalf("protocol 2 push negotiated %q, want 2", got)
	}

	// both are listed, each with the payload it was pushed with
	rec = do(h, "GET", "/v2/sync/sessions", one.Token, nil, nil)
	expect(rec, http.StatusOK, "sessions")
	var listed struct {
		Sessions []proto.Session `json:"sessions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	byKey := map[string]proto.Session{}
	for _, s := range listed.Sessions {
		byKey[s.Key] = s
	}
	for key, redacted := range map[string]bool{"golden-v1": false, "golden-v2": true} {
		s, ok := byKey[key]
		if !ok {
			t.Fatalf("golden session %q was not listed: %+v", key, listed.Sessions)
		}
		if s.Bytes == 0 || s.Redacted != redacted {
			t.Fatalf("golden session %q = %+v", key, s)
		}
		// the payload is handed back whole when the session is read
		rec = do(h, "GET", "/v2/sync/sessions/claude/"+key, one.Token, nil, nil)
		expect(rec, http.StatusOK, "session "+key)
		var whole struct {
			Session proto.Session `json:"session"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &whole); err != nil {
			t.Fatal(err)
		}
		if len(whole.Session.Payload) == 0 {
			t.Fatalf("golden session %q came back without its payload", key)
		}
	}
	rec = do(h, "GET", "/v2/sync/projects", one.Token, nil, nil)
	expect(rec, http.StatusOK, "projects")
	var projects struct {
		Projects []proto.Project `json:"projects"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &projects); err != nil {
		t.Fatal(err)
	}
	if len(projects.Projects) != 2 {
		t.Fatalf("projects = %+v", projects.Projects)
	}

	// the same store, with a floor above the old client: writes are refused
	// with 426, reads go on
	strict := (&Server{Store: pg, Registration: true, MaxPush: 4 << 20, MinClient: "1.0.0"}).Handler()
	old := headers{"X-AgentFerry-Client": "0.9.0"}
	expect(do(strict, "POST", "/v2/sync/push", one.Token, golden("push-v1.json"), old), http.StatusUpgradeRequired, "old client push")
	expect(do(strict, "GET", "/v2/sync/sessions", one.Token, nil, old), http.StatusOK, "old client read")
}
