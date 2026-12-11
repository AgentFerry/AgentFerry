package api

// Removals: a computer that deletes a conversation or a project tells the
// server, which drops its copy and keeps a tombstone; the account's other
// computers read the tombstones and know what to drop too. Needs a real
// Postgres, as TestServerFlow does.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

func TestTombstones(t *testing.T) {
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

	do := func(method, path, token string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var r *http.Request
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = httptest.NewRequest(method, path, bytes.NewReader(b))
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	ok := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	decode := func(w *httptest.ResponseRecorder, v any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("answer doesn't parse: %v: %s", err, w.Body)
		}
	}

	var random [4]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	username := "tomb" + hex.EncodeToString(random[:])
	var one signedIn
	w := do("POST", "/v2/accounts/register", "", map[string]any{
		"username": username, "password": "a long enough password",
		"device": map[string]any{"name": "tomb-first", "platform": "windows"},
	})
	ok(w, 200)
	decode(w, &one)

	// two conversations in one folder, both pushed
	payload := json.RawMessage(`{"parts":[{"kind":"user","text":"hi"}]}`)
	w = do("POST", "/v2/sync/push", one.Token, proto.Push{
		Projects: []proto.Project{{Key: "/work/app", Name: "app", Sessions: 2, Agents: []string{"claude"}}},
		Sessions: []proto.Session{
			{Agent: "claude", Key: "s1", Project: "/work/app", Title: "one", Payload: payload},
			{Agent: "claude", Key: "s2", Project: "/work/app", Title: "two", Payload: payload},
		},
	})
	ok(w, 200)
	before := time.Now().Add(-time.Minute)

	// one conversation removed: gone from the account, and a tombstone kept
	w = do("POST", "/v2/sync/push", one.Token, map[string]any{
		"removed": []proto.Removed{{Kind: "session", Key: "claude:s1"}},
	})
	ok(w, 200)
	var removed proto.PushResult
	decode(w, &removed)
	if removed.Removed != 1 {
		t.Fatalf("removal = %+v", removed)
	}

	w = do("GET", "/v2/sync/sessions?agent=claude", one.Token, nil)
	ok(w, 200)
	var sessions struct {
		Sessions []proto.Session `json:"sessions"`
	}
	decode(w, &sessions)
	if len(sessions.Sessions) != 1 || sessions.Sessions[0].Key != "s2" {
		t.Fatalf("sessions after the removal = %+v", sessions.Sessions)
	}

	w = do("GET", "/v2/sync/tombstones", one.Token, nil)
	ok(w, 200)
	var listed struct {
		Tombstones []proto.Tombstone `json:"tombstones"`
	}
	decode(w, &listed)
	if len(listed.Tombstones) != 1 {
		t.Fatalf("tombstones = %+v", listed.Tombstones)
	}
	tomb := listed.Tombstones[0]
	if tomb.Kind != "session" || tomb.Key != "claude:s1" || tomb.Device != "tomb-first" {
		t.Fatalf("tombstone = %+v", tomb)
	}

	// the folder removed too; since the first removal both are listed
	w = do("POST", "/v2/sync/push", one.Token, map[string]any{
		"removed": []proto.Removed{{Kind: "project", Key: "/work/app"}},
	})
	ok(w, 200)
	w = do("GET", "/v2/sync/projects", one.Token, nil)
	ok(w, 200)
	var projects struct {
		Projects []proto.Project `json:"projects"`
	}
	decode(w, &projects)
	if len(projects.Projects) != 0 {
		t.Fatalf("projects after the removal = %+v", projects.Projects)
	}
	w = do("GET", "/v2/sync/tombstones?since="+before.UTC().Format(time.RFC3339), one.Token, nil)
	ok(w, 200)
	decode(w, &listed)
	if len(listed.Tombstones) != 2 {
		t.Fatalf("tombstones since %v = %+v", before, listed.Tombstones)
	}
	seen := map[string]bool{}
	for _, t := range listed.Tombstones {
		seen[t.Kind+"|"+t.Key] = true
	}
	if !seen["session|claude:s1"] || !seen["project|/work/app"] {
		t.Fatalf("tombstones = %+v", listed.Tombstones)
	}

	// a since after them lists none, and one that isn't a time is refused
	w = do("GET", "/v2/sync/tombstones?since="+time.Now().Add(time.Hour).UTC().Format(time.RFC3339), one.Token, nil)
	ok(w, 200)
	decode(w, &listed)
	if len(listed.Tombstones) != 0 {
		t.Fatalf("tombstones after now = %+v", listed.Tombstones)
	}
	ok(do("GET", "/v2/sync/tombstones?since=yesterday", one.Token, nil), 400)

	// another account sees none of it
	var other signedIn
	w = do("POST", "/v2/accounts/register", "", map[string]any{
		"username": username + "b", "password": "a long enough password",
		"device": map[string]any{"name": "tomb-second", "platform": "linux"},
	})
	ok(w, 200)
	decode(w, &other)
	w = do("GET", "/v2/sync/tombstones", other.Token, nil)
	ok(w, 200)
	decode(w, &listed)
	if len(listed.Tombstones) != 0 {
		t.Fatalf("another account's tombstones = %+v", listed.Tombstones)
	}
}
