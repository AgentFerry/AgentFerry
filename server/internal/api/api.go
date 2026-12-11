// Package api is the server's HTTP surface: accounts and devices sign in,
// clients push and list their projects and sessions, the user shares items
// between devices, and the library is kept and handed out. Every route but
// signing in and the health check is one device's, under one account.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"

	"github.com/agentferry/agentferry/server/internal/embed"
	"github.com/agentferry/agentferry/server/internal/llm"
	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// Server is the API over a store.
type Server struct {
	Store        store.Store
	Registration bool  // whether new accounts may be made over the API
	MaxPush      int64 // the largest push body taken
	// Version is this server's build, reported by /v2/info.
	Version string
	// MinClient is the oldest client this server takes writes from; older
	// clients may still read and sign in, so a computer left behind loses no
	// data while it updates.
	MinClient string
	// Embedder embeds knowledge chunks and queries. It is nil, or not
	// Enabled, when this deployment has no provider: the knowledge base then
	// stores and searches by words.
	Embedder *embed.Client
	// Model writes knowledge documents from chosen conversations when the
	// user asks. nil, or not Enabled, when this deployment has none:
	// extraction then answers 503 and nothing else changes.
	Model *llm.Client
	// DataDir is where task definitions are stored. The server does not run them.
	DataDir string

	limitMu sync.Mutex
	limit   *loginLimit
}

// loginLimitFor is the failed sign-in counter, made the first time one is
// needed so a Server built in a test needs no constructor.
func (s *Server) loginLimitFor() *loginLimit {
	s.limitMu.Lock()
	defer s.limitMu.Unlock()
	if s.limit == nil {
		s.limit = &loginLimit{}
	}
	return s.limit
}

// Handler is every route. Every answer carries the protocol and the
// features this client and the server have in common, so a client learns
// what it may call without asking again.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v2/info", s.info)
	mux.HandleFunc("POST /v2/accounts/register", s.register)
	mux.HandleFunc("POST /v2/accounts/login", s.login)

	auth := s.withDevice
	mux.HandleFunc("GET /v2/me", auth(s.me))
	mux.HandleFunc("GET /v2/devices", auth(s.devices))
	mux.HandleFunc("POST /v2/devices/heartbeat", auth(s.heartbeat))
	mux.HandleFunc("GET /v2/tasks", auth(s.listTasks))
	mux.HandleFunc("POST /v2/tasks", auth(s.putTask))
	mux.HandleFunc("DELETE /v2/devices/{id}", auth(s.revokeDevice))

	mux.HandleFunc("POST /v2/sync/push", auth(s.push))
	mux.HandleFunc("GET /v2/sync/projects", auth(s.projects))
	mux.HandleFunc("GET /v2/sync/sessions", auth(s.sessions))
	mux.HandleFunc("GET /v2/sync/sessions/{agent}/{key}", auth(s.session))
	mux.HandleFunc("GET /v2/sync/tombstones", auth(s.tombstones))
	mux.HandleFunc("GET /v2/sync/meta", auth(s.meta))
	mux.HandleFunc("GET /v2/sync/conflicts", auth(s.conflicts))
	mux.HandleFunc("POST /v2/sync/share", auth(s.share))
	mux.HandleFunc("POST /v2/sync/share/preview", auth(s.sharePreview))
	mux.HandleFunc("GET /v2/sync/inbox", auth(s.inbox))
	mux.HandleFunc("POST /v2/sync/inbox/{id}/ack", auth(s.ack))
	mux.HandleFunc("GET /v2/sync/inbox/{id}/preview", auth(s.inboxPreview))

	mux.HandleFunc("PUT /v2/library/items", auth(s.putLibrary))
	mux.HandleFunc("GET /v2/library/items", auth(s.library))
	mux.HandleFunc("GET /v2/library/items/{id}", auth(s.libraryItem))
	mux.HandleFunc("DELETE /v2/library/items/{id}", auth(s.deleteLibrary))

	mux.HandleFunc("POST /v2/knowledge/ingest", auth(s.ingestKnowledge))
	mux.HandleFunc("GET /v2/knowledge/search", auth(s.searchKnowledge))
	mux.HandleFunc("POST /v2/knowledge/extract", auth(s.extractKnowledge))

	admin := s.withAdmin
	mux.HandleFunc("GET /v2/admin/accounts", admin(s.adminAccounts))
	mux.HandleFunc("POST /v2/admin/accounts", admin(s.adminCreateAccount))
	mux.HandleFunc("POST /v2/admin/accounts/{id}/password", admin(s.adminSetPassword))
	mux.HandleFunc("POST /v2/admin/accounts/{id}/admin", admin(s.adminSetAdmin))
	mux.HandleFunc("POST /v2/admin/accounts/{id}/disabled", admin(s.adminSetDisabled))
	mux.HandleFunc("GET /v2/admin/accounts/{id}/projects", admin(s.adminProjects))
	mux.HandleFunc("GET /v2/admin/accounts/{id}/sessions", admin(s.adminSessions))
	mux.HandleFunc("GET /v2/admin/accounts/{id}/audit", admin(s.adminAudit))

	return s.withNegotiation(mux)
}

