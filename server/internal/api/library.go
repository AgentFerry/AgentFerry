package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/agentferry/agentferry/server/internal/proto"
	"github.com/agentferry/agentferry/server/internal/store"
)

// libraryView is one library item as the list shows it: the kind, the name,
// and a fingerprint of the payload. The payload itself is not in the list.
type libraryView struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Source      string `json:"source,omitempty"`
	Description string `json:"description,omitempty"`
	Fingerprint string `json:"fingerprint"`
}

// libraryKind is what the server keeps and hands out. A knowledge item is an
// extracted document; its chunks and vectors come with the knowledge module.
func libraryKind(k string) bool {
	switch k {
	case "skill", "mcp", "prompt", "knowledge", "instruction", "subagent", "memory":
		return true
	}
	return false
}

func (s *Server) putLibrary(rw http.ResponseWriter, r *http.Request) {
	var in proto.LibraryItem
	if !readJSON(rw, r, 16<<20, &in) {
		return
	}
	in.Kind = strings.TrimSpace(in.Kind)
	in.Name = strings.TrimSpace(in.Name)
	in.Version = strings.TrimSpace(in.Version)
	if !libraryKind(in.Kind) {
		writeErr(rw, http.StatusBadRequest, "an item is a skill, mcp, prompt, knowledge, instruction, subagent or memory")
		return
	}
	if in.Name == "" || len(in.Name) > 200 {
		writeErr(rw, http.StatusBadRequest, "an item needs a name, at most 200 characters")
		return
	}
	if len(in.Version) > 100 {
		writeErr(rw, http.StatusBadRequest, "a version is at most 100 characters")
		return
	}
	c := callOf(r)
	item, err := s.Store.PutLibrary(r.Context(), c.Account.ID, in)
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the item could not be stored")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"item": item})
}

func (s *Server) library(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	items, err := s.Store.Library(r.Context(), c.Account.ID, r.URL.Query().Get("kind"))
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the library could not be listed")
		return
	}
	out := make([]libraryView, 0, len(items))
	for _, it := range items {
		out = append(out, libraryView{
			ID: it.ID, Kind: it.Kind, Name: it.Name, Version: it.Version,
			Source: it.Source, Description: it.Description,
			Fingerprint: payloadFingerprint(it.Payload),
		})
	}
	writeJSON(rw, http.StatusOK, map[string]any{"items": out})
}

func payloadFingerprint(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:8])
}

func (s *Server) libraryItem(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	item, err := s.Store.LibraryItem(r.Context(), c.Account.ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such item in this account's library")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the item could not be read")
		return
	}
	writeJSON(rw, http.StatusOK, map[string]any{"item": item})
}

func (s *Server) deleteLibrary(rw http.ResponseWriter, r *http.Request) {
	c := callOf(r)
	err := s.Store.DeleteLibrary(r.Context(), c.Account.ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(rw, http.StatusNotFound, "no such item in this account's library")
		return
	}
	if err != nil {
		writeErr(rw, http.StatusInternalServerError, "the item could not be deleted")
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}
