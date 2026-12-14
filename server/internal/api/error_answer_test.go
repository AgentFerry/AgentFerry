package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestErrorAnswerHasWhatAClientBranchesOn: every error names a stable code,
// whether trying again can help, and the request it belongs to, while still
// carrying error for a client that only reads that.
func TestErrorAnswerHasWhatAClientBranchesOn(t *testing.T) {
	cases := []struct {
		status    int
		code      string
		retryable bool
	}{
		{http.StatusBadRequest, "invalid_request", false},
		{http.StatusUnauthorized, "unauthorized", false},
		{http.StatusConflict, "conflict", false},
		{http.StatusTooManyRequests, "rate_limited", true},
		{http.StatusServiceUnavailable, "unavailable", true},
		{http.StatusInternalServerError, "internal", true},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		w.Header().Set(requestIDHeader, "req-7")
		writeErr(w, c.status, "no")
		if w.Code != c.status {
			t.Fatalf("%d: status %d", c.status, w.Code)
		}
		var e struct {
			Error     string `json:"error"`
			Code      string `json:"code"`
			RequestID string `json:"request_id"`
			Retryable bool   `json:"retryable"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
			t.Fatalf("%d: %v: %s", c.status, err, w.Body)
		}
		if e.Error != "no" || e.Code != c.code || e.RequestID != "req-7" || e.Retryable != c.retryable {
			t.Fatalf("%d: %+v", c.status, e)
		}
	}
}

// TestRequestIDEchoed: a client's own id is kept when it is a usable one,
// and an unusable one is replaced rather than echoed.
func TestRequestIDEchoed(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/v2/info", nil)
	r.Header.Set(requestIDHeader, "abc-123")
	if got := requestIDFrom(r); got != "abc-123" {
		t.Fatalf("got %q", got)
	}
	r.Header.Set(requestIDHeader, "has a space")
	if got := requestIDFrom(r); got != "" {
		t.Fatalf("unusable id taken: %q", got)
	}
	r.Header.Del(requestIDHeader)
	r.Header.Set("Idempotency-Key", "idem-1")
	if got := requestIDFrom(r); got != "idem-1" {
		t.Fatalf("Idempotency-Key ignored: %q", got)
	}
}
