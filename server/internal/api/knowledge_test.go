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
	"strings"
	"testing"

	"github.com/agentferry/agentferry/server/internal/embed"
	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// TestKnowledgeIngestAndSearch is the knowledge module end to end: a client's
// documents are chunked and stored, the same text is stored once, a search
// finds it by words without any provider, and with an embedding provider the
// search compares vectors. It needs a real Postgres, as TestServerFlow does.
func TestKnowledgeIngestAndSearch(t *testing.T) {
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

	do := func(hd http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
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
		rec := httptest.NewRecorder()
		hd.ServeHTTP(rec, r)
		return rec
	}
	expect := func(rec *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if rec.Code != code {
			t.Fatalf("%s: %d %s", what, rec.Code, rec.Body.String())
		}
	}

	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	name := "kn" + hex.EncodeToString(b[:])
	var one signedIn
	rec := do(h, "POST", "/v2/accounts/register", "", map[string]any{
		"username": name, "password": "a long enough password",
		"device": map[string]any{"name": "kb", "platform": "linux"},
	})
	expect(rec, http.StatusOK, "register")
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}

	apple := "The orchard conclusion: apple trees need two varieties to set fruit. " +
		strings.Repeat("This paragraph is filler so the document is one chunk of its own. ", 4)
	pear := "A pear needs a different variety to set fruit, as the orchard note says."
	doc := proto.KnowledgeIngest{Docs: []proto.KnowledgeDoc{
		{Kind: "conversation", Name: "orchard", SourceAgent: "claude", SourceKey: "s1", Text: apple},
		{Kind: "conversation", Name: "orchard", SourceAgent: "claude", SourceKey: "s2", Text: pear},
	}}

	rec = do(h, "POST", "/v2/knowledge/ingest", one.Token, doc)
	expect(rec, http.StatusOK, "ingest")
	var got proto.KnowledgeIngestResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Chunks != 2 || got.Added != 2 || got.Skipped != 0 || got.Embedded != 0 {
		t.Fatalf("ingest = %+v", got)
	}

	// the same documents again: nothing new
	rec = do(h, "POST", "/v2/knowledge/ingest", one.Token, doc)
	expect(rec, http.StatusOK, "ingest again")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Added != 0 || got.Skipped != 2 {
		t.Fatalf("second ingest = %+v", got)
	}

	// lexical search, with no provider configured
	rec = do(h, "GET", "/v2/knowledge/search?q=apple", one.Token, nil)
	expect(rec, http.StatusOK, "lexical search")
	var found proto.KnowledgeSearch
	if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil {
		t.Fatal(err)
	}
	if found.Vector || len(found.Results) == 0 || !strings.Contains(found.Results[0].Text, "apple") {
		t.Fatalf("lexical search = %+v", found)
	}
	if found.Results[0].Name != "orchard" || found.Results[0].SourceKey == "" {
		t.Fatalf("hit = %+v", found.Results[0])
	}

	// with a provider: the query and the chunks get vectors, the apple
	// chunk is the nearest, and the chunks stored earlier get theirs too
	var sawInput int
	es := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		sawInput += len(in.Input)
		data := make([]map[string]any, len(in.Input))
		for i, text := range in.Input {
			v := make([]float32, embed.Dim)
			if strings.Contains(strings.ToLower(text), "apple") {
				v[0] = 1
			} else {
				v[1] = 1
			}
			data[i] = map[string]any{"index": i, "embedding": v}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer es.Close()
	withEmbed := (&Server{Store: pg, Registration: true, MaxPush: 4 << 20, Embedder: embed.New(es.URL, "test-embed", "")}).Handler()

	rec = do(withEmbed, "POST", "/v2/knowledge/ingest", one.Token, doc)
	expect(rec, http.StatusOK, "ingest with embeddings")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Added != 0 || got.Skipped != 2 || got.Embedded != 2 {
		t.Fatalf("embedding ingest = %+v", got)
	}
	before := sawInput
	rec = do(withEmbed, "GET", "/v2/knowledge/search?q=apple", one.Token, nil)
	expect(rec, http.StatusOK, "vector search")
	if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil {
		t.Fatal(err)
	}
	if !found.Vector || len(found.Results) != 2 || !strings.Contains(found.Results[0].Text, "apple") {
		t.Fatalf("vector search = %+v", found)
	}
	if sawInput != before+1 {
		t.Fatalf("search embedded %d texts, want 1", sawInput-before)
	}
}
