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
	"testing"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// TestSharePreview is what a share would hand each computer and what it
// meets there, before anything is delivered. It needs a real Postgres, as
// TestServerFlow does.
func TestSharePreview(t *testing.T) {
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
	expect := func(w *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("%s: %d %s", what, w.Code, w.Body.String())
		}
	}

	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	name := "pv" + hex.EncodeToString(b[:])

	var one signedIn
	w := do("POST", "/v2/accounts/register", "", map[string]any{
		"username": name, "password": "a long enough password",
		"device": map[string]any{"name": "one", "platform": "windows"},
	})
	expect(w, http.StatusOK, "register")
	if err := json.Unmarshal(w.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}

	// the first computer's project and its conversation
	payload := json.RawMessage(`{"parts":[{"kind":"user","text":"hi"}]}`)
	expect(do("POST", "/v2/sync/push", one.Token, proto.Push{
		Projects: []proto.Project{{Key: "/work/app", Name: "app", Sessions: 1}},
		Sessions: []proto.Session{{Agent: "claude", Key: "s1", Project: "/work/app", Title: "hello", Payload: payload}},
	}), http.StatusOK, "push one")

	// the second computer has a project of the same name under another
	// folder, and a conversation of the same key: both are conflicts
	var two signedIn
	w = do("POST", "/v2/accounts/login", "", map[string]any{
		"username": name, "password": "a long enough password",
		"device": map[string]any{"name": "two", "platform": "mac"},
	})
	expect(w, http.StatusOK, "second signs in")
	if err := json.Unmarshal(w.Body.Bytes(), &two); err != nil {
		t.Fatal(err)
	}
	expect(do("POST", "/v2/sync/push", two.Token, proto.Push{
		Projects: []proto.Project{{Key: "/home/me/app", Name: "app", Sessions: 1}},
		Sessions: []proto.Session{{Agent: "claude", Key: "s1", Project: "/home/me/app", Title: "old", Payload: payload}},
	}), http.StatusOK, "push two")

	// previewed: one conversation, its bytes, and both collisions
	w = do("POST", "/v2/sync/share/preview", one.Token, proto.Preview{
		Kind:          "project",
		Items:         []proto.ShareItem{{Device: one.Device.ID, Key: "/work/app"}},
		TargetDevices: []string{two.Device.ID},
	})
	expect(w, http.StatusOK, "preview")
	var pv struct {
		Devices []proto.PreviewDevice `json:"devices"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pv); err != nil {
		t.Fatal(err)
	}
	if len(pv.Devices) != 1 || pv.Devices[0].DeviceID != two.Device.ID {
		t.Fatalf("preview = %+v", pv.Devices)
	}
	d := pv.Devices[0]
	if d.Sessions != 1 || d.Bytes == 0 || len(d.Items) != 1 {
		t.Fatalf("preview device = %+v", d)
	}
	it := d.Items[0]
	if it.Sessions != 1 || it.Bytes == 0 || it.Replace != 1 || len(it.Conflicts) < 1 {
		t.Fatalf("preview item = %+v", it)
	}

	// nothing was delivered by the preview
	w = do("GET", "/v2/sync/inbox", two.Token, nil)
	expect(w, http.StatusOK, "inbox after preview")
	var inbox struct {
		Deliveries []proto.Delivery `json:"deliveries"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &inbox); err != nil {
		t.Fatal(err)
	}
	if len(inbox.Deliveries) != 0 {
		t.Fatalf("a preview delivered %+v", inbox.Deliveries)
	}

	// the same item as its target would take it now
	expect(do("POST", "/v2/sync/share", one.Token, proto.Share{
		Kind:          "project",
		Items:         []proto.ShareItem{{Device: one.Device.ID, Key: "/work/app"}},
		TargetDevices: []string{two.Device.ID},
	}), http.StatusOK, "share")
	w = do("GET", "/v2/sync/inbox", two.Token, nil)
	expect(w, http.StatusOK, "inbox")
	if err := json.Unmarshal(w.Body.Bytes(), &inbox); err != nil {
		t.Fatal(err)
	}
	if len(inbox.Deliveries) != 1 {
		t.Fatalf("inbox = %+v", inbox.Deliveries)
	}
	delivery := inbox.Deliveries[0]
	w = do("GET", "/v2/sync/inbox/"+delivery.ID+"/preview", two.Token, nil)
	expect(w, http.StatusOK, "delivery preview")
	var dp struct {
		Preview proto.PreviewDevice `json:"preview"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &dp); err != nil {
		t.Fatal(err)
	}
	if dp.Preview.Conflict < 1 || len(dp.Preview.Items) != 1 || dp.Preview.Items[0].Replace != 1 {
		t.Fatalf("delivery preview = %+v", dp.Preview)
	}
}
