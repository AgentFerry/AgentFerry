package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/agentferry/agentferry/server/internal/password"
	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// signedIn is what a register or login answers: the account, the device it
// made, and the token the device keeps (shown once).
type signedIn struct {
	Account proto.Account `json:"account"`
	Device  proto.Device  `json:"device"`
	Token   string        `json:"token"`
}

// usernameOK is a server account's name: letters, digits, dot, dash and
// underscore, 3 to 64 characters, kept as typed (compared case-blind).
func usernameOK(name string) bool {
	if len(name) < 3 || len(name) > 64 {
		return false
	}
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

func (s *Server) register(rw http.ResponseWriter, r *http.Request) {
	if !s.Registration {
		writeErr(rw, http.StatusForbidden, "this server does not take new accounts; ask its operator")
		return
	}
	var in struct {
		Username    string       `json:"username"`
		Password    string       `json:"password"`
		DisplayName string       `json:"display_name"`
		Device      proto.Device `json:"device"`
	}
	if !readJSON(rw, r, 1<<16, &in) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if !usernameOK(in.Username) {
		writeErr(rw, http.StatusBadRequest, "a username is 3-64 letters, digits, dots, dashes or underscores")
		return
	}
	if len(in.Password) < 8 || len(in.Password) > 1024 {
		writeErr(rw, http.StatusBadRequest, "a password is at least 8 characters")
		return
	}
	hash, err := password.Hash(in.Password)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the password could not be stored")
		return
	}
	account, err := s.Store.CreateAccount(r.Context(), in.Username, strings.TrimSpace(in.DisplayName), hash)
	if errors.Is(err, store.ErrTaken) {
		writeErr(rw, http.StatusConflict, "that username is taken")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the account could not be made")
		return
	}
	s.signIn(rw, r, account, in.Device)
}

func (s *Server) login(rw http.ResponseWriter, r *http.Request) {
	var in proto.Login
	if !readJSON(rw, r, 1<<16, &in) {
		return
	}
	key := loginKey(r, in.Username)
	limit := s.loginLimitFor()
	if limit.blocked(key) {
		writeErr(rw, http.StatusTooManyRequests,
			"too many wrong passwords for this name and computer; try again in a few minutes")
		return
	}
	account, hash, err := s.Store.AccountByUsername(r.Context(), strings.TrimSpace(in.Username))
	if errors.Is(err, store.ErrNotFound) {
		// the same answer as a wrong password: no account enumeration
		limit.fail(key)
		writeErr(rw, http.StatusUnauthorized, "the username or password is wrong")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the account could not be read")
		return
	}
	if err := password.Check(hash, in.Password); err != nil {
		limit.fail(key)
		writeErr(rw, http.StatusUnauthorized, "the username or password is wrong")
		return
	}
	limit.ok(key)
	s.signIn(rw, r, account, in.Device)
}

// signIn makes the device and answers with its token.
func (s *Server) signIn(rw http.ResponseWriter, r *http.Request, account proto.Account, in proto.Device) {
	token, err := newToken()
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the sign-in could not be made")
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "agentferry"
	}
	if len(name) > 120 {
		name = name[:120]
	}
	platform := strings.TrimSpace(in.Platform)
	if len(platform) > 120 {
		platform = platform[:120]
	}
	device, err := s.Store.CreateDevice(r.Context(), account.ID, name, platform, tokenHash(token))
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the device could not be signed in")
		return
	}
	device.Current = true
	writeJSON(rw, http.StatusOK, signedIn{Account: account, Device: device, Token: token})
}

func (s *Server) me(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	c.Device.Current = true
	writeJSON(rw, http.StatusOK, map[string]any{"account": c.Account, "device": c.Device})
}

func (s *Server) devices(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	devices, err := s.Store.Devices(r.Context(), c.Account.ID)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the devices could not be listed")
		return
	}
	for i := range devices {
		devices[i].Current = devices[i].ID == c.Device.ID
	}
	writeJSON(rw, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) revokeDevice(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	id := r.PathValue("id")
	// a device may sign itself out, as a client's Disconnect does; the token
	// it holds stops working with this row
	err := s.Store.RevokeDevice(r.Context(), c.Account.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such device in this account")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the device could not be revoked")
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}
