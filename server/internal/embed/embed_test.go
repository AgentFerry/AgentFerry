package embed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbedKeepsTheTextsOrder(t *testing.T) {
	var sawModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("authorization = %q", got)
		}
		var in struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		sawModel = in.Model
		// answered newest first: the client must put them back in order
		var data []map[string]any
		for i := len(in.Input) - 1; i >= 0; i-- {
			v := make([]float32, Dim)
			v[0] = float32(i + 1)
			data = append(data, map[string]any{"index": i, "embedding": v})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()
	c := New(srv.URL, "test-embed", "test-key")
	if !c.Enabled() {
		t.Fatal("a client with a url is not enabled")
	}
	vecs, err := c.Embed(context.Background(), []string{"one", "two", "three"})
	if err != nil {
		t.Fatal(err)
	}
	if sawModel != "test-embed" {
		t.Fatalf("model sent = %q", sawModel)
	}
	if len(vecs) != 3 || vecs[0][0] != 1 || vecs[2][0] != 3 {
		t.Fatalf("vectors = %+v", vecs)
	}
}

func TestEmbedRefusesAnotherWidth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"index": 0, "embedding": []float32{1, 2, 3}}}})
	}))
	defer srv.Close()
	_, err := New(srv.URL, "small", "").Embed(context.Background(), []string{"one"})
	if err == nil || !strings.Contains(err.Error(), "dimensions") {
		t.Fatalf("err = %v", err)
	}
}

func TestEmbedErrorSaysWhatTheEndpointDid(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad input", http.StatusBadRequest)
	}))
	defer srv.Close()
	_, err := New(srv.URL, "m", "").Embed(context.Background(), []string{"one"})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("err = %v", err)
	}
}

func TestDisabledClient(t *testing.T) {
	if New("", "", "").Enabled() {
		t.Fatal("a client without a url is enabled")
	}
	if _, err := New("", "", "").Embed(context.Background(), []string{"x"}); err == nil {
		t.Fatal("a disabled client embedded")
	}
}
