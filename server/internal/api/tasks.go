package api

import (
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/agentferry/agentferry/server/internal/tasks"
)

func (s *Server) heartbeat(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	writeJSON(rw, http.StatusOK, map[string]any{
		"device_id":    c.Device.ID,
		"last_seen_at": time.Now().UTC(),
		"device_agent": false,
	})
}

func (s *Server) taskFile(accountID string) (string, error) {
	dir := s.DataDir
	if dir == "" {
		return "", os.ErrNotExist
	}
	return filepath.Join(dir, "tasks", accountID+".json"), nil
}

func (s *Server) listTasks(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	path, err := s.taskFile(c.Account.ID)
	if err != nil {
		writeErr(rw, http.StatusServiceUnavailable, "this server has no place to keep tasks")
		return
	}
	st, err := tasks.Open(path)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the tasks could not be read")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"tasks": st.List(), "device_agent": false})
}

func (s *Server) putTask(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	var in tasks.Def
	if !readJSON(rw, r, 1<<20, &in) {
		return
	}
	path, err := s.taskFile(c.Account.ID)
	if err != nil {
		writeErr(rw, http.StatusServiceUnavailable, "this server has no place to keep tasks")
		return
	}
	st, err := tasks.Open(path)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the tasks could not be read")
		return
	}
	// The signature is checked with the header, then forgotten. The file
	// keeps the definition only. This server does not run the task.
	secret := r.Header.Get("X-AgentFerry-Task-Secret")
	if err := st.Save(secret, in); err != nil {
		writeErr(rw, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "device_agent": false})
}
