package gateway

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/access"
	arch "github.com/agentferry/agentferry/engine/internal/archive"
)

// The conversation archive (agentferry's central conversations): a server
// the user runs themselves keeps the sessions every computer pushes to it,
// one folder for each user, one inside it for each agent, one JSON file for
// each conversation (package archive). It is answered with a gateway key
// from another computer, which is the user whose folder it is: a key is
// made for a person, and every computer of theirs that pushes with it lands
// in the same folder. From this computer itself, with no key, it is the
// whole archive, as the server's own user reads it.
//
// The archive is the way conversations travel to the server and back
// (agentferry archive push, pull and list on a desktop); the Library's
// prompts, skills and MCP servers already travel the other way through a
// Remote agentferry provider, and memory through the memory MCP server a
// key may be let use. Extraction — reading the archive to write the user's
// own knowledge and skills back into the server's Library — is the next
// step on top of this.

const (
	// ArchivePath is the archive as a whole: what it holds, by user.
	ArchivePath = arch.Path
	// ArchivePushPath takes one session: POST.
	ArchivePushPath = arch.PushPath
	// ArchiveSessionsPath lists what is archived: GET, with agent and limit.
	ArchiveSessionsPath = arch.SessionsPath
	// ArchiveSessionPath is one session: GET and DELETE.
	ArchiveSessionPath = arch.SessionPattern
	// ArchiveUsersPath is each user's folder and what it holds: GET.
	ArchiveUsersPath = arch.UsersPath
)

// archiveMaxBody is the most one pushed session is read to: a transcript's
// own parts are 400,000 characters (sessions' transcriptMax), before JSON.
const archiveMaxBody = 32 << 20

// archiveListMost is the most a listing answers without a limit asked for.
const archiveListMost = 200

func (s *Server) conversations() arch.Store { return arch.Default() }

func archiveError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"message": msg, "type": "invalid_request_error"}})
}

// archiveUserOf is the folder a request's key pushes into: the key's name,
// the person it was made for, else the key's own id. A key a user names
// "xiaohong" or "Family" is that user's folder.
func archiveUserOf(r *http.Request) string {
	who := access.Caller(r.Context())
	if n := strings.TrimSpace(who.KeyName); n != "" {
		return n
	}
	return who.KeyID
}

// archivePushUser is who a push is for: a request from another computer,
// with a gateway key. Pushing from this computer with no key has no user to
// put it under, and is refused; the server's own reads are not.
func archivePushUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	if access.Caller(r.Context()).KeyID == "" {
		archiveError(w, http.StatusForbidden, "the archive takes a push from a computer's agentferry with a gateway key: add one in Gateway → Gateway keys, and name it for the person it is for")
		return "", false
	}
	if fromBrowser(r) {
		archiveError(w, http.StatusForbidden, "the archive takes a push from agentferry on a computer, not from a web page")
		return "", false
	}
	return archiveUserOf(r), true
}

// archiveReadUser is whose archive a read answers: the request's key's own
// folder, or — from this computer with no key — every user's, all true.
func archiveReadUser(w http.ResponseWriter, r *http.Request) (user string, all, ok bool) {
	who := access.Caller(r.Context())
	if who.KeyID != "" {
		if fromBrowser(r) {
			archiveError(w, http.StatusForbidden, "the archive is read by agentferry on a computer, not by a web page")
			return "", false, false
		}
		return archiveUserOf(r), false, true
	}
	if !local(r) {
		archiveError(w, http.StatusUnauthorized, "the archive takes a gateway key from another computer")
		return "", false, false
	}
	return "", true, true
}

// archivePush keeps one session.
func (s *Server) archivePush(w http.ResponseWriter, r *http.Request) {
	user, ok := archivePushUser(w, r)
	if !ok {
		return
	}
	var in arch.Session
	r.Body = http.MaxBytesReader(w, r.Body, archiveMaxBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		archiveError(w, http.StatusBadRequest, "the session isn't JSON the archive reads: "+err.Error())
		return
	}
	in.User = user
	in.Source = cutChars(in.Source, 200)
	if in.Agent == "" || in.ID == "" {
		archiveError(w, http.StatusBadRequest, "a session needs its agent and its id")
		return
	}
	meta, added, err := s.conversations().Save(in)
	if err != nil {
		archiveError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": added, "session": meta})
}

// archiveSessions lists the archive's sessions, newest last activity first.
// A key reads its own folder; this computer with no key reads every folder.
func (s *Server) archiveSessions(w http.ResponseWriter, r *http.Request) {
	user, all, ok := archiveReadUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	agent := strings.TrimSpace(q.Get("agent"))
	list, err := s.conversations().List(user, agent)
	if err != nil {
		archiveError(w, http.StatusInternalServerError, err.Error())
		return
	}
	most := archiveListMost
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		most = min(n, archiveListMost*10)
	}
	more := 0
	if len(list) > most {
		more, list = len(list)-most, list[:most]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": user, "all": all, "sessions": list, "more": more,
	})
}

// archiveUsers is what each user's folder holds. A key is told of its own
// folder alone.
func (s *Server) archiveUsers(w http.ResponseWriter, r *http.Request) {
	user, all, ok := archiveReadUser(w, r)
	if !ok {
		return
	}
	users, err := s.conversations().Users()
	if err != nil {
		archiveError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !all {
		users = keepUser(users, user)
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func keepUser(users []arch.UserInfo, user string) []arch.UserInfo {
	for _, u := range users {
		if u.User == user {
			return []arch.UserInfo{u}
		}
	}
	return []arch.UserInfo{}
}

// archiveOne reads one session. With no key, from this computer, a session
// is looked for in every user's folder: one match is it, several are told
// apart by their user.
func (s *Server) archiveOne(w http.ResponseWriter, r *http.Request) {
	user, all, ok := archiveReadUser(w, r)
	if !ok {
		return
	}
	agent, id := r.PathValue("agent"), r.PathValue("id")
	if all {
		found, err := s.conversations().Find(agent, id)
		if err != nil {
			archiveError(w, http.StatusInternalServerError, err.Error())
			return
		}
		switch len(found) {
		case 0:
			archiveError(w, http.StatusNotFound, "no archived session "+agent+":"+id)
		case 1:
			writeJSON(w, http.StatusOK, found[0])
		default:
			users := make([]string, len(found))
			for i, f := range found {
				users[i] = f.User
			}
			archiveError(w, http.StatusConflict, "session "+agent+":"+id+" is archived for "+strings.Join(users, ", ")+": name the user, or read it from that user's key")
		}
		return
	}
	got, err := s.conversations().Get(user, agent, id)
	if errors.Is(err, arch.ErrNotFound) {
		archiveError(w, http.StatusNotFound, "no archived session "+agent+":"+id)
		return
	}
	if err != nil {
		archiveError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, got)
}

// archiveDelete removes one session from the archive.
func (s *Server) archiveDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := archivePushUser(w, r)
	if !ok {
		return
	}
	agent, id := r.PathValue("agent"), r.PathValue("id")
	if err := s.conversations().Delete(user, agent, id); errors.Is(err, arch.ErrNotFound) {
		archiveError(w, http.StatusNotFound, "no archived session "+agent+":"+id)
		return
	} else if err != nil {
		archiveError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// cutChars is s in at most n characters.
func cutChars(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
