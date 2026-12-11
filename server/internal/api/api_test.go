package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// TestServerFlow is the whole path a client takes against a real Postgres:
// register an account, push a project and its session, sign a second device
// in, share the project to it, take it from the inbox, and the same for a
// library item. It needs AGENTFERRY_TEST_DATABASE_URL, a database that may
// keep test rows; without it the test is skipped.
func TestServerFlow(t *testing.T) {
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
	username := "t" + hex.EncodeToString(random[:])

	// a computer signs up: the account and its first device, the token once
	var one signedIn
	w := do("POST", "/v2/accounts/register", "", map[string]any{
		"username": username, "password": "a long enough password",
		"device": map[string]any{"name": "first", "platform": "windows"},
	})
	ok(w, 200)
	decode(w, &one)
	if one.Token == "" || one.Device.ID == "" || one.Account.ID == "" {
		t.Fatalf("register = %+v", one)
	}

	w = do("GET", "/v2/me", one.Token, nil)
	ok(w, 200)
	var me struct {
		Account proto.Account `json:"account"`
		Device  proto.Device  `json:"device"`
	}
	decode(w, &me)
	if me.Account.Username != username || me.Device.ID != one.Device.ID || !me.Device.Current {
		t.Fatalf("me = %+v", me)
	}

	// what it pushes: a project and the conversation in it
	payload := json.RawMessage(`{"parts":[{"kind":"user","text":"hi"}]}`)
	w = do("POST", "/v2/sync/push", one.Token, proto.Push{
		Projects: []proto.Project{{Key: "/work/app", Name: "app", Sessions: 1, Agents: []string{"claude"}}},
		Sessions: []proto.Session{{
			Agent: "claude", Key: "s1", Project: "/work/app", Title: "hello",
			Payload: payload,
		}},
	})
	ok(w, 200)
	var pushed proto.PushResult
	decode(w, &pushed)
	if pushed.Projects != 1 || pushed.Sessions != 1 {
		t.Fatalf("push = %+v", pushed)
	}

	w = do("GET", "/v2/sync/projects", one.Token, nil)
	ok(w, 200)
	var projects struct {
		Projects []proto.Project `json:"projects"`
	}
	decode(w, &projects)
	if len(projects.Projects) != 1 || projects.Projects[0].Device != one.Device.ID {
		t.Fatalf("projects = %+v", projects.Projects)
	}

	w = do("GET", "/v2/sync/sessions?agent=claude", one.Token, nil)
	ok(w, 200)
	var sessions struct {
		Sessions []proto.Session `json:"sessions"`
	}
	decode(w, &sessions)
	if len(sessions.Sessions) != 1 || sessions.Sessions[0].Key != "s1" || len(sessions.Sessions[0].Payload) != 0 {
		t.Fatalf("listing = %+v, want the metadata without the payload", sessions.Sessions)
	}

	w = do("GET", "/v2/sync/sessions/claude/s1?device="+one.Device.ID, one.Token, nil)
	ok(w, 200)
	var oneSession struct {
		Session proto.Session `json:"session"`
	}
	decode(w, &oneSession)
	if !strings.Contains(string(oneSession.Session.Payload), `"hi"`) {
		t.Fatalf("session payload = %s", oneSession.Session.Payload)
	}

	// a second computer signs in to the same account
	var two signedIn
	w = do("POST", "/v2/accounts/login", "", map[string]any{
		"username": username, "password": "a long enough password",
		"device": map[string]any{"name": "second", "platform": "mac"},
	})
	ok(w, 200)
	decode(w, &two)
	if two.Token == one.Token || two.Device.ID == one.Device.ID {
		t.Fatalf("the second sign-in reused the first's: %+v", two)
	}

	// the user hands the first computer's project to the second
	w = do("POST", "/v2/sync/share", one.Token, proto.Share{
		Kind:          "project",
		Items:         []proto.ShareItem{{Device: one.Device.ID, Key: "/work/app"}},
		TargetDevices: []string{two.Device.ID},
	})
	ok(w, 200)
	var shared struct {
		Deliveries int `json:"deliveries"`
	}
	decode(w, &shared)
	if shared.Deliveries != 1 {
		t.Fatalf("share = %+v", shared)
	}

	w = do("GET", "/v2/sync/inbox", two.Token, nil)
	ok(w, 200)
	var inbox struct {
		Deliveries []proto.Delivery `json:"deliveries"`
	}
	decode(w, &inbox)
	if len(inbox.Deliveries) != 1 {
		t.Fatalf("inbox = %+v", inbox.Deliveries)
	}
	d := inbox.Deliveries[0]
	if d.Kind != "project" || d.Project == nil || d.Project.Key != "/work/app" ||
		len(d.Sessions) != 1 || !strings.Contains(string(d.Sessions[0].Payload), `"hi"`) {
		t.Fatalf("delivery = %+v", d)
	}

	w = do("POST", "/v2/sync/inbox/"+d.ID+"/ack", two.Token, nil)
	ok(w, 204)
	w = do("GET", "/v2/sync/inbox", two.Token, nil)
	ok(w, 200)
	decode(w, &inbox)
	if len(inbox.Deliveries) != 0 {
		t.Fatalf("inbox after ack = %+v", inbox.Deliveries)
	}

	// a skill the server keeps, handed to the second computer too
	w = do("PUT", "/v2/library/items", one.Token, proto.LibraryItem{
		Kind: "skill", Name: "brief", Version: "1",
		Payload: json.RawMessage(`{"instructions":"Be brief."}`),
	})
	ok(w, 200)
	var put struct {
		Item proto.LibraryItem `json:"item"`
	}
	decode(w, &put)
	if put.Item.ID == "" {
		t.Fatalf("library item = %+v", put.Item)
	}
	w = do("POST", "/v2/sync/share", one.Token, proto.Share{
		Kind:          "library",
		Items:         []proto.ShareItem{{Key: put.Item.ID}},
		TargetDevices: []string{two.Device.ID},
	})
	ok(w, 200)
	w = do("GET", "/v2/sync/inbox", two.Token, nil)
	ok(w, 200)
	decode(w, &inbox)
	if len(inbox.Deliveries) != 1 || inbox.Deliveries[0].Library == nil ||
		inbox.Deliveries[0].Library.Name != "brief" ||
		!strings.Contains(string(inbox.Deliveries[0].Library.Payload), "Be brief") {
		t.Fatalf("library delivery = %+v", inbox.Deliveries)
	}

	// no token, no data
	w = do("GET", "/v2/me", "", nil)
	ok(w, 401)

	// a revoked device cannot sign in with its old token
	w = do("DELETE", "/v2/devices/"+two.Device.ID, one.Token, nil)
	ok(w, 204)
	w = do("GET", "/v2/me", two.Token, nil)
	ok(w, 401)

	// and another account sees none of it
	var other signedIn
	w = do("POST", "/v2/accounts/register", "", map[string]any{
		"username": fmt.Sprintf("%s-b", username), "password": "another long password",
	})
	ok(w, 200)
	decode(w, &other)
	w = do("GET", "/v2/sync/projects", other.Token, nil)
	ok(w, 200)
	decode(w, &projects)
	if len(projects.Projects) != 0 {
		t.Fatalf("another account saw %+v", projects.Projects)
	}
}
