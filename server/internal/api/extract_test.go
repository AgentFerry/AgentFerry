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

	"github.com/agentferry/agentferry/server/internal/llm"
	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// TestKnowledgeExtract is the extraction call: without a configured model it
// says so, and with one it returns the document the model wrote as a JSON
// object (even inside a code fence), or its prose when it wrote none. It
// needs a real Postgres, as TestServerFlow does.
func TestKnowledgeExtract(t *testing.T) {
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
	do := func(h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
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
		h.ServeHTTP(rec, r)
		return rec
	}
	expect := func(rec *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if rec.Code != code {
			t.Fatalf("%s: %d %s", what, rec.Code, rec.Body.String())
		}
	}

	h := (&Server{Store: pg, Registration: true, MaxPush: 4 << 20}).Handler()
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	var one signedIn
	rec := do(h, "POST", "/v2/accounts/register", "", map[string]any{
		"username": "ex" + hex.EncodeToString(b[:]), "password": "a long enough password",
		"device": map[string]any{"name": "extract", "platform": "linux"},
	})
	expect(rec, http.StatusOK, "register")
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}

	req := proto.KnowledgeExtract{
		Kind: "knowledge", Name: "orchard",
		Sources: []proto.KnowledgeSource{{
			Agent: "claude", Key: "s1", Title: "orchard",
			Text: "apple trees need two varieties to set fruit",
		}},
	}
	rec = do(h, "POST", "/v2/knowledge/extract", one.Token, req)
	expect(rec, http.StatusServiceUnavailable, "extract without a model")

	// a model that answers with a fenced JSON object
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{
			{"message": map[string]string{"content": "```json\n{\"name\":\"Orchard notes\",\"description\":\"How to set fruit\",\"text\":\"# Orchard\\nTwo varieties.\"}\n```"}},
		}})
	}))
	defer model.Close()
	withModel := (&Server{Store: pg, Registration: true, MaxPush: 4 << 20, Model: llm.New(model.URL, "test", "")}).Handler()
	rec = do(withModel, "POST", "/v2/knowledge/extract", one.Token, req)
	expect(rec, http.StatusOK, "extract")
	var got proto.KnowledgeExtracted
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "Orchard notes" || got.Description != "How to set fruit" || got.Text != "# Orchard\nTwo varieties." || len(got.Sources) != 1 {
		t.Fatalf("extracted = %+v", got)
	}

	// a model that ignores the format: its prose is still usable
	prose := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{
			{"message": map[string]string{"content": "Two varieties, that is the whole trick."}},
		}})
	}))
	defer prose.Close()
	withProse := (&Server{Store: pg, Registration: true, MaxPush: 4 << 20, Model: llm.New(prose.URL, "test", "")}).Handler()
	rec = do(withProse, "POST", "/v2/knowledge/extract", one.Token, req)
	expect(rec, http.StatusOK, "prose extract")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != "Two varieties, that is the whole trick." || got.Name != "orchard" {
		t.Fatalf("prose extracted = %+v", got)
	}

	rec = do(withModel, "POST", "/v2/knowledge/extract", one.Token, proto.KnowledgeExtract{})
	expect(rec, http.StatusBadRequest, "extract with no sources")
}
