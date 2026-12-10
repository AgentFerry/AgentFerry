package serverlink

// The whole path between this computer and a running server: sign up, scan a
// synthetic Claude Code conversation, push it, read it back from a second
// computer, share it to that computer, take it from its inbox, and keep a
// library item. It needs AGENTFERRY_TEST_SERVER_URL, a server that may keep
// test rows; without it the test is skipped. It never touches the real HOME:
// the only conversation is a fixture this test writes.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/agentenv"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

func TestLiveServer(t *testing.T) {
	url := os.Getenv("AGENTFERRY_TEST_SERVER_URL")
	if url == "" {
		t.Skip("set AGENTFERRY_TEST_SERVER_URL to run against a live server")
	}
	dir := t.TempDir()
	// every agent's stores are the test's, never this computer's
	for _, k := range agentenv.Vars {
		t.Setenv(k, "")
	}
	home := filepath.Join(dir, "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	claude := filepath.Join(dir, "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	const id = "11111111-2222-3333-4444-555555555555"
	project := filepath.Join(claude, "projects", "-work-app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := `{"parentUuid":null,"type":"user","message":{"role":"user","content":"hello from the live test"},"uuid":"u1","timestamp":"2026-12-11T09:00:00.000Z","cwd":"/work/app","sessionId":"` + id + `"}
{"parentUuid":"u1","type":"assistant","message":{"model":"claude-sonnet-5-5","role":"assistant","content":[{"type":"text","text":"hello"}],"usage":{"input_tokens":10,"output_tokens":5}},"uuid":"u2","timestamp":"2026-12-11T09:00:10.000Z","cwd":"/work/app","sessionId":"` + id + `"}
`
	if err := os.WriteFile(filepath.Join(project, id+".jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	suffix := fmt.Sprintf("%x", time.Now().UnixNano())
	user := "live" + suffix
	password := "live-password-1"

	first, err := SignIn(ctx, url, user, password, "live-box-a-"+suffix, true)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if first.Token == "" || first.Device.ID == "" {
		t.Fatalf("register answered %+v", first)
	}
	conf := Conf{URL: url, Username: user, Token: first.Token, DeviceID: first.Device.ID, DeviceName: "live-box-a-" + suffix}
	c := New(conf)

	// the pushed conversation
	res, err := Push(ctx, c, &conf, true)
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if res.Sessions < 1 {
		t.Fatalf("push sent %+v, the synthetic conversation was not sent", res)
	}
	if conf.Pushed["claude:"+id] == "" {
		t.Fatalf("push did not record the conversation's hash: %+v", conf.Pushed)
	}

	projects, err := c.Projects(ctx)
	if err != nil {
		t.Fatalf("projects: %v", err)
	}
	foundProject := false
	for _, p := range projects {
		if p.Key != "/work/app" {
			continue
		}
		foundProject = true
		if p.Sessions < 1 {
			t.Fatalf("project %q has no sessions: %+v", p.Key, p)
		}
		hasClaude := false
		for _, a := range p.Agents {
			if a == "claude" {
				hasClaude = true
			}
		}
		if !hasClaude {
			t.Fatalf("project %q does not name claude: %+v", p.Key, p)
		}
	}
	if !foundProject {
		t.Fatalf("the pushed project is not listed: %+v", projects)
	}

	list, err := c.Sessions(ctx, Filter{Agent: "claude"})
	if err != nil {
		t.Fatalf("sessions: %v", err)
	}
	foundSession := false
	for _, s := range list {
		if s.Key == id {
			foundSession = true
		}
	}
	if !foundSession {
		t.Fatalf("the pushed conversation is not listed: %+v", list)
	}
	whole, err := c.Session(ctx, first.Device.ID, "claude", id)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	if len(whole.Payload) == 0 {
		t.Fatal("the conversation came back without its payload")
	}
	var payload struct {
		Parts []json.RawMessage `json:"parts"`
	}
	if err := json.Unmarshal(whole.Payload, &payload); err != nil {
		t.Fatalf("the payload is not an archived session: %v", err)
	}
	if len(payload.Parts) == 0 {
		t.Fatalf("the archived conversation has no parts: %s", whole.Payload)
	}

	// a second computer of the same account
	second, err := SignIn(ctx, url, user, password, "live-box-b-"+suffix, false)
	if err != nil {
		t.Fatalf("second device signs in: %v", err)
	}
	c2 := New(Conf{URL: url, Username: user, Token: second.Token, DeviceID: second.Device.ID})

	n, err := c2.Share(ctx, Share{
		Kind:          "project",
		Items:         []ShareItem{{Device: first.Device.ID, Key: "/work/app"}},
		TargetDevices: []string{second.Device.ID},
	})
	if err != nil {
		t.Fatalf("share: %v", err)
	}
	if n < 1 {
		t.Fatalf("share made %d deliveries", n)
	}
	inbox, err := c2.Inbox(ctx, false)
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	if len(inbox) != 1 || inbox[0].Kind != "project" || inbox[0].Project == nil {
		t.Fatalf("inbox = %+v", inbox)
	}
	if len(inbox[0].Sessions) == 0 {
		t.Fatalf("the shared project came without sessions: %+v", inbox[0])
	}
	if err := c2.Ack(ctx, inbox[0].ID); err != nil {
		t.Fatalf("ack: %v", err)
	}

	// the library
	item, err := c2.PutLibrary(ctx, LibraryItem{
		Kind: "skill", Name: "live-skill-" + suffix, Version: "1",
		Payload: json.RawMessage(`{"steps":["one"]}`),
	})
	if err != nil {
		t.Fatalf("library put: %v", err)
	}
	got, err := c2.LibraryItem(ctx, item.ID)
	if err != nil || got.Name != item.Name {
		t.Fatalf("library item: %+v, %v", got, err)
	}
	items, err := c2.Library(ctx)
	if err != nil {
		t.Fatalf("library: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("the library lists nothing after a put")
	}
}
