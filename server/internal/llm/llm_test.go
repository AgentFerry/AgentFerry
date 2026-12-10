package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatSendsBothMessages(t *testing.T) {
	var got struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{
			{"message": map[string]string{"content": "the answer"}},
		}})
	}))
	defer srv.Close()
	out, err := New(srv.URL, "test-model", "k").Chat(context.Background(), "be brief", "what?")
	if err != nil || out != "the answer" {
		t.Fatalf("chat = %q, %v", out, err)
	}
	if got.Model != "test-model" || len(got.Messages) != 2 ||
		got.Messages[0].Role != "system" || got.Messages[1].Content != "what?" {
		t.Fatalf("sent = %+v", got)
	}
}

func TestChatErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no model", http.StatusNotFound)
	}))
	defer srv.Close()
	if _, err := New(srv.URL, "m", "").Chat(context.Background(), "s", "u"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v", err)
	}
	if New("", "m", "").Enabled() || New("https://x", "", "").Enabled() {
		t.Fatal("a client without url and model is enabled")
	}
}
