package sessions

// Scan health: what of each agent's session store was found and read.
// An agent whose store moved, whose files changed shape, or whose folders
// hold half-written files should degrade visibly — a count of what could
// not be read — instead of the Sessions page quietly listing less.

import (
	"path/filepath"
	"sort"
	"time"
)

// AgentHealth is one agent's session store as a scan found it.
type AgentHealth struct {
	Agent    string   `json:"agent"`
	Roots    []string `json:"roots,omitempty"`
	Files    int      `json:"files"`    // main session files found
	Subfiles int      `json:"subfiles"` // subagents' files, counted apart
	Readable int      `json:"readable"` // files whose parser read them
	Empty    int      `json:"empty"`    // read, but with nothing said in them
	Failed   int      `json:"failed"`   // the parser could not read them
}

// Health is a scan of every agent's session store: how many files were
// found, how many were read, and how many could not be.
type Health struct {
	Agents   []AgentHealth `json:"agents"`
	Files    int           `json:"files"`
	Subfiles int           `json:"subfiles"`
	Readable int           `json:"readable"`
	Empty    int           `json:"empty"`
	Failed   int           `json:"failed"`
	Seconds  float64       `json:"seconds"`
	// ScannedAt is when this pass read the files.
	ScannedAt time.Time `json:"scanned_at"`
}

// ScanHealth reads every session file found and says, per agent, what was
// read and what could not be. It parses each file again, so it is asked for
// on a page's request, not on every poll. A file the agent's parser reads
// without finding a title, a folder or any tokens is counted as empty, not
// failed: it is a session with nothing said in it.
func ScanHealth() Health {
	start := time.Now()
	out := Health{ScannedAt: start}
	per := map[string]*AgentHealth{}
	get := func(agent string) *AgentHealth {
		h := per[agent]
		if h == nil {
			h = &AgentHealth{Agent: agent}
			per[agent] = h
		}
		return h
	}
	// the store locations first, so an agent whose folder has no files yet
	// still shows where its folder is
	for _, loc := range StoreLocations() {
		h := get(loc.Agent)
		h.Roots = append(h.Roots, loc.Roots...)
	}
	// Desktop's folders are not a store of one agent's CLI, but its Code and
	// Cowork sessions are read from them; showing both kinds says whether a
	// Desktop update moved the records (local-agent-mode-sessions to
	// claude-code-sessions in 1.1.4498).
	if Reads("claude-desktop") {
		h := get("claude-desktop")
		for _, d := range DesktopDataDirs() {
			for _, kind := range desktopSessionKinds {
				h.Roots = append(h.Roots, filepath.Join(d, kind))
			}
		}
	}
	for _, f := range allFiles() {
		h := get(f.agent)
		if !f.main {
			h.Subfiles++
			continue
		}
		h.Files++
		if f.cold {
			// a WSL distro that is not running: not a failure of its own
			continue
		}
		st := parseWith(f, nil, nil)
		switch {
		case st == nil:
			h.Failed++
		case st.Title == "" && st.Cwd == "" && len(st.Models) == 0 && st.MsgUse.zero():
			h.Empty++
		default:
			h.Readable++
		}
	}
	for _, h := range per {
		if h.Roots == nil {
			h.Roots = []string{}
		}
		out.Agents = append(out.Agents, *h)
		out.Files += h.Files
		out.Subfiles += h.Subfiles
		out.Readable += h.Readable
		out.Empty += h.Empty
		out.Failed += h.Failed
	}
	sort.Slice(out.Agents, func(i, j int) bool {
		a, b := out.Agents[i], out.Agents[j]
		if a.Failed != b.Failed {
			return a.Failed > b.Failed
		}
		if a.Files != b.Files {
			return a.Files > b.Files
		}
		return a.Agent < b.Agent
	})
	out.Seconds = time.Since(start).Seconds()
	return out
}
