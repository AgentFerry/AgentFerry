package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

func (s *Server) push(rw http.ResponseWriter, r *http.Request) {
	var in proto.Push
	digest, ok := readJSONDigest(rw, r, s.MaxPush, &in)
	if !ok {
		return
	}
	if len(in.Sessions) > 5000 || len(in.Projects) > 5000 {
		writeErr(rw, http.StatusBadRequest, "a push takes at most 5000 projects and 5000 sessions")
		return
	}
	c := callOf(r)
	// One bad item is dropped by name and the rest is stored: a push is a
	// batch of a computer's work, not an all-or-nothing transaction.
	failures := cleanPush(&in)

	idem := requestIDFrom(r)
	if idem != "" {
		lock := s.idemLock(idem)
		lock.Lock()
		defer lock.Unlock()
		prev, found, err := s.Store.IdempotentPush(r.Context(), c.Account.ID, idem)
		if err != nil {
			log.Printf("api: idempotent push from device %s: %v", c.Device.ID, err)
			writeErr(rw, http.StatusInternalServerError, "the push could not be stored")
			return
		}
		if found {
			// The same request id with a different body is a client that
			// reused an id, not a retry: answering the first result would
			// silently drop the second request's changes.
			if prev.Fingerprint != digest {
				writeErrCode(rw, http.StatusConflict, "idempotency_mismatch",
					"this request id was already used for a different push", false)
				return
			}
			writeStored(rw, prev)
			return
		}
	}

	out, err := s.Store.Push(r.Context(), c.Account.ID, c.Device.ID, in)
	if err != nil {
		log.Printf("api: push from device %s: %v", c.Device.ID, err)
		writeErr(rw, http.StatusInternalServerError, "the push could not be stored")
		return
	}
	out.Failed = failures
	if len(failures) > 0 {
		// The push stands even when the record of what was wrong cannot be
		// written: the client is told in this answer either way.
		if err := s.Store.RecordPushFailures(r.Context(), c.Account.ID, c.Device.ID, failures); err != nil {
			log.Printf("api: push failures from device %s: %v", c.Device.ID, err)
		}
	}

	body, err := json.Marshal(out)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the push could not be stored")
		return
	}
	body = append(body, '\n')
	if idem != "" {
		if err := s.Store.SaveIdempotentPush(r.Context(), c.Account.ID, idem,
			store.IdempotentPush{Fingerprint: digest, Status: http.StatusOK, Body: body}); err != nil {
			// The push is stored; a retry will find the conversations
			// already there. Failing the answer now would make the client
			// resend a push that succeeded.
			log.Printf("api: keeping the answer to push %s: %v", idem, err)
		}
	}
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(http.StatusOK)
	if _, err := rw.Write(body); err != nil {
		log.Printf("api: write: %v", err)
	}
}

// writeStored answers with a push's kept answer, byte for byte, so a retry
// sees exactly what the first call saw.
func writeStored(rw http.ResponseWriter, p store.IdempotentPush) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(p.Status)
	if len(p.Body) == 0 {
		p.Body = []byte("{}\n")
	}
	if _, err := rw.Write(p.Body); err != nil {
		log.Printf("api: write: %v", err)
	}
}

// idemLock is the lock one request id takes: ids spread over a fixed set of
// mutexes, so the map cannot grow with every push.
func (s *Server) idemLock(key string) *sync.Mutex {
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h = (h ^ uint32(key[i])) * 16777619
	}
	return &s.idemLocks[h%uint32(len(s.idemLocks))]
}

