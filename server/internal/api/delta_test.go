package api

// Incremental pushes: a conversation sent as a continuation of the version
// the server holds is appended to it; a continuation of a version it does
// not hold is refused by name, for the client to send whole; and a body
// compressed with zstd is taken as the feature says.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"github.com/klauspost/compress/zstd"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

func TestIncrementalPush(t *testing.T) {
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

	do := func(token string, body []byte, encoding string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "/v2/sync/push", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if encoding != "" {
			r.Header.Set("Content-Encoding", encoding)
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

	var random [4]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	var one signedIn
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v2/accounts/register",
		bytes.NewReader([]byte(`{"username":"delta`+hex.EncodeToString(random[:])+`","password":"a long enough password","device":{"name":"delta","platform":"linux"}}`))))
	ok(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}

	whole := func(hash, title string) []byte {
		b, err := json.Marshal(proto.Push{
			Projects: []proto.Project{{Key: "/work/app", Name: "app", Sessions: 1, Agents: []string{"claude"}}},
			Sessions: []proto.Session{{
				Agent: "claude", Key: "s1", Project: "/work/app", Title: title, Hash: hash,
				Payload: json.RawMessage(`{"version":1,"title":"` + title + `","parts":[{"i":1},{"i":2}]}`),
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	w = do(one.Token, whole("h1", "first"), "")
	ok(w, 200)

	// the conversation grew by one part: the server appends it, and takes the
	// continuation's metadata
	cont := proto.Push{Sessions: []proto.Session{{
		Agent: "claude", Key: "s1", Title: "second", Hash: "h2", BaseHash: "h1", PartsFrom: 2,
		Payload: json.RawMessage(`{"version":1,"title":"second","parts":[{"i":3}]}`),
	}}}
	b, err := json.Marshal(cont)
	if err != nil {
		t.Fatal(err)
	}
	w = do(one.Token, b, "")
	ok(w, 200)
	var res proto.PushResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Sessions != 1 || len(res.Stale) != 0 {
		t.Fatalf("continuation = %+v", res)
	}

	read := func() proto.Session {
		t.Helper()
		r := httptest.NewRequest("GET", "/v2/sync/sessions/claude/s1", nil)
		r.Header.Set("Authorization", "Bearer "+one.Token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		ok(w, 200)
		var got struct {
			Session proto.Session `json:"session"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got.Session
	}
	s := read()
	var doc struct {
		Title string            `json:"title"`
		Parts []json.RawMessage `json:"parts"`
	}
	if err := json.Unmarshal(s.Payload, &doc); err != nil {
		t.Fatalf("the merged payload doesn't parse: %v: %s", err, s.Payload)
	}
	if len(doc.Parts) != 3 || string(doc.Parts[2]) != `{"i":3}` || doc.Title != "second" || s.Title != "second" {
		t.Fatalf("merged = %s (title %q)", s.Payload, s.Title)
	}

	// a continuation of a version the server doesn't hold is named, and
	// changes nothing
	cont.Sessions[0].BaseHash, cont.Sessions[0].PartsFrom = "not-the-hash", 3
	cont.Sessions[0].Payload = json.RawMessage(`{"version":1,"parts":[{"i":4}]}`)
	b, err = json.Marshal(cont)
	if err != nil {
		t.Fatal(err)
	}
	w = do(one.Token, b, "")
	ok(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Stale) != 1 || res.Stale[0] != "claude:s1" || res.Sessions != 0 {
		t.Fatalf("stale continuation = %+v", res)
	}
	if s := read(); len(s.Payload) == 0 || len(mustParts(t, s.Payload)) != 3 {
		t.Fatalf("a stale continuation changed the payload: %s", s.Payload)
	}

	// a compressed push is taken as one
	plain, err := json.Marshal(proto.Push{Sessions: []proto.Session{{
		Agent: "claude", Key: "s2", Hash: "z1",
		Payload: json.RawMessage(`{"version":1,"parts":[{"i":1}]}`),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	w = do(one.Token, buf.Bytes(), "zstd")
	ok(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Sessions != 1 {
		t.Fatalf("compressed push = %+v", res)
	}

	// an encoding this server doesn't take is said so, not misread
	ok(do(one.Token, plain, "br"), http.StatusUnsupportedMediaType)
}

func mustParts(t *testing.T, payload json.RawMessage) []json.RawMessage {
	t.Helper()
	var doc struct {
		Parts []json.RawMessage `json:"parts"`
	}
	if err := json.Unmarshal(payload, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Parts
}
