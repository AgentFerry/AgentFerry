package api

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/agentferry/agentferry/server/internal/password"
	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// withAdmin is a call from an administrator. The account check is one place,
// so an administrative route cannot forget it; the account's own routes never
// take another account's id.
func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.withDevice(func(rw http.ResponseWriter, r *http.Request) {
		c := callOf(r)
		if !c.Account.Admin {
			writeErr(rw, http.StatusForbidden, "only an administrator may do this")
			return
		}
		next(rw, r)
	})
}

// targetAccount is the account id in the path, and that account.
func (s *Server) targetAccount(rw http.ResponseWriter, r *http.Request) (proto.Account, bool) {
	a, err := s.Store.AccountByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such account")
		return a, false
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the account could not be read")
		return a, false
	}
	return a, true
}

// note records an administrative action on the account it was about.
func (s *Server) note(r *http.Request, accountID, action, target, detail string) {
	c := callOf(r)
	if err := s.Store.Audit(r.Context(), accountID, c.Account.ID, c.Account.Username, action, target, detail); err != nil {
		// An action that happened but was not written down is still better
		// answered than failed; the log says so.
		log.Printf("audit %s %s: %v", action, target, err)
	}
}

func (s *Server) adminAccounts(rw http.ResponseWriter, r *http.Request) {
	accounts, err := s.Store.Accounts(r.Context())
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the accounts could not be listed")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"accounts": accounts})
}

func (s *Server) adminCreateAccount(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		Admin       bool   `json:"admin"`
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
	if in.Admin {
		if err := s.Store.SetAccountAdmin(r.Context(), account.ID, true); err != nil {
			writeErr(rw, http.StatusInternalServerError, "the account could not be made an administrator")
			return
		}
		account.Admin = true
	}
	s.note(r, account.ID, "account.create", account.Username, "made by an administrator")
	writeJSON(rw, http.StatusOK, map[string]any{"account": account})
}

func (s *Server) adminSetPassword(rw http.ResponseWriter, r *http.Request) {
	target, ok := s.targetAccount(rw, r)
	if !ok {
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !readJSON(rw, r, 1<<16, &in) {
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
	if err := s.Store.SetAccountPassword(r.Context(), target.ID, hash); err != nil {
		writeErr(rw, http.StatusInternalServerError, "the password could not be set")
		return
	}
	s.note(r, target.ID, "account.password", target.Username, "reset by an administrator")
	rw.WriteHeader(http.StatusNoContent)
}

// lastAdmin says whether id is the only administrator left.
func (s *Server) lastAdmin(r *http.Request, id string) bool {
	accounts, err := s.Store.Accounts(r.Context())
	if err != nil {
		return true // refuse rather than leave the server without one
	}
	admins := 0
	for _, a := range accounts {
		if a.Admin && !a.Disabled {
			admins++
			if a.ID != id {
				return false
			}
		}
	}
	return admins <= 1
}

func (s *Server) adminSetAdmin(rw http.ResponseWriter, r *http.Request) {
	target, ok := s.targetAccount(rw, r)
	if !ok {
		return
	}
	var in struct {
		Admin *bool `json:"admin"`
	}
	if !readJSON(rw, r, 1<<16, &in) {
		return
	}
	if in.Admin == nil {
		writeErr(rw, http.StatusBadRequest, "say whether admin is true or false")
		return
	}
	c := callOf(r)
	if !*in.Admin {
		if target.ID == c.Account.ID {
			writeErr(rw, http.StatusBadRequest, "you cannot take your own administrator rights away")
			return
		}
		if target.Admin && s.lastAdmin(r, target.ID) {
			writeErr(rw, http.StatusConflict, "the server would be left without an administrator")
			return
		}
	}
	if err := s.Store.SetAccountAdmin(r.Context(), target.ID, *in.Admin); err != nil {
		writeErr(rw, http.StatusInternalServerError, "the account could not be changed")
		return
	}
	state := "admin.grant"
	if !*in.Admin {
		state = "admin.revoke"
	}
	s.note(r, target.ID, state, target.Username, "")
	rw.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminSetDisabled(rw http.ResponseWriter, r *http.Request) {
	target, ok := s.targetAccount(rw, r)
	if !ok {
		return
	}
	var in struct {
		Disabled *bool `json:"disabled"`
	}
	if !readJSON(rw, r, 1<<16, &in) {
		return
	}
	if in.Disabled == nil {
		writeErr(rw, http.StatusBadRequest, "say whether disabled is true or false")
		return
	}
	c := callOf(r)
	if *in.Disabled {
		if target.ID == c.Account.ID {
			writeErr(rw, http.StatusBadRequest, "you cannot disable your own account")
			return
		}
		if target.Admin && s.lastAdmin(r, target.ID) {
			writeErr(rw, http.StatusConflict, "the server would be left without an administrator")
			return
		}
	}
	if err := s.Store.SetAccountDisabled(r.Context(), target.ID, *in.Disabled); err != nil {
		writeErr(rw, http.StatusInternalServerError, "the account could not be changed")
		return
	}
	action := "account.enable"
	if *in.Disabled {
		action = "account.disable"
	}
	s.note(r, target.ID, action, target.Username, "")
	rw.WriteHeader(http.StatusNoContent)
}

// adminProjects is another account's projects: the one explicit path that
// reads across accounts, so it is an administrator's and it is written down.
func (s *Server) adminProjects(rw http.ResponseWriter, r *http.Request) {
	target, ok := s.targetAccount(rw, r)
	if !ok {
		return
	}
	projects, err := s.Store.Projects(r.Context(), target.ID, "")
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the projects could not be listed")
		return
	}
	s.note(r, target.ID, "admin.view.projects", target.Username, strconv.Itoa(len(projects)))
	writeJSON(rw, http.StatusOK, map[string]any{"projects": projects})
}

func (s *Server) adminSessions(rw http.ResponseWriter, r *http.Request) {
	target, ok := s.targetAccount(rw, r)
	if !ok {
		return
	}
	f := proto.SessionFilter{
		Device:  r.URL.Query().Get("device"),
		Agent:   r.URL.Query().Get("agent"),
		Project: r.URL.Query().Get("project"),
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		f.Limit = n
	}
	sessions, err := s.Store.Sessions(r.Context(), target.ID, f)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the sessions could not be listed")
		return
	}
	s.note(r, target.ID, "admin.view.sessions", target.Username, strconv.Itoa(len(sessions)))
	writeJSON(rw, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) adminAudit(rw http.ResponseWriter, r *http.Request) {
	target, ok := s.targetAccount(rw, r)
	if !ok {
		return
	}
	limit := 100
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = n
	}
	events, err := s.Store.AuditEvents(r.Context(), target.ID, limit)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the log could not be read")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"events": events})
}
