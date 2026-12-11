package api

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

func (s *Server) push(rw http.ResponseWriter, r *http.Request) {
	var in proto.Push
	if !readJSON(rw, r, s.MaxPush, &in) {
		return
	}
	if len(in.Sessions) > 5000 || len(in.Projects) > 5000 {
		writeErr(rw, http.StatusBadRequest, "a push takes at most 5000 projects and 5000 sessions")
		return
	}
	for _, p := range in.Projects {
		if strings.TrimSpace(p.Key) == "" {
			writeErr(rw, http.StatusBadRequest, "every project needs its folder as its key")
			return
		}
	}
	for _, x := range in.Sessions {
		if strings.TrimSpace(x.Agent) == "" || strings.TrimSpace(x.Key) == "" {
			writeErr(rw, http.StatusBadRequest, "every session needs its agent and its key")
			return
		}
	}
	c := callOf(r)
	out, err := s.Store.Push(r.Context(), c.Account.ID, c.Device.ID, in)
	if err != nil {
		log.Printf("api: push from device %s: %v", c.Device.ID, err)
		writeErr(rw, http.StatusInternalServerError, "the push could not be stored")
		return
	}
	writeJSON(rw, http.StatusOK, out)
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
