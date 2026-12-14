package serverlink

// What the client reads from a server's refusal: the stable code, whether
// repeating can help, and the request id, and that a retryable answer is
// actually tried again while a refusal is not.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestAnswerCarriesCodeAndIsNotRetried(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad shape","code":"invalid_request","request_id":"req-9","retryable":false}`))
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, HTTP: &http.Client{}}
	_, err := c.Projects(context.Background())
	var ans *Answer
	if !errors.As(err, &ans) {
		t.Fatalf("want *Answer, got %T %v", err, err)
	}
	if ans.Status != http.StatusBadRequest || ans.Code != "invalid_request" || ans.RequestID != "req-9" || ans.Retryable {
		t.Fatalf("answer: %+v", ans)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("a refusal was retried: %d calls", got)
	}
}

func TestRetryableAnswerIsTriedAgain(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"busy","code":"rate_limited","retryable":true}`))
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, HTTP: &http.Client{}}
	_, err := c.Projects(context.Background())
	var ans *Answer
	if !errors.As(err, &ans) || ans.Status != http.StatusTooManyRequests || ans.Code != "rate_limited" || !ans.Retryable {
		t.Fatalf("answer: %#v %v", ans, err)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("calls = %d, want 3 tries", got)
	}
}
