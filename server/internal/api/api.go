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
	"log"
	"net/http"
	"strings"
	"sync"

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

// Handler is every route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v2/info", s.info)
	mux.HandleFunc("POST /v2/accounts/register", s.register)
	mux.HandleFunc("POST /v2/accounts/login", s.login)

	auth := s.withDevice
	mux.HandleFunc("GET /v2/me", auth(s.me))
	mux.HandleFunc("GET /v2/devices", auth(s.devices))
	mux.HandleFunc("DELETE /v2/devices/{id}", auth(s.revokeDevice))

	mux.HandleFunc("POST /v2/sync/push", auth(s.push))
	mux.HandleFunc("GET /v2/sync/projects", auth(s.projects))
	mux.HandleFunc("GET /v2/sync/sessions", auth(s.sessions))
	mux.HandleFunc("GET /v2/sync/sessions/{agent}/{key}", auth(s.session))
	mux.HandleFunc("POST /v2/sync/share", auth(s.share))
	mux.HandleFunc("GET /v2/sync/inbox", auth(s.inbox))
	mux.HandleFunc("POST /v2/sync/inbox/{id}/ack", auth(s.ack))

	mux.HandleFunc("PUT /v2/library/items", auth(s.putLibrary))
	mux.HandleFunc("GET /v2/library/items", auth(s.library))
	mux.HandleFunc("GET /v2/library/items/{id}", auth(s.libraryItem))
	mux.HandleFunc("DELETE /v2/library/items/{id}", auth(s.deleteLibrary))

	admin := s.withAdmin
	mux.HandleFunc("GET /v2/admin/accounts", admin(s.adminAccounts))
	mux.HandleFunc("POST /v2/admin/accounts", admin(s.adminCreateAccount))
	mux.HandleFunc("POST /v2/admin/accounts/{id}/password", admin(s.adminSetPassword))
	mux.HandleFunc("POST /v2/admin/accounts/{id}/admin", admin(s.adminSetAdmin))
	mux.HandleFunc("POST /v2/admin/accounts/{id}/disabled", admin(s.adminSetDisabled))
	mux.HandleFunc("GET /v2/admin/accounts/{id}/projects", admin(s.adminProjects))
	mux.HandleFunc("GET /v2/admin/accounts/{id}/sessions", admin(s.adminSessions))
	mux.HandleFunc("GET /v2/admin/accounts/{id}/audit", admin(s.adminAudit))

	return mux
}

// features are what this server's protocol offers; a client works by the
// intersection with the ones it knows.
var features = []string{"accounts", "devices", "sync", "share", "inbox", "library", "admin", "audit"}

func (s *Server) info(rw http.ResponseWriter, r *http.Request) {
	v := s.Version
	if v == "" {
		v = "dev"
	}
	writeJSON(rw, http.StatusOK, proto.ServerInfo{
		Service:      "agentferry-server",
		Version:      v,
		Protocol:     2,
		Features:     features,
		MinClient:    s.MinClient,
		Registration: s.Registration,
	})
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

// readJSON decodes a request body of at most max bytes into v.
func readJSON(rw http.ResponseWriter, r *http.Request, max int64, v any) bool {
	if r.Body == nil {
		writeErr(rw, http.StatusBadRequest, "the request has no body")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(rw, r.Body, max))
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(rw, http.StatusRequestEntityTooLarge, "the request is larger than this server takes")
			return false
		}
		writeErr(rw, http.StatusBadRequest, "the request doesn't parse: "+err.Error())
		return false
	}
	return true
}
