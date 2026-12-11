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
	"testing"

	"github.com/agentferry/agentferry/server/internal/password"
	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// The administrator's routes, against a real Postgres, as TestServerFlow is:
// AGENTFERRY_TEST_DATABASE_URL names a database that may keep test rows.
func TestAdminAccounts(t *testing.T) {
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
	h := (&Server{Store: pg, Registration: true, MaxPush: 4 << 20, Version: "test", MinClient: "0.1.0"}).Handler()

	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(b[:])
	adminName := "adm" + suffix
	memberName := "mem" + suffix

	do := func(method, path, token string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var r *http.Request
		if body != nil {
			js, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = httptest.NewRequest(method, path, bytes.NewReader(js))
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

	// an administrator, made directly: the env bootstrap is tested below
	hash, err := password.Hash("admin-password-1")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pg.CreateAccount(ctx, adminName, "Admin", hash)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.SetAccountAdmin(ctx, admin.ID, true); err != nil {
		t.Fatal(err)
	}
	w := do("POST", "/v2/accounts/login", "", proto.Login{
		Username: adminName, Password: "admin-password-1", Device: proto.Device{Name: "admin-box"},
	})
	expect(w, http.StatusOK, "admin signs in")
	var adminIn signedIn
	if err := json.Unmarshal(w.Body.Bytes(), &adminIn); err != nil {
		t.Fatal(err)
	}
	if !adminIn.Account.Admin {
		t.Fatal("the sign-in answer does not say the account is an administrator")
	}
	token := adminIn.Token

	// creating a member
	w = do("POST", "/v2/admin/accounts", token, map[string]any{
		"username": memberName, "password": "member-password-1", "display_name": "Member",
	})
	expect(w, http.StatusOK, "admin makes a member")
	var made struct {
		Account proto.Account `json:"account"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	memberID := made.Account.ID
	if memberID == "" || made.Account.Admin {
		t.Fatalf("the member answer is %+v", made.Account)
	}

	// listed, and the action written down
	w = do("GET", "/v2/admin/accounts", token, nil)
	expect(w, http.StatusOK, "admin lists accounts")
	var listed struct {
		Accounts []proto.Account `json:"accounts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range listed.Accounts {
		if a.ID == memberID {
			found = true
		}
	}
	if !found {
		t.Fatal("the made member is not in the list")
	}
	w = do("GET", "/v2/admin/accounts/"+memberID+"/audit", token, nil)
	expect(w, http.StatusOK, "admin reads the member's audit log")
	var audit struct {
		Events []proto.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &audit); err != nil {
		t.Fatal(err)
	}
	if len(audit.Events) == 0 || audit.Events[0].Action != "account.create" {
		t.Fatalf("the create is not in the audit log: %+v", audit.Events)
	}

	// the member signs in, and may not use the administrator's routes
	w = do("POST", "/v2/accounts/login", "", proto.Login{
		Username: memberName, Password: "member-password-1", Device: proto.Device{Name: "member-box"},
	})
	expect(w, http.StatusOK, "member signs in")
	var memberIn signedIn
	if err := json.Unmarshal(w.Body.Bytes(), &memberIn); err != nil {
		t.Fatal(err)
	}
	expect(do("GET", "/v2/admin/accounts", memberIn.Token, nil), http.StatusForbidden, "member lists accounts")

	// the administrator looks at the member's projects (an audited read)
	expect(do("GET", "/v2/admin/accounts/"+memberID+"/projects", token, nil), http.StatusOK, "admin reads projects")
	w = do("GET", "/v2/admin/accounts/"+memberID+"/audit", token, nil)
	if err := json.Unmarshal(w.Body.Bytes(), &audit); err != nil {
		t.Fatal(err)
	}
	if len(audit.Events) == 0 || audit.Events[0].Action != "admin.view.projects" {
		t.Fatalf("the view is not in the audit log: %+v", audit.Events)
	}

	// a new password, then the old one stops working
	expect(do("POST", "/v2/admin/accounts/"+memberID+"/password", token, map[string]any{
		"password": "member-password-2",
	}), http.StatusNoContent, "admin resets the password")
	expect(do("POST", "/v2/accounts/login", "", proto.Login{
		Username: memberName, Password: "member-password-1",
	}), http.StatusUnauthorized, "old password still works")

	// disabled: no sign-in at all, whatever the password
	expect(do("POST", "/v2/admin/accounts/"+memberID+"/disabled", token, map[string]any{"disabled": true}),
		http.StatusNoContent, "admin disables the member")
	expect(do("POST", "/v2/accounts/login", "", proto.Login{
		Username: memberName, Password: "member-password-2",
	}), http.StatusUnauthorized, "disabled account signs in")
	expect(do("POST", "/v2/admin/accounts/"+memberID+"/disabled", token, map[string]any{"disabled": false}),
		http.StatusNoContent, "admin enables the member again")

	// making and unmaking an administrator; the last one cannot be unmade,
	// nor can one unmake oneself
	expect(do("POST", "/v2/admin/accounts/"+memberID+"/admin", token, map[string]any{"admin": true}),
		http.StatusNoContent, "admin promotes the member")
	expect(do("POST", "/v2/admin/accounts/"+memberID+"/admin", token, map[string]any{"admin": false}),
		http.StatusNoContent, "admin demotes the member")
	expect(do("POST", "/v2/admin/accounts/"+admin.ID+"/admin", token, map[string]any{"admin": false}),
		http.StatusBadRequest, "admin demotes self")
	expect(do("POST", "/v2/admin/accounts/"+admin.ID+"/disabled", token, map[string]any{"disabled": true}),
		http.StatusBadRequest, "admin disables self")

	// the env bootstrap is one-shot: with an administrator present it does
	// nothing
	made2, err := pg.EnsureAdmin(ctx, "late"+suffix, "", hash)
	if err != nil {
		t.Fatal(err)
	}
	if made2 {
		t.Fatal("EnsureAdmin made a second administrator although one exists")
	}
}

func TestServerInfo(t *testing.T) {
	h := (&Server{Version: "1.2.3", MinClient: "0.1.0", Registration: false}).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v2/info", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("/v2/info: %d", w.Code)
	}
	var info proto.ServerInfo
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Version != "1.2.3" || info.Protocol != 2 || info.MinClient != "0.1.0" || info.Registration {
		t.Fatalf("/v2/info = %+v", info)
	}
	if fmt.Sprint(info.Features) == "[]" {
		t.Fatal("/v2/info names no features")
	}
	if info.Negotiated != nil {
		t.Fatalf("a client that named nothing got a negotiation: %+v", info.Negotiated)
	}

	// a client names its protocol and features: the answer is the common
	// ground, and the headers on every call say the same
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v2/info?protocol=1&features=devices,sync,teleport", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("/v2/info negotiated: %d", w.Code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Negotiated == nil || info.Negotiated.Protocol != 1 ||
		fmt.Sprint(info.Negotiated.Features) != "[devices sync]" {
		t.Fatalf("negotiated = %+v", info.Negotiated)
	}
	if got := w.Header().Get("X-AgentFerry-Protocol"); got != "1" {
		t.Fatalf("X-AgentFerry-Protocol = %q", got)
	}
	if got := w.Header().Get("X-AgentFerry-Features"); got != "devices,sync" {
		t.Fatalf("X-AgentFerry-Features = %q", got)
	}

	// the same through headers, as every other call names them
	w = httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/v2/info", nil)
	r.Header.Set("X-AgentFerry-Protocol", "2")
	r.Header.Set("X-AgentFerry-Features", "accounts,library")
	h.ServeHTTP(w, r)
	if got := w.Header().Get("X-AgentFerry-Features"); got != "accounts,library" {
		t.Fatalf("header negotiation = %q", got)
	}
}