// cleanPush drops the items a client sent that are not usable, names each
// one, and leaves the rest for the store. It also removes the NUL character
// Postgres cannot hold from what a non-Go client could have sent, except
// from an agent or a key, where a NUL means the identity is wrong.
func cleanPush(in *proto.Push) []proto.PushFailure {
	var failed []proto.PushFailure

	projects := make([]proto.Project, 0, len(in.Projects))
	for _, p := range in.Projects {
		key := strings.TrimSpace(p.Key)
		switch {
		case key == "":
			failed = append(failed, pushFailure("project", "", p.Key, "folder key is missing"))
			continue
		case strings.ContainsRune(key, 0):
			failed = append(failed, pushFailure("project", "", p.Key, "folder key contains a NUL character"))
			continue
		}
		p.Key = stripNUL(key)
		p.Name = stripNUL(p.Name)
		p.Path = stripNUL(p.Path)
		for i := range p.Agents {
			p.Agents[i] = stripNUL(p.Agents[i])
		}
		projects = append(projects, p)
	}
	in.Projects = projects

	sessions := make([]proto.Session, 0, len(in.Sessions))
	for _, x := range in.Sessions {
		agent, key := strings.TrimSpace(x.Agent), strings.TrimSpace(x.Key)
		switch {
		case agent == "" || key == "":
			failed = append(failed, pushFailure("session", x.Agent, x.Key,
				"session has no agent or no key"))
			continue
		case strings.ContainsRune(agent, 0) || strings.ContainsRune(key, 0):
			failed = append(failed, pushFailure("session", x.Agent, x.Key,
				"agent or key contains a NUL character"))
			continue
		}
		if len(x.Payload) > 0 && !isJSONObject(x.Payload) {
			failed = append(failed, pushFailure("session", agent, key,
				"payload is not a JSON object"))
			continue
		}
		x.Agent, x.Key = stripNUL(agent), stripNUL(key)
		x.Project = stripNUL(x.Project)
		x.Title = stripNUL(x.Title)
		x.Cwd = stripNUL(x.Cwd)
		x.Source = stripNUL(x.Source)
		if len(x.Payload) > 0 {
			x.Payload = json.RawMessage(stripNUL(string(x.Payload)))
		}
		for i := range x.Tags {
			x.Tags[i] = stripNUL(x.Tags[i])
		}
		sessions = append(sessions, x)
	}
	in.Sessions = sessions

	removed := make([]proto.Removed, 0, len(in.Removed))
	for _, rm := range in.Removed {
		kind := strings.ToLower(strings.TrimSpace(rm.Kind))
		key := strings.TrimSpace(rm.Key)
		switch kind {
		case "project":
			if key == "" || strings.ContainsRune(key, 0) {
				failed = append(failed, pushFailure("removal", "", rm.Key, "project removal has no usable key"))
				continue
			}
		case "session":
			agent, sessKey, cut := strings.Cut(key, ":")
			if !cut || agent == "" || sessKey == "" || strings.ContainsRune(key, 0) {
				failed = append(failed, pushFailure("removal", "", rm.Key,
					"a session removal is named agent:key"))
				continue
			}
		default:
			failed = append(failed, pushFailure("removal", "", rm.Key,
				"a removal is a project or a session, not "+rm.Kind))
			continue
		}
		removed = append(removed, proto.Removed{Kind: kind, Key: key})
	}
	in.Removed = removed
	return failed
}

func pushFailure(kind, agent, key, reason string) proto.PushFailure {
	return proto.PushFailure{Kind: kind, Agent: agent, Key: key, Reason: reason}
}

// stripNUL drops the NUL character, which Postgres's text and jsonb columns
// cannot hold; a push with one would otherwise fail every item in it.
func stripNUL(s string) string {
	if !strings.ContainsRune(s, 0) {
		return s
	}
	return strings.ReplaceAll(s, "\x00", "")
}

