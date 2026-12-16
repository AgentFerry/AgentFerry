package sessions

// Scan health: what of each agent's session store was found and read.
// An agent whose store moved, whose files changed shape, or whose folders
// hold half-written files should degrade visibly — a count of what could
// not be read — instead of the Sessions page quietly listing less.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/agentdocs"
	"github.com/agentferry/agentferry/engine/internal/kirocrew"
)

// AgentHealth is one agent's session store as a scan found it.
type AgentHealth struct {
	Agent    string   `json:"agent"`
	Roots    []string `json:"roots,omitempty"`
	Files    int      `json:"files"`    // main session files the parsers found
	Subfiles int      `json:"subfiles"` // subagents' files, counted apart
	Readable int      `json:"readable"` // files whose parser read them
	Empty    int      `json:"empty"`    // read, but with nothing said in them
	Failed   int      `json:"failed"`   // the parser could not read them
	// Samples are short redacted prefixes of files that did not parse.
	Samples []string `json:"samples,omitempty"`
	// The denominator is every file the store walk saw, in four classes.
	// Parseable + Incomplete + Unrecognized + NonSession.
	Parseable    int `json:"parseable"`
	Incomplete   int `json:"incomplete"`
	Unrecognized int `json:"unrecognized"`
	NonSession   int `json:"non_session"`
}

// Health is a scan of every agent's session store: how many files were
// found, how many were read, and how many could not be.
type Health struct {
	Agents       []AgentHealth `json:"agents"`
	Files        int           `json:"files"`
	Subfiles     int           `json:"subfiles"`
	Readable     int           `json:"readable"`
	Empty        int           `json:"empty"`
	Failed       int           `json:"failed"`
	Parseable    int           `json:"parseable"`
	Incomplete   int           `json:"incomplete"`
	Unrecognized int           `json:"unrecognized"`
	NonSession   int           `json:"non_session"`
	Seconds      float64       `json:"seconds"`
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
	defer useDBs()()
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
	for _, loc := range rememberProbes() {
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
	files := allFiles()
	known := map[string]bool{}
	dirs := map[string]string{}
	for _, f := range files {
		known[filepath.Clean(f.path)] = true
		dirs[filepath.Dir(f.path)] = f.agent
	}
	if Reads("kirocrew") {
		// Crew names a session by its transcript file, so a cut-off one is
		// unrecognizable to kiroCrewFiles instead of a broken file it read.
		// Count those beside the files the listers did claim, like the
		// other stores' siblings.
		dir := filepath.Clean(kiroCrewSessions())
		for _, e := range readDirectory(dir) {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			if _, ok := kirocrew.SessionID(e.Name()); !ok {
				continue
			}
			path := filepath.Join(dir, e.Name())
			if known[path] {
				continue
			}
			h := get("kirocrew")
			h.Failed++
			h.Unrecognized++
			// known and dirs keep siblingsUnclaimed from counting this twice.
			known[path] = true
			dirs[dir] = "kirocrew"
		}
	}
	for _, f := range files {
		h := get(f.agent)
		if !f.main {
			h.Subfiles++
			continue
		}
		h.Files++
		archiveFile(f.path)
		if f.cold {
			// a WSL distro that is not running: not a failure of its own
			continue
		}
		st := parseWith(f, nil, nil)
		switch {
		case st == nil:
			h.Failed++
			h.Unrecognized++
			if len(h.Samples) < 3 {
				if b, err := os.ReadFile(f.path); err == nil && len(b) > 0 {
					if s := RedactSnippet(b); s != "" {
						h.Samples = append(h.Samples, s)
					}
				}
			}
		case st.Title == "" && st.Cwd == "" && len(st.Models) == 0 && st.lastMsg().MsgUse.zero():
			h.Empty++
			h.Incomplete++
		default:
			h.Readable++
			h.Parseable++
		}
	}
	for dir, agent := range dirs {
		a, _ := agentdocs.ByID(agent)
		u, n := siblingsUnclaimed(dir, known, a.NonSession)
		h := get(agent)
		h.Unrecognized += u
		h.NonSession += n
	}
	for _, h := range per {
		if h.Roots == nil {
			h.Roots = []string{}
		}
		h.Roots = dedupeRoots(h.Roots)
		out.Agents = append(out.Agents, *h)
		out.Files += h.Files
		out.Subfiles += h.Subfiles
		out.Readable += h.Readable
		out.Empty += h.Empty
		out.Failed += h.Failed
		out.Parseable += h.Parseable
		out.Incomplete += h.Incomplete
		out.Unrecognized += h.Unrecognized
		out.NonSession += h.NonSession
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

// WriteScanReport writes ScanHealth as JSON. The four counts are the
// denominator: parseable, incomplete, unrecognized, and non-session.
func WriteScanReport(path string) error {
	b, err := json.MarshalIndent(ScanHealth(), "", "  ")
	if err != nil {
		return err
	}
	if d := filepath.Dir(path); d != "" && d != "." {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// siblingsUnclaimed counts files beside the sessions in dir that the
// parsers did not claim. The denominator of a store is these files plus
// the ones the parsers found, not the parsers' successes alone. A name
// the map calls non-session is that. A file that looks like a transcript
// and was not claimed is unrecognized. A directory that cannot be read
// adds nothing: a failed read is not an empty store.
func siblingsUnclaimed(dir string, known map[string]bool, nonSession []string) (unrecognized, other int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	skip := map[string]bool{}
	for _, n := range nonSession {
		skip[strings.ToLower(n)] = true
	}
	for _, d := range entries {
		if d.IsDir() {
			continue
		}
		path := filepath.Clean(filepath.Join(dir, d.Name()))
		if known[path] {
			continue
		}
		base := strings.ToLower(d.Name())
		if skip[base] {
			other++
			continue
		}
		if looksLikeSession(base) {
			unrecognized++
			continue
		}
		other++
	}
	return unrecognized, other
}

func looksLikeSession(name string) bool {
	switch {
	case strings.HasSuffix(name, ".jsonl"), strings.HasSuffix(name, ".sqlite"), strings.HasSuffix(name, ".db"):
		return true
	case strings.Contains(name, "session") && strings.HasSuffix(name, ".json"):
		return true
	default:
		return false
	}
}