// features are what this server's protocol offers; a client works by the
// intersection with the ones it knows.
var features = proto.Features

// negotiationKey carries a request's negotiation in its context.
type negotiationKey struct{}

// negotiationOf is what this request settled on; the server's own when the
// client named nothing.
func negotiationOf(r *http.Request) proto.Negotiation {
	if n, ok := r.Context().Value(negotiationKey{}).(proto.Negotiation); ok {
		return n
	}
	return proto.Negotiation{Protocol: proto.Protocol, Features: features}
}

// withNegotiation reads the protocol and features a client names (headers
// on every call, query on /v2/info) and answers with the intersection in
// X-AgentFerry-Protocol and X-AgentFerry-Features.
func (s *Server) withNegotiation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		p, named := clientProtocol(r)
		f, featuresNamed := clientFeatures(r)
		n := proto.Negotiate(p, f)
		rw.Header().Set("X-AgentFerry-Protocol", fmt.Sprint(n.Protocol))
		if len(n.Features) > 0 {
			rw.Header().Set("X-AgentFerry-Features", strings.Join(n.Features, ","))
		}
		r = r.WithContext(context.WithValue(r.Context(), negotiationKey{}, n))
		if named || featuresNamed {
			r = r.WithContext(context.WithValue(r.Context(), negotiationNamedKey{}, true))
		}
		next.ServeHTTP(rw, r)
	})
}

// negotiationNamedKey says whether a request named a protocol or features at
// all, so /v2/info can leave the answer's Negotiated out for an old client.
type negotiationNamedKey struct{}

// clientProtocol is X-AgentFerry-Protocol, or the info route's ?protocol=.
func clientProtocol(r *http.Request) (int, bool) {
	v := r.Header.Get("X-AgentFerry-Protocol")
	if v == "" {
		v = r.URL.Query().Get("protocol")
	}
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 1 {
		return 0, true
	}
	return n, true
}

// clientFeatures is X-AgentFerry-Features, or the info route's ?features=,
// comma separated.
func clientFeatures(r *http.Request) ([]string, bool) {
	v := r.Header.Get("X-AgentFerry-Features")
	if v == "" {
		v = r.URL.Query().Get("features")
	}
	if v == "" {
		return nil, false
	}
	return strings.Split(v, ","), true
}

func (s *Server) info(rw http.ResponseWriter, r *http.Request) {
	v := s.Version
	if v == "" {
		v = "dev"
	}
	out := proto.ServerInfo{
		Service:      "agentferry-server",
		Version:      v,
		Protocol:     proto.Protocol,
		Features:     features,
		MinClient:    s.MinClient,
		Registration: s.Registration,
	}
	if named, _ := r.Context().Value(negotiationNamedKey{}).(bool); named {
		n := negotiationOf(r)
		out.Negotiated = &n
	}
	writeJSON(rw, http.StatusOK, out)
}

func (s *Server) health(rw http.ResponseWriter, r *http.Request) {
	writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "service": "agentferry-server"})
}