// isJSONObject says whether b is a JSON object (the shape of an archived
// conversation), ignoring the whitespace a client may add.
func isJSONObject(b []byte) bool {
	if !json.Valid(b) {
		return false
	}
	for _, c := range b {
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
	return false
}

// pushFailures is what this account's pushes carried and the server would
// not store, newest first: the dead letters behind a push's failed list.
func (s *Server) pushFailures(rw http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	c := callOf(r)
	out, err := s.Store.PushFailures(r.Context(), c.Account.ID, limit)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the failed items could not be listed")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"failures": out})
}

func (s *Server) projects(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	projects, err := s.Store.Projects(r.Context(), c.Account.ID, r.URL.Query().Get("device"))
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the projects could not be listed")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"projects": projects})
}

// tombstones is what was removed from the account's computers since a time,
// so a client drops the copies it took.
func (s *Server) tombstones(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	var since time.Time
	if q := r.URL.Query().Get("since"); q != "" {
		t, err := time.Parse(time.RFC3339, q)
		if err != nil {
			writeErr(rw, http.StatusBadRequest, "since is an RFC 3339 time")
			return
		}
		since = t
	}
	_, _ = s.Store.ExpireTombstones(r.Context(), c.Account.ID, time.Now().Add(-proto.TombstoneRetention))
	out, err := s.Store.Tombstones(r.Context(), c.Account.ID, since)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the removals could not be listed")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"tombstones": out})
}

func (s *Server) meta(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	var since time.Time
	if q := r.URL.Query().Get("since"); q != "" {
		t, err := time.Parse(time.RFC3339, q)
		if err != nil {
			writeErr(rw, http.StatusBadRequest, "since is an RFC 3339 time")
			return
		}
		since = t
	}
	out, err := s.Store.MetaEvents(r.Context(), c.Account.ID, since)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the title changes could not be listed")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"events": out})
}

func (s *Server) conflicts(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	out, err := s.Store.Conflicts(r.Context(), c.Account.ID)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the conflicts could not be listed")
		return
	}
	wm, err := s.Store.Watermark(r.Context(), c.Account.ID)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the sync watermark could not be read")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"conflicts": out, "watermark": wm})
}

func (s *Server) sessions(rw http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	c := callOf(r)
	sessions, err := s.Store.Sessions(r.Context(), c.Account.ID, proto.SessionFilter{
		Device:  q.Get("device"),
		Agent:   q.Get("agent"),
		Project: q.Get("project"),
		Limit:   limit,
	})
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the sessions could not be listed")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) session(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	device := r.URL.Query().Get("device")
	if device == "" {
		device = c.Device.ID
	}
	session, err := s.Store.Session(r.Context(), c.Account.ID, device, r.PathValue("agent"), r.PathValue("key"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such session in this account")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the session could not be read")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"session": session})
}

func (s *Server) timeline(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	t, err := s.Store.Timeline(r.Context(), c.Account.ID, r.PathValue("agent"), r.PathValue("key"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such session in this account")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the timeline could not be read")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"timeline": t})
}

func (s *Server) share(rw http.ResponseWriter, r *http.Request) {
	var in proto.Share
	if !readJSON(rw, r, 1<<20, &in) {
		return
	}
	if len(in.Items) == 0 {
		writeErr(rw, http.StatusBadRequest, "nothing to share")
		return
	}
	if len(in.Items) > 1000 || len(in.TargetDevices) > 1000 {
		writeErr(rw, http.StatusBadRequest, "a share takes at most 1000 items and 1000 devices")
		return
	}
	c := callOf(r)
	n, err := s.Store.Share(r.Context(), c.Account.ID, c.Device.ID, in)
	if err != nil {
		writeErr(rw, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"deliveries": n})
}

// sharePreview says what a share would hand each computer, and what it
// would meet there, before the user commits to it.
func (s *Server) sharePreview(rw http.ResponseWriter, r *http.Request) {
	var in proto.Preview
	if !readJSON(rw, r, 1<<20, &in) {
		return
	}
	if len(in.Items) == 0 {
		writeErr(rw, http.StatusBadRequest, "nothing to preview")
		return
	}
	if len(in.Items) > 1000 || len(in.TargetDevices) > 1000 {
		writeErr(rw, http.StatusBadRequest, "a preview takes at most 1000 items and 1000 devices")
		return
	}
	c := callOf(r)
	devices, err := s.Store.PreviewShare(r.Context(), c.Account.ID, c.Device.ID, in)
	if err != nil {
		writeErr(rw, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"devices": devices})
}

// inboxPreview is one delivery as this computer would take it now.
func (s *Server) inboxPreview(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	dev, err := s.Store.PreviewDelivery(r.Context(), c.Account.ID, c.Device.ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such delivery waiting here")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the delivery could not be previewed")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"preview": dev})
}

func (s *Server) inbox(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	includeAcked := r.URL.Query().Get("include_acked") == "1"
	out, err := s.Store.Inbox(r.Context(), c.Account.ID, c.Device.ID, includeAcked)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the inbox could not be read")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"deliveries": out})
}

func (s *Server) ack(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	err := s.Store.Ack(r.Context(), c.Account.ID, c.Device.ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such delivery waiting here")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the delivery could not be acknowledged")
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}
