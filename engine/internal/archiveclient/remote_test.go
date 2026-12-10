package archiveclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	arch "github.com/agentferry/agentferry/engine/internal/archive"
	"github.com/agentferry/agentferry/engine/internal/provider"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

func at(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hub-key" || r.Header.Get("x-api-key") != "hub-key" {
			http.Error(w, `{"error":{"message":"no key"}}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == arch.PushPath:
			var s arch.Session
			if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if s.Agent != "claude" || s.ID != "s1" {
				http.Error(w, "wrong session", http.StatusBadRequest)
				return
			}
			io := `{"ok":true,"added":true,"session":{"user":"alice","agent":"claude","id":"s1","parts":1,"bytes":42}}`
			w.Write([]byte(io))
		case r.Method == "GET" && r.URL.Path == arch.SessionsPath:
			if r.URL.Query().Get("agent") != "claude" {
				http.Error(w, "no agent", http.StatusBadRequest)
				return
			}
			w.Write([]byte(`{"sessions":[{"user":"alice","agent":"claude","id":"s1","parts":1,"bytes":42,"title":"T"}]}`))
		case r.Method == "GET" && r.URL.Path == "/v1/agentferry/archive/session/claude/s1":
			w.Write([]byte(`{"version":1,"user":"alice","agent":"claude","id":"s1","parts":[{"role":"user","kind":"text","text":"hello"}]}`))
		case r.Method == "DELETE" && r.URL.Path == "/v1/agentferry/archive/session/claude/s1":
			w.Write([]byte(`{"ok":true}`))
		case r.Method == "GET" && r.URL.Path == arch.UsersPath:
			w.Write([]byte(`{"users":[{"user":"alice","sessions":1,"agents":[{"agent":"claude","sessions":1}]}]}`))
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	if err := provider.Save(provider.Provider{ID: "hub", Name: "Hub", Preset: provider.RemoteAgentFerryPreset,
		Anthropic: srv.URL, Key: "hub-key"}); err != nil {
		t.Fatal(err)
	}
	return srv
}

func TestRemoteArchive(t *testing.T) {
	at(t)
	ctx := context.Background()
	s := arch.Session{Version: arch.Version, Agent: "claude", ID: "s1",
		Parts: []sessions.Part{{Role: "user", Kind: "text", Text: "hello"}}}
	meta, added, err := Push(ctx, "hub", s)
	if err != nil || !added || meta.User != "alice" || meta.Parts != 1 || meta.Bytes != 42 {
		t.Fatalf("Push: %+v %v %v", meta, added, err)
	}
	list, err := List(ctx, "hub", "claude")
	if err != nil || len(list) != 1 || list[0].ID != "s1" || list[0].Title != "T" {
		t.Fatalf("List: %+v %v", list, err)
	}
	got, err := Get(ctx, "hub", "claude", "s1")
	if err != nil || got.User != "alice" || len(got.Parts) != 1 || got.Parts[0].Text != "hello" {
		t.Fatalf("Get: %+v %v", got, err)
	}
	if err := Delete(ctx, "hub", "claude", "s1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	users, err := Users(ctx, "hub")
	if err != nil || len(users) != 1 || users[0].User != "alice" {
		t.Fatalf("Users: %+v %v", users, err)
	}
}

func TestRemoteIsNamedAndReal(t *testing.T) {
	at(t)
	if _, err := Remote(""); err == nil {
		t.Error("no remote was named, and it was accepted")
	}
	if _, err := Remote("nope"); err == nil {
		t.Error("a provider that isn't there was accepted")
	}
	// a provider that isn't a Remote agentferry
	if err := provider.Save(provider.Provider{ID: "plain", Name: "Plain", Key: "k", Chat: "http://127.0.0.1:1/v1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Remote("plain"); err == nil {
		t.Error("a provider that is no Remote agentferry was accepted")
	}
}