// deviceCall is a request already signed in: the device and its account.
type deviceCall struct {
	Device  proto.Device
	Account proto.Account
}

type ctxKey struct{}

func callOf(r *http.Request) deviceCall {
	if c, ok := r.Context().Value(ctxKey{}).(deviceCall); ok {
		return c
	}
	return deviceCall{}
}

// withDevice is the bearer-token check: the device the token was issued to,
// and the account it belongs to. It also notes the device was here.
func (s *Server) withDevice(next http.HandlerFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		token, ok := bearer(r)
		if !ok {
			writeErr(rw, http.StatusUnauthorized, "sign in first")
			return
		}
		device, account, err := s.Store.DeviceByToken(r.Context(), tokenHash(token))
		if errors.Is(err, store.ErrNotFound) {
			writeErr(rw, http.StatusUnauthorized, "this device's sign-in is no longer valid")
			return
		}
		if err != nil {
			writeErr(rw, http.StatusInternalServerError, "the server could not read this sign-in")
			return
		}
		_ = s.Store.TouchDevice(r.Context(), device.ID)
		// A client below the floor may read everything it could before, but
		// not write with meanings this server may have changed.
		if v := r.Header.Get("X-AgentFerry-Client"); v != "" &&
			r.Method != http.MethodGet && r.Method != http.MethodHead && clientTooOld(v, s.MinClient) {
			writeErr(rw, http.StatusUpgradeRequired,
				"this server takes writes from AgentFerry "+s.MinClient+" or newer; update this computer")
			return
		}
		next(rw, r.WithContext(context.WithValue(r.Context(), ctxKey{}, deviceCall{Device: device, Account: account})))
	}
}

func bearer(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 7 || !strings.EqualFold(h[:7], "Bearer ") {
		return "", false
	}
	t := strings.TrimSpace(h[7:])
	return t, t != ""
}

// newToken is a device token, shown once. The prefix says what it is, so a
// token pasted somewhere it should not be is recognizable.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "afs_" + base64.RawURLEncoding.EncodeToString(b), nil
}

// tokenHash is what the database keeps: the token itself is never stored.
func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// writeJSON is v as JSON, with the status.
func writeJSON(rw http.ResponseWriter, code int, v any) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(code)
	if err := json.NewEncoder(rw).Encode(v); err != nil {
		log.Printf("api: write: %v", err)
	}
}

// writeErr is {"error": message}, with the status.
func writeErr(rw http.ResponseWriter, code int, msg string) {
	writeJSON(rw, code, map[string]string{"error": msg})
}

// readJSON decodes a request body of at most max bytes into v. A client that
// negotiated the zstd feature may send it compressed, saying so in
// Content-Encoding; the limit is on what the JSON comes to either way.
func readJSON(rw http.ResponseWriter, r *http.Request, max int64, v any) bool {
	if r.Body == nil {
		writeErr(rw, http.StatusBadRequest, "the request has no body")
		return false
	}
	var body io.Reader = http.MaxBytesReader(rw, r.Body, max)
	switch enc := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))); enc {
	case "", "identity":
	case "zstd":
		zr, err := zstd.NewReader(body)
		if err != nil {
			writeErr(rw, http.StatusBadRequest, "the compressed request doesn't parse: "+err.Error())
			return false
		}
		defer zr.Close()
		body = zr
	default:
		writeErr(rw, http.StatusUnsupportedMediaType, "the request can be sent plain or compressed with zstd")
		return false
	}
	data, err := io.ReadAll(io.LimitReader(body, max+1))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(rw, http.StatusRequestEntityTooLarge, "the request is larger than this server takes")
			return false
		}
		writeErr(rw, http.StatusBadRequest, "the request couldn't be read: "+err.Error())
		return false
	}
	if int64(len(data)) > max {
		writeErr(rw, http.StatusRequestEntityTooLarge, "the request is larger than this server takes")
		return false
	}
	if err := json.Unmarshal(data, v); err != nil {
		writeErr(rw, http.StatusBadRequest, "the request doesn't parse: "+err.Error())
		return false
	}
	return true
}
