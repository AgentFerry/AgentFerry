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
	"strings"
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

	// the server's own terms: the protocol and features the two sides share
	info, err := InfoOf(ctx, url)
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	if info.Negotiated == nil || info.Negotiated.Protocol < 1 {
		t.Fatalf("the server negotiated %+v", info.Negotiated)
	}

	// registering, or an administrator making the account when the server
	// takes no new ones (AGENTFERRY_REGISTRATION is off by default)
	var first SignedIn
	if info.Registration {
		first, err = SignIn(ctx, url, user, password, "live-box-a-"+suffix, true)
		if err != nil {
			t.Fatalf("register: %v", err)
		}
	} else {
		adminUser, adminPass := os.Getenv("AGENTFERRY_TEST_ADMIN_USER"), os.Getenv("AGENTFERRY_TEST_ADMIN_PASSWORD")
		if adminUser == "" || adminPass == "" {
			t.Skip("the server takes no new accounts; set AGENTFERRY_TEST_ADMIN_USER and AGENTFERRY_TEST_ADMIN_PASSWORD")
		}
		adminIn, err := SignIn(ctx, url, adminUser, adminPass, "live-admin-"+suffix, false)
		if err != nil {
			t.Fatalf("admin sign in: %v", err)
		}
		admin := New(Conf{URL: url, Token: adminIn.Token})
		if _, err := admin.CreateAccount(ctx, user, "live test", password, false); err != nil {
			t.Fatalf("admin makes the account: %v", err)
		}
		first, err = SignIn(ctx, url, user, password, "live-box-a-"+suffix, false)
		if err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	if first.Token == "" || first.Device.ID == "" {
		t.Fatalf("register answered %+v", first)
	}
	conf := Conf{URL: url, Username: user, Token: first.Token, DeviceID: first.Device.ID, DeviceName: "live-box-a-" + suffix}
	c := New(conf)

	// what a push would take, worked out before anything is sent
	plan, err := PlanPush(&conf, true, nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.Sessions < 1 || len(plan.Projects) == 0 {
		t.Fatalf("plan = %+v, the synthetic conversation is not in it", plan)
	}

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
	partsBefore := len(payload.Parts)

	// the conversation grows by a turn: the push sends it as a continuation,
	// and the server's copy gains the part while keeping the rest
	fixture, err := os.OpenFile(filepath.Join(project, id+".jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, werr := fixture.WriteString(`{"parentUuid":"u2","type":"user","message":{"role":"user","content":"one more from the live test"},"uuid":"u3","timestamp":"2026-12-11T09:00:20.000Z","cwd":"/work/app","sessionId":"` + id + `"}
`)
	fixture.Close()
	if werr != nil {
		t.Fatal(werr)
	}
	sessions.Reset()
	if res, err := Push(ctx, c, &conf, false); err != nil || res.Sessions < 1 {
		t.Fatalf("the continuation push = %+v, %v", res, err)
	}
	if conf.Parts["claude:"+id].Count != partsBefore+1 {
		t.Fatalf("the continuation's mark = %+v, want %d parts", conf.Parts["claude:"+id], partsBefore+1)
	}
	grown, err := c.Session(ctx, first.Device.ID, "claude", id)
	if err != nil {
		t.Fatalf("grown session: %v", err)
	}
	var grownDoc struct {
		Parts []json.RawMessage `json:"parts"`
	}
	if err := json.Unmarshal(grown.Payload, &grownDoc); err != nil {
		t.Fatalf("the grown payload doesn't parse: %v", err)
	}
	if len(grownDoc.Parts) != partsBefore+1 {
		t.Fatalf("the server holds %d parts after the continuation, want %d: %s", len(grownDoc.Parts), partsBefore+1, grown.Payload)
	}

	// a second computer of the same account
	second, err := SignIn(ctx, url, user, password, "live-box-b-"+suffix, false)
	if err != nil {
		t.Fatalf("second device signs in: %v", err)
	}
	c2 := New(Conf{URL: url, Username: user, Token: second.Token, DeviceID: second.Device.ID})

	// what the share would hand the second computer, before it is sent
	pv, err := c.PreviewShare(ctx, Preview{
		Kind:    "project",
		Items:   []ShareItem{{Device: first.Device.ID, Key: "/work/app"}},
		Targets: []string{second.Device.ID},
	})
	if err != nil {
		t.Fatalf("share preview: %v", err)
	}
	if len(pv) != 1 || pv[0].DeviceID != second.Device.ID || pv[0].Sessions < 1 || pv[0].Bytes == 0 {
		t.Fatalf("share preview = %+v", pv)
	}
	if inbox, _ := c2.Inbox(ctx, false); len(inbox) != 0 {
		t.Fatalf("a preview delivered %+v", inbox)
	}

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
	if pv, err := c2.PreviewDelivery(ctx, inbox[0].ID); err != nil || pv.Sessions < 1 {
		t.Fatalf("delivery preview = %+v, %v", pv, err)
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

	// the knowledge base: a synthetic document in, found by its words
	kn, err := c2.IngestKnowledge(ctx, []KnowledgeDoc{{
		Kind: "conversation", Name: "live-knowledge-" + suffix,
		SourceAgent: "claude", SourceKey: "synthetic-" + suffix,
		Text: "The live-test orchard note says " + suffix + " and apple trees need two varieties.",
	}})
	if err != nil || kn.Added < 1 {
		t.Fatalf("knowledge ingest = %+v, %v", kn, err)
	}
	found, err := c2.SearchKnowledge(ctx, "orchard "+suffix, 5)
	if err != nil {
		t.Fatalf("knowledge search: %v", err)
	}
	if len(found.Results) == 0 || !strings.Contains(found.Results[0].Text, suffix) {
		t.Fatalf("knowledge search = %+v", found)
	}

	// the conversation removed: off the account, and the account's other
	// computer reads the tombstone that says so
	before := time.Now().Add(-time.Minute)
	if n, err := c.RemoveSessions(ctx, []string{"claude:" + id}); err != nil || n != 1 {
		t.Fatalf("remove = %d, %v", n, err)
	}
	if list, err := c.Sessions(ctx, Filter{Agent: "claude"}); err != nil {
		t.Fatalf("sessions after remove: %v", err)
	} else {
		for _, s := range list {
			if s.Key == id {
				t.Fatalf("the removed conversation is still listed: %+v", s)
			}
		}
	}
	tombs, err := c2.Tombstones(ctx, before)
	if err != nil {
		t.Fatalf("tombstones: %v", err)
	}
	foundTomb := false
	for _, tb := range tombs {
		if tb.Kind == "session" && tb.Key == "claude:"+id {
			foundTomb = true
		}
	}
	if !foundTomb {
		t.Fatalf("the removal is not in the tombstones: %+v", tombs)
	}
}
