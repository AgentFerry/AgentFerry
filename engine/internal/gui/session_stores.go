package gui

// The session stores pages read: where each agent keeps its sessions on this
// computer, why, and the folder the user named when the agent's own is not
// the one in use. sessions/stores.go resolves; this serves it and takes the
// user's folder.

import (
	"encoding/json"
	"net/http"

	"github.com/agentferry/agentferry/engine/internal/sessions"
)

type storeAgentJSON struct {
	Agent      string                 `json:"agent"`
	Name       string                 `json:"name"`
	Icon       string                 `json:"icon"`
	Roots      []string               `json:"roots"`
	Defaults   []string               `json:"defaults"` // the agent's own folders
	Sources    []sessions.StoreSource `json:"sources"`
	Several    bool                   `json:"several"`    // more than one folder is read at once
	Overridden bool                   `json:"overridden"` // a folder the user named
}

func sessionStoreRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/session-stores", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, storeAgentsJSON())
	})
	mux.HandleFunc("POST /api/session-stores", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Agent string   `json:"agent"`
			Dirs  []string `json:"dirs"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<16)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := sessions.SetStoreRoots(in.Agent, in.Dirs); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, storeAgentsJSON())
	})
}

// storeAgentsJSON is every agent a store can be named for, as its row names
// it, with the folders in effect and the chain that led there.
func storeAgentsJSON() struct {
	Agents []storeAgentJSON `json:"agents"`
} {
	looks := agentLooks()
	locs := sessions.StoreLocations()
	out := struct {
		Agents []storeAgentJSON `json:"agents"`
	}{Agents: make([]storeAgentJSON, 0, len(locs))}
	for _, l := range locs {
		a := storeAgentJSON{Agent: l.Agent, Name: l.Agent, Icon: "generic", Roots: l.Roots, Defaults: l.Defaults, Sources: l.Sources, Several: l.Several, Overridden: l.Overridden}
		if look, ok := looks[l.Agent]; ok {
			a.Name, a.Icon = look.Shared, look.Icon
		}
		if a.Roots == nil {
			a.Roots = []string{}
		}
		if a.Defaults == nil {
			a.Defaults = []string{}
		}
		if a.Sources == nil {
			a.Sources = []sessions.StoreSource{}
		}
		out.Agents = append(out.Agents, a)
	}
	return out
}
