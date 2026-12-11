package gui

// The Server page: this computer's link to an agentferry server
// (server_link.go, internal/serverlink). A stand-in server answers its /v2
// API, so the page's calls, the push's redaction and the saved session are
// checked without a database.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/serverlink"
	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

type fakeServer struct {
	mu       sync.Mutex
	pushed   []serverlink.Session
	projects []serverlink.Project
	revoked  []string
	acked    []string
	devices  []serverlink.Device
	session  serverlink.Session
}

func (f *fakeServer) handler() http.Handler {
	mux := http.NewServeMux()
	signed := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer afs_test" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":"sign in first"}`)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /v2/info", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"service":"agentferry-server","version":"test","protocol":2,"features":["accounts","sync","share","inbox","library","admin"],"registration":true}`)
	})
	mux.HandleFunc("POST /v2/accounts/register", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"account":{"id":"acc-1","username":"demo"},"device":{"id":"dev-1","name":"desk","current":true},"token":"afs_test"}`)
	})
	mux.HandleFunc("POST /v2/accounts/login", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"account":{"id":"acc-1","username":"demo"},"device":{"id":"dev-1","name":"desk","current":true},"token":"afs_test"}`)
	})
	mux.HandleFunc("GET /v2/me", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"account":{"id":"acc-1","username":"demo","admin":true},"device":{"id":"dev-1","name":"desk","current":true}}`)
	})
	mux.HandleFunc("GET /v2/devices", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"devices": f.devices})
	})
	mux.HandleFunc("DELETE /v2/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		f.mu.Lock()
		f.revoked = append(f.revoked, r.PathValue("id"))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v2/sync/push", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		var in struct {
			Projects []serverlink.Project `json:"projects"`
			Sessions []serverlink.Session `json:"sessions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		f.mu.Lock()
		f.pushed = append(f.pushed, in.Sessions...)
		f.projects = append(f.projects, in.Projects...)
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]int{"projects": len(in.Projects), "sessions": len(in.Sessions)})
	})
	mux.HandleFunc("GET /v2/sync/projects", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"projects": f.projects})
	})
	mux.HandleFunc("GET /v2/sync/sessions", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"sessions":[{"agent":"claude","key":"s1","project":"/work/app","title":"T","device":"dev-1"}]}`)
	})
	mux.HandleFunc("GET /v2/sync/sessions/{agent}/{key}", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		f.mu.Lock()
		s := f.session
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"session": s})
	})
	mux.HandleFunc("POST /v2/sync/share", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"deliveries":2}`)
	})
	mux.HandleFunc("POST /v2/sync/share/preview", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"devices":[{"device_id":"dev-2","name":"laptop","sessions":1,"bytes":40,"conflicts":1,"items":[{"kind":"project","key":"/work/app","sessions":1,"bytes":40,"replace":1,"conflicts":[{"what":"project","key":"/home/app","detail":"same name"}]}]}]}`)
	})
	mux.HandleFunc("GET /v2/sync/inbox/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"preview":{"device_id":"dev-1","sessions":1,"bytes":30,"conflicts":0,"items":[{"kind":"session","key":"claude:s1","sessions":1,"bytes":30}]}}`)
	})
	mux.HandleFunc("GET /v2/admin/accounts", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"accounts":[{"id":"acc-1","username":"demo","admin":true},{"id":"acc-2","username":"other"}]}`)
	})
	mux.HandleFunc("GET /v2/sync/inbox", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"deliveries":[{"id":"d1","kind":"session","item_key":"claude:s1","title":"T","from_name":"laptop","to_device":"dev-1","sessions":[{"agent":"claude","key":"s1","payload":{"agent":"claude","id":"s1","parts":[{"role":"user","kind":"text","text":"hi"}]}}]}]}`)
	})
	mux.HandleFunc("POST /v2/sync/inbox/{id}/ack", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		f.mu.Lock()
		f.acked = append(f.acked, r.PathValue("id"))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v2/library/items", func(w http.ResponseWriter, r *http.Request) {
		if !signed(w, r) {
			return
		}
		fmt.Fprint(w, `{"items":[{"id":"lib-1","kind":"skill","name":"Brief"}]}`)
	})
	return mux
}

