package serverlink

// Incremental pushes between this computer and a server that negotiated them:
// a conversation that only grew is sent as its new parts, a stale base is
// asked for whole, and a body large enough is compressed — but neither a
// continuation nor compression goes to a server that didn't name them.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/agentferry/agentferry/engine/internal/agentenv"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

const deltaSessionID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

// deltaPush is one push the fake server took apart.
type deltaPush struct {
	encoding string
	sessions []map[string]any
}

// deltaServer is a server that names sync, delta and zstd, records each
// push, and can answer a continuation as stale once.
func deltaServer(t *testing.T, features string, staleOnce *bool) (*httptest.Server, *[]deltaPush, *sync.Mutex) {
	t.Helper()
	var (
		mu   sync.Mutex
		seen []deltaPush
	)
	h := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if features != "" {
			rw.Header().Set("X-AgentFerry-Protocol", "2")
			rw.Header().Set("X-AgentFerry-Features", features)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/info":
			writeFake(rw, map[string]any{"service": "agentferry", "version": "test", "protocol": 2, "features": []string{}})
		case r.Method == http.MethodPost && r.URL.Path == "/v2/sync/push":
			var rd io.Reader = r.Body
			enc := r.Header.Get("Content-Encoding")
			if enc == "zstd" {
				zr, err := zstd.NewReader(r.Body)
				if err != nil {
					t.Errorf("push body isn't zstd: %v", err)
					rw.WriteHeader(400)
					return
				}
				defer zr.Close()
				rd = zr
			}
			var in struct {
				Sessions []map[string]any `json:"sessions"`
			}
			if err := json.NewDecoder(rd).Decode(&in); err != nil {
				t.Errorf("push body doesn't parse: %v", err)
				rw.WriteHeader(400)
				return
			}
			mu.Lock()
			seen = append(seen, deltaPush{encoding: enc, sessions: in.Sessions})
			mu.Unlock()
			var stale []string
			if staleOnce != nil && *staleOnce {
				for _, s := range in.Sessions {
					if n, _ := s["parts_from"].(float64); n > 0 {
						stale = append(stale, s["agent"].(string)+":"+s["key"].(string))
					}
				}
				if len(stale) > 0 {
					*staleOnce = false
				}
			}
			writeFake(rw, map[string]any{"projects": 1, "sessions": len(in.Sessions) - len(stale), "stale": stale})
		default:
			rw.WriteHeader(404)
		}
	})
	return httptest.NewServer(h), &seen, &mu
}

func writeFake(rw http.ResponseWriter, v any) {
	rw.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(rw).Encode(v)
}

