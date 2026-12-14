package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// pushStore is a store enough of a push's path to test the API around it:
// the pushes it took, and the answers kept for request ids.
type pushStore struct {
	store.Store
	pushes   int
	took     []proto.Push
	idem     map[string]store.IdempotentPush
	failures []proto.PushFailure
}

func newPushStore() *pushStore {
	return &pushStore{idem: map[string]store.IdempotentPush{}}
}

func (f *pushStore) Push(_ context.Context, _, _ string, p proto.Push) (proto.PushResult, error) {
	f.pushes++
	f.took = append(f.took, p)
	return proto.PushResult{Projects: len(p.Projects), Sessions: len(p.Sessions), Removed: len(p.Removed)}, nil
}

func (f *pushStore) IdempotentPush(_ context.Context, _, key string) (store.IdempotentPush, bool, error) {
	out, ok := f.idem[key]
	return out, ok, nil
}

func (f *pushStore) SaveIdempotentPush(_ context.Context, _, key string, out store.IdempotentPush) error {
	if out.Status == 0 {
		out.Status = http.StatusOK
	}
	f.idem[key] = out
	return nil
}

func (f *pushStore) RecordPushFailures(_ context.Context, _, _ string, failures []proto.PushFailure) error {
	f.failures = append(f.failures, failures...)
	return nil
}

// callPush is a signed-in push request, as the middleware would have made
// it, with the request id the client sent.
func callPush(s *Server, requestID, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/v2/sync/push", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if requestID != "" {
		r.Header.Set(requestIDHeader, requestID)
	}
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, deviceCall{
		Device:  proto.Device{ID: "device-1"},
		Account: proto.Account{ID: "account-1"},
	}))
	w := httptest.NewRecorder()
	if requestID != "" {
		// withRequestID puts this on the answer; a direct call sets it too.
		w.Header().Set(requestIDHeader, requestID)
	}
	s.push(w, r)
	return w
}

// TestPushReplaysOneAnswer: the same request id and body is answered from
// what was kept, not stored twice; the same id with another body is refused.
func TestPushReplaysOneAnswer(t *testing.T) {
	fs := newPushStore()
	s := &Server{Store: fs, MaxPush: 1 << 20}
	body := `{"projects":[],"sessions":[{"agent":"claude","key":"s1","payload":{"parts":[]}}]}`

	first := callPush(s, "req-1", body)
	if first.Code != http.StatusOK {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	if fs.pushes != 1 {
		t.Fatalf("pushes after first: %d", fs.pushes)
	}
	var firstResult proto.PushResult
	if err := json.Unmarshal(first.Body.Bytes(), &firstResult); err != nil {
		t.Fatal(err)
	}

	second := callPush(s, "req-1", body)
	if second.Code != http.StatusOK {
		t.Fatalf("second: %d %s", second.Code, second.Body)
	}
	if fs.pushes != 1 {
		t.Fatalf("a replayed push reached the store: %d", fs.pushes)
	}
	if second.Body.String() != first.Body.String() {
		t.Fatalf("replay differs:\n first %s\nsecond %s", first.Body, second.Body)
	}

	other := callPush(s, "req-1", `{"projects":[],"sessions":[]}`)
	if other.Code != http.StatusConflict {
		t.Fatalf("other body with same id: %d %s", other.Code, other.Body)
	}
	var e struct {
		Code    string `json:"code"`
		Message string `json:"error"`
	}
	if err := json.Unmarshal(other.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if e.Code != "idempotency_mismatch" || e.Message == "" {
		t.Fatalf("answer: %+v", e)
	}
	if fs.pushes != 1 {
		t.Fatalf("the refused push reached the store: %d", fs.pushes)
	}
}

// TestPushWithoutRequestIDIsNotRemembered: a client that names no id gets
// the old behaviour, so two calls are two pushes.
func TestPushWithoutRequestIDIsNotRemembered(t *testing.T) {
	fs := newPushStore()
	s := &Server{Store: fs, MaxPush: 1 << 20}
	body := `{"projects":[],"sessions":[{"agent":"claude","key":"s1","payload":{"parts":[]}}]}`
	for i := 0; i < 2; i++ {
		if w := callPush(s, "", body); w.Code != http.StatusOK {
			t.Fatalf("call %d: %d %s", i, w.Code, w.Body)
		}
	}
	if fs.pushes != 2 {
		t.Fatalf("pushes: %d", fs.pushes)
	}
}

// TestPushStoresTheRestWhenOneItemIsBad: a batch is not lost because of one
// unusable item, and the answer names it.
func TestPushStoresTheRestWhenOneItemIsBad(t *testing.T) {
	fs := newPushStore()
	s := &Server{Store: fs, MaxPush: 1 << 20}
	body := `{"projects":[],"sessions":[
		{"agent":"claude","key":"good","payload":{"parts":[]}},
		{"agent":"claude","key":"bad","payload":[1,2]}
	]}`
	w := callPush(s, "req-bad", body)
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if fs.pushes != 1 || len(fs.took) != 1 || len(fs.took[0].Sessions) != 1 {
		t.Fatalf("store took: %+v", fs.took)
	}
	if fs.took[0].Sessions[0].Key != "good" {
		t.Fatalf("stored session: %+v", fs.took[0].Sessions[0])
	}
	var out proto.PushResult
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Sessions != 1 || len(out.Failed) != 1 || out.Failed[0].Key != "bad" {
		t.Fatalf("answer: %+v", out)
	}
	if len(fs.failures) != 1 || fs.failures[0].Key != "bad" {
		t.Fatalf("failures kept: %+v", fs.failures)
	}
}
