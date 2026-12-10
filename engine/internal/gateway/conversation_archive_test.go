package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func archiveDo(h http.Handler, method, path, from, secret, body string) *httptest.ResponseRecorder {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.RemoteAddr = from
	if secret != "" {
		r.Header.Set("Authorization", "Bearer "+secret)
	}
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// A conversation pushed from one computer is kept under the gateway key's
// user, read back by that key and by this computer, and by no other key;
// this computer's own list is every user's.
func TestConversationArchiveOneUserPerKey(t *testing.T) {
	fresh(t)
	h := New().Handler()
	_, secrets := newCaller(t, "alice", "bob")
	const there = "192.0.2.7:4000"
	const here = "127.0.0.1:4000"
	alice, bob := secrets[0], secrets[1]
	body := `{"version":1,"agent":"claude","id":"s1","title":"Fix the build",` +
		`"parts":[{"role":"user","kind":"text","text":"hello"},{"role":"assistant","kind":"text","text":"hi"}]}`

	w := archiveDo(h, "POST", ArchivePushPath, there, alice, body)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"added":true`) {
		t.Fatalf("the push: %d %.300s", w.Code, w.Body)
	}
	w = archiveDo(h, "POST", ArchivePushPath, there, alice, body)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"added":false`) {
		t.Errorf("the same push again: %d %.300s", w.Code, w.Body)
	}

	// alice's own
	w = archiveDo(h, "GET", ArchiveSessionsPath, there, alice, "")
	var list struct {
		User     string `json:"user"`
		All      bool   `json:"all"`
		Sessions []struct {
			User, Agent, ID, Title string
			Parts                  int
		} `json:"sessions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != http.StatusOK {
		t.Fatalf("the listing: %d %.300s", w.Code, w.Body)
	}
	if list.User != "alice" || list.All || len(list.Sessions) != 1 ||
		list.Sessions[0].ID != "s1" || list.Sessions[0].Parts != 2 {
		t.Errorf("alice's listing: %+v", list)
	}
	// bob's is empty, and alice's session isn't his to read
	w = archiveDo(h, "GET", ArchiveSessionsPath, there, bob, "")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"s1"`) {
		t.Errorf("bob's listing: %d %.300s", w.Code, w.Body)
	}
	w = archiveDo(h, "GET", "/v1/agentferry/archive/session/claude/s1", there, bob, "")
	if w.Code != http.StatusNotFound {
		t.Errorf("bob read alice's session: %d %.300s", w.Code, w.Body)
	}

	// this computer, with no key, sees every user's, and reads it
	w = archiveDo(h, "GET", ArchiveSessionsPath, here, "", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"all":true`) || !strings.Contains(w.Body.String(), `"s1"`) {
		t.Errorf("the server's own listing: %d %.300s", w.Code, w.Body)
	}
	w = archiveDo(h, "GET", "/v1/agentferry/archive/session/claude/s1", here, "", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "hello") {
		t.Errorf("the server's own read: %d %.300s", w.Code, w.Body)
	}
	// a push from this computer with no key has no user: refused
	w = archiveDo(h, "POST", ArchivePushPath, here, "", body)
	if w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
		t.Errorf("a push with no key: %d %.300s", w.Code, w.Body)
	}

	// the users' folders
	w = archiveDo(h, "GET", ArchiveUsersPath, there, alice, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"alice"`) || strings.Contains(w.Body.String(), `"bob"`) {
		t.Errorf("alice's folders: %d %.300s", w.Code, w.Body)
	}
	w = archiveDo(h, "GET", ArchiveUsersPath, here, "", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"alice"`) {
		t.Errorf("the server's folders: %d %.300s", w.Code, w.Body)
	}

	// only alice's key removes it
	if w = archiveDo(h, "DELETE", "/v1/agentferry/archive/session/claude/s1", there, bob, ""); w.Code != http.StatusNotFound {
		t.Errorf("bob removed alice's session: %d %.300s", w.Code, w.Body)
	}
	if w = archiveDo(h, "DELETE", "/v1/agentferry/archive/session/claude/s1", there, alice, ""); w.Code != http.StatusOK {
		t.Errorf("alice's delete: %d %.300s", w.Code, w.Body)
	}
	if w = archiveDo(h, "GET", "/v1/agentferry/archive/session/claude/s1", there, alice, ""); w.Code != http.StatusNotFound {
		t.Errorf("the session after the delete: %d %.300s", w.Code, w.Body)
	}
}