func TestServerLinkRoutes(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	sess := filepath.Join(claude, "projects", "-work-app", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(sess), 0o755); err != nil {
		t.Fatal(err)
	}
	text := `{"type":"user","timestamp":"2026-09-20T12:00:00Z","message":{"role":"user","content":"use sk-proj-Wn4rT7yQ2mLx9VbK3cZp for this"},"cwd":"/work/app","sessionId":"s1"}`
	if err := os.WriteFile(sess, []byte(text+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, All: true}
	}); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	t.Cleanup(func() { _ = serverlink.Save(serverlink.Conf{}) })

	fs := &fakeServer{
		devices: []serverlink.Device{{ID: "dev-1", Name: "desk", Current: true}, {ID: "dev-2", Name: "laptop"}},
		session: serverlink.Session{Agent: "claude", Key: "s1", Title: "T", Device: "dev-2",
			Payload: json.RawMessage(`{"version":1,"agent":"claude","id":"s1","cwd":"/work/app","parts":[{"role":"user","kind":"text","text":"hi"}]}`)},
	}
	srv := httptest.NewServer(fs.handler())
	defer srv.Close()

	mux := http.NewServeMux()
	serverLinkRoutes(mux, folderOnly{})
	do := func(method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		var rd *strings.Reader
		if body == "" {
			rd = strings.NewReader("")
		} else {
			rd = strings.NewReader(body)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, rd))
		var out map[string]any
		if w.Body.Len() > 0 {
			_ = json.Unmarshal(w.Body.Bytes(), &out)
		}
		return w, out
	}

	// not connected yet
	if w, st := do("GET", "/api/server-link", ""); w.Code != 200 || st["connected"] != false {
		t.Fatalf("before connecting: %d %s", w.Code, w.Body)
	}

	// sign in: the token is kept in server-link.json, the account shown
	w, st := do("POST", "/api/server-link/connect", fmt.Sprintf(`{"url":%q,"username":"demo","password":"password1","device":"desk"}`, srv.URL))
	if w.Code != 200 {
		t.Fatalf("connect: %d %s", w.Code, w.Body)
	}
	if st["connected"] != true || st["username"] != "demo" {
		t.Fatalf("connect state = %v", st)
	}
	devs, _ := st["devices"].([]any)
	if len(devs) != 2 {
		t.Fatalf("devices = %v, want the account's two", st["devices"])
	}
	if st["server_version"] != "test" || st["protocol"] != float64(2) || st["admin"] != true {
		t.Fatalf("the link does not report the server: %v", st)
	}
	conf, err := serverlink.Load()
	if err != nil || conf.Token != "afs_test" || conf.URL != srv.URL || conf.DeviceID != "dev-1" {
		t.Fatalf("server-link.json = %+v, %v", conf, err)
	}

	// push: one conversation, redacted, with the folder it ran in
	w, pushed := do("POST", "/api/server-link/push", `{}`)
	if w.Code != 200 {
		t.Fatalf("push: %d %s", w.Code, w.Body)
	}
	if pushed["sessions"] != float64(1) {
		t.Fatalf("push = %v, want one session", pushed)
	}
	fs.mu.Lock()
	got := append([]serverlink.Session(nil), fs.pushed...)
	projs := append([]serverlink.Project(nil), fs.projects...)
	fs.mu.Unlock()
	if len(got) != 1 || got[0].Agent != "claude" || got[0].Key != "s1" || got[0].Project != "/work/app" {
		t.Fatalf("pushed = %+v", got)
	}
	if got[0].Turns != 1 {
		t.Fatalf("pushed turns = %d, want the conversation's one user message", got[0].Turns)
	}
	if strings.Contains(string(got[0].Payload), "sk-proj-Wn4rT7yQ2mLx9VbK3cZp") || !strings.Contains(string(got[0].Payload), "use ") {
		t.Fatalf("payload was not redacted: %s", got[0].Payload)
	}
	if len(projs) != 1 || projs[0].Key != "/work/app" || projs[0].Sessions != 1 {
		t.Fatalf("projects pushed = %+v", projs)
	}

	// the second push sends nothing: the hash was kept
	w, again := do("POST", "/api/server-link/push", `{}`)
	if w.Code != 200 || again["sessions"] != float64(0) || again["unchanged"] != float64(1) {
		t.Fatalf("second push = %d %v", w.Code, again)
	}

	// what a push would take, worked out here and not sent
	if w, plan := do("GET", "/api/server-link/plan?all=1", ""); w.Code != 200 || plan["sessions"] != float64(1) {
		t.Fatalf("plan: %d %s", w.Code, w.Body)
	}

	// the account's projects, sessions and one session whole
	if w, out := do("GET", "/api/server-link/projects", ""); w.Code != 200 || len(out["projects"].([]any)) != 1 {
		t.Fatalf("projects: %d %s", w.Code, w.Body)
	}
	if w, out := do("GET", "/api/server-link/sessions?agent=claude", ""); w.Code != 200 || len(out["sessions"].([]any)) != 1 {
		t.Fatalf("sessions: %d %s", w.Code, w.Body)
	}
	if w, out := do("GET", "/api/server-link/session?device=dev-2&agent=claude&key=s1", ""); w.Code != 200 || out["agent"] != "claude" {
		t.Fatalf("session: %d %s", w.Code, w.Body)
	}

	// a pulled conversation is saved under server-pulls
	w, _ = do("POST", "/api/server-link/save", `{"device":"dev-2","agent":"claude","key":"s1"}`)
	if w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	saved := filepath.Join(settings.Dir(), "server-pulls", "dev-2", "claude", "s1.json")
	b, err := os.ReadFile(saved)
	if err != nil || !strings.Contains(string(b), `"agent":"claude"`) {
		t.Fatalf("saved = %s, %v", b, err)
	}

	// carrying the same conversation into an agent here writes a session of
	// that agent's own, which its listing then shows
	if w, agents := do("GET", "/api/server-link/carry/targets", ""); w.Code != 200 || len(agents["agents"].([]any)) == 0 {
		t.Fatalf("carry targets: %d %s", w.Code, w.Body)
	}
	w, carried := do("POST", "/api/server-link/save", `{"device":"dev-2","agent":"claude","key":"s1","to":"claude"}`)
	if w.Code != 200 {
		t.Fatalf("carry: %d %s", w.Code, w.Body)
	}
	id, _ := carried["session"].(string)
	if id == "" {
		t.Fatalf("carry = %v", carried)
	}
	matches, _ := filepath.Glob(filepath.Join(claude, "projects", "*", id+".jsonl"))
	if len(matches) != 1 {
		t.Fatalf("the carried session isn't in the agent's store: %v", matches)
	}
	if body, err := os.ReadFile(matches[0]); err != nil || !strings.Contains(string(body), "hi") {
		t.Fatalf("the carried session = %s, %v", body, err)
	}

	// sharing, and the inbox with its one delivery
	if w, out := do("POST", "/api/server-link/share/preview", `{"kind":"project","items":[{"device":"dev-1","key":"/work/app"}],"targets":["dev-2"]}`); w.Code != 200 || len(out["devices"].([]any)) != 1 {
		t.Fatalf("share preview: %d %s", w.Code, w.Body)
	}
	if w, out := do("GET", "/api/server-link/inbox/preview?id=d1", ""); w.Code != 200 || out["preview"].(map[string]any)["sessions"] != float64(1) {
		t.Fatalf("inbox preview: %d %s", w.Code, w.Body)
	}
	if w, out := do("GET", "/api/server-link/admin/accounts", ""); w.Code != 200 || len(out["accounts"].([]any)) != 2 {
		t.Fatalf("admin accounts: %d %s", w.Code, w.Body)
	}
	if w, out := do("POST", "/api/server-link/share", `{"kind":"session","items":[{"device":"dev-2","key":"claude:s1"}],"targets":["dev-1"]}`); w.Code != 200 || out["deliveries"] != float64(2) {
		t.Fatalf("share: %d %s", w.Code, w.Body)
	}
	if w, out := do("GET", "/api/server-link/inbox", ""); w.Code != 200 || len(out["deliveries"].([]any)) != 1 {
		t.Fatalf("inbox: %d %s", w.Code, w.Body)
	}
	if w, _ := do("POST", "/api/server-link/ack", `{"id":"d1"}`); w.Code != 204 {
		t.Fatalf("ack: %d %s", w.Code, w.Body)
	}
	fs.mu.Lock()
	acked := append([]string(nil), fs.acked...)
	fs.mu.Unlock()
	if len(acked) != 1 || acked[0] != "d1" {
		t.Fatalf("acked = %v", acked)
	}

	// disconnecting revokes this computer's device and forgets the link
	if w, st := do("POST", "/api/server-link/disconnect", ""); w.Code != 200 || st["connected"] != false {
		t.Fatalf("disconnect: %d %s", w.Code, w.Body)
	}
	fs.mu.Lock()
	revoked := append([]string(nil), fs.revoked...)
	fs.mu.Unlock()
	if len(revoked) != 1 || revoked[0] != "dev-1" {
		t.Fatalf("revoked = %v, want this computer's device", revoked)
	}
	if c, err := serverlink.Load(); err != nil || c.Token != "" || c.URL != "" {
		t.Fatalf("after disconnecting: %+v, %v", c, err)
	}
}

// A server that is down is Offline, not a sign-out: the link stays and the
// page says what the server answered.
func TestServerLinkOffline(t *testing.T) {
	sandboxHome(t)
	if err := serverlink.Save(serverlink.Conf{URL: "http://127.0.0.1:1", Token: "afs_test", Username: "demo", DeviceID: "dev-1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverlink.Save(serverlink.Conf{}) })
	mux := http.NewServeMux()
	serverLinkRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/server-link", nil))
	var st serverLinkJSON
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Connected || st.Offline == "" {
		t.Fatalf("state = %+v, want connected with what failed", st)
	}
	if c, _ := serverlink.Load(); c.Token != "afs_test" {
		t.Fatalf("the link was forgotten: %+v", c)
	}
}