// writeDeltaFixture writes the synthetic Claude Code conversation, with n
// messages after the first user turn. One assistant reply is long enough
// that a push of it alone is worth compressing.
func writeDeltaFixture(t *testing.T, messages int) {
	t.Helper()
	dir := t.TempDir()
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

	project := filepath.Join(claude, "projects", "-work-app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := `{"parentUuid":null,"type":"user","message":{"role":"user","content":"hello delta"},"uuid":"u1","timestamp":"2026-12-11T09:00:00.000Z","cwd":"/work/app","sessionId":"` + deltaSessionID + `"}
{"parentUuid":"u1","type":"assistant","message":{"model":"claude-sonnet-5-5","role":"assistant","content":[{"type":"text","text":"` + longReply() + `"}],"usage":{"input_tokens":10,"output_tokens":5}},"uuid":"u2","timestamp":"2026-12-11T09:00:10.000Z","cwd":"/work/app","sessionId":"` + deltaSessionID + `"}
`
	for i := 3; i <= messages; i++ {
		lines += `{"parentUuid":"u` + itoa(i-1) + `","type":"user","message":{"role":"user","content":"more ` + itoa(i) + `"},"uuid":"u` + itoa(i) + `","timestamp":"2026-12-11T09:01:00.000Z","cwd":"/work/app","sessionId":"` + deltaSessionID + `"}
`
	}
	if err := os.WriteFile(filepath.Join(project, deltaSessionID+".jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
}

func longReply() string {
	b := make([]byte, 1300)
	for i := range b {
		b[i] = 'a' + byte(i%26)
	}
	return string(b)
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestPushContinuation(t *testing.T) {
	writeDeltaFixture(t, 2)
	addr, seen, mu := deltaServer(t, "sync,delta,zstd", new(bool))
	defer addr.Close()

	conf := Conf{URL: addr.URL, Token: "t", DeviceID: "d", DeviceName: "delta"}
	c := New(conf)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// only the synthetic conversation: the rest of this computer's stores
	// are never read
	sel := &Selection{Projects: []string{"/work/app"}, Agents: []string{"claude"}}

	first, err := PushSelected(ctx, c, &conf, false, sel)
	if err != nil || first.Sessions != 1 {
		t.Fatalf("first push = %+v, %v", first, err)
	}
	if conf.Pushed["claude:"+deltaSessionID] == "" || conf.Parts["claude:"+deltaSessionID].Count != 2 {
		t.Fatalf("the first push didn't mark the conversation: %+v %+v", conf.Pushed, conf.Parts)
	}

	mu.Lock()
	one := (*seen)[0]
	mu.Unlock()
	if one.encoding != "zstd" {
		t.Fatalf("first push encoding = %q, want zstd", one.encoding)
	}
	if n, _ := one.sessions[0]["parts_from"].(float64); n != 0 {
		t.Fatalf("first push was a continuation: %+v", one.sessions[0])
	}
	firstPayload, _ := one.sessions[0]["payload"].(map[string]any)
	if parts, _ := firstPayload["parts"].([]any); len(parts) != 2 {
		t.Fatalf("first push has %d parts, want 2", len(parts))
	}

	// the conversation grows: the server takes only the new part, and the
	// whole conversation still reads back as three
	if err := appendLine(t); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	second, err := PushSelected(ctx, c, &conf, false, sel)
	if err != nil || second.Sessions != 1 {
		t.Fatalf("second push = %+v, %v", second, err)
	}
	mu.Lock()
	two := (*seen)[1]
	mu.Unlock()
	if n, _ := two.sessions[0]["parts_from"].(float64); n != 2 {
		t.Fatalf("second push parts_from = %v, want 2", two.sessions[0]["parts_from"])
	}
	if two.sessions[0]["base_hash"] != one.sessions[0]["hash"] {
		t.Fatalf("second push base %v, want %v", two.sessions[0]["base_hash"], one.sessions[0]["hash"])
	}
	if parts := two.sessions[0]["payload"].(map[string]any)["parts"].([]any); len(parts) != 1 {
		t.Fatalf("second push sent %d parts, want the one new part", len(parts))
	}
	if conf.Parts["claude:"+deltaSessionID].Count != 3 {
		t.Fatalf("the mark after the continuation = %+v", conf.Parts["claude:"+deltaSessionID])
	}
}

func TestPushContinuationStale(t *testing.T) {
	writeDeltaFixture(t, 2)
	stale := true
	addr, seen, mu := deltaServer(t, "sync,delta,zstd", &stale)
	defer addr.Close()
	conf := Conf{URL: addr.URL, Token: "t", DeviceID: "d", DeviceName: "delta"}
	c := New(conf)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	sel := &Selection{Projects: []string{"/work/app"}, Agents: []string{"claude"}}
	if _, err := PushSelected(ctx, c, &conf, false, sel); err != nil {
		t.Fatal(err)
	}
	if err := appendLine(t); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	if _, err := PushSelected(ctx, c, &conf, false, sel); err != nil {
		t.Fatalf("push: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(*seen) != 3 {
		t.Fatalf("pushes = %d, want a continuation and its whole retry", len(*seen))
	}
	tail := (*seen)[1].sessions[0]
	if n, _ := tail["parts_from"].(float64); n != 2 {
		t.Fatalf("the refused push was not a continuation: %+v", tail)
	}
	whole := (*seen)[2].sessions[0]
	if n, _ := whole["parts_from"].(float64); n != 0 {
		t.Fatalf("the retry was still a continuation: %+v", whole)
	}
	if parts := whole["payload"].(map[string]any)["parts"].([]any); len(parts) != 3 {
		t.Fatalf("the retry sent %d parts, want all 3", len(parts))
	}
}

func TestPushWithoutFeatures(t *testing.T) {
	writeDeltaFixture(t, 2)
	addr, seen, mu := deltaServer(t, "", nil)
	defer addr.Close()
	conf := Conf{URL: addr.URL, Token: "t", DeviceID: "d", DeviceName: "old"}
	c := New(conf)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	sel := &Selection{Projects: []string{"/work/app"}, Agents: []string{"claude"}}
	if _, err := PushSelected(ctx, c, &conf, false, sel); err != nil {
		t.Fatal(err)
	}
	if err := appendLine(t); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	if _, err := PushSelected(ctx, c, &conf, false, sel); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	for i, p := range *seen {
		if p.encoding == "zstd" {
			t.Fatalf("push %d was compressed to a server that named no zstd", i)
		}
		if n, _ := p.sessions[0]["parts_from"].(float64); n != 0 {
			t.Fatalf("push %d was a continuation to a server that named no delta", i)
		}
	}
}

// appendLine adds one user turn to the synthetic transcript.
func appendLine(t *testing.T) error {
	t.Helper()
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	p := filepath.Join(dir, "projects", "-work-app", deltaSessionID+".jsonl")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(`{"parentUuid":"u2","type":"user","message":{"role":"user","content":"one more"},"uuid":"u3","timestamp":"2026-12-11T09:02:00.000Z","cwd":"/work/app","sessionId":"` + deltaSessionID + `"}
`)
	return err
}
