package gui

// The Projects page: the folders the agents on this computer ran in — the
// scan's projects, across agents, first — with the agents that worked in
// each and the newest sessions there. A session opens the Sessions page on
// it, and the project's newest conversation can be carried on to another
// agent from here, as a session's row carries one (carry_convert.go).
//
// Everything comes from the same listing the Sessions page reads, so a
// project is a folder some session of an agent's names as its cwd.

import (
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/lazyre"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

type projectAgentJSON struct {
	Agent string    `json:"agent"`
	Name  string    `json:"name"`
	Icon  string    `json:"icon"`
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
	// Latest and Recent: this agent's own newest sessions here, so the page
	// lists one agent's projects and their sessions without the others'
	Latest projectSessionJSON   `json:"latest"`
	Recent []projectSessionJSON `json:"recent"`
}

// projectSessionJSON is a session as a project's row lists it: enough to
// open it in Sessions, and, for the newest, the agents it can go on in.
type projectSessionJSON struct {
	Agent string           `json:"agent"`
	ID    string           `json:"id"`
	Title string           `json:"title"`
	Last  time.Time        `json:"last"`
	Carry []sessions.Carry `json:"carry,omitempty"`
}

type projectJSON struct {
	Cwd string `json:"cwd"`
	// Remote is the git origin that made this one project with another
	// folder elsewhere ("host/owner/repo"), when the folder is a repository
	// with an origin; "" when it is not.
	Remote   string               `json:"remote,omitempty"`
	Sessions int                  `json:"sessions"` // conversations, a subagent's thread folded in
	Agents   []projectAgentJSON   `json:"agents"`
	Latest   projectSessionJSON   `json:"latest"`
	Recent   []projectSessionJSON `json:"recent"`
}

// projectLook is an agent as a row names it, for one the page carries a
// session on to that has no session here (a carry's target).
type projectLook struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
}

func projectRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/projects", func(rw http.ResponseWriter, r *http.Request) {
		// the listing is the Sessions page's, read once for both
		defer sessions.OneListing()()
		looks := agentLooks()
		list := sessions.List(sessions.All)
		// two clones of one repository are one project: the git origin is
		// the key when there is one, the folder otherwise
		type projectGroup struct {
			cwd, remote string
			ss          []sessions.Session
		}
		by := map[string]*projectGroup{}
		remotes := map[string]string{}
		for _, s := range list {
			if s.Cwd == "" {
				continue
			}
			remote, seen := remotes[s.Cwd]
			if !seen {
				remote = gitRemote(s.Cwd)
				remotes[s.Cwd] = remote
			}
			key := s.Cwd
			if remote != "" {
				key = "git:" + remote
			}
			g := by[key]
			if g == nil {
				g = &projectGroup{cwd: s.Cwd, remote: remote}
				by[key] = g
			} else if s.Cwd < g.cwd {
				g.cwd = s.Cwd
			}
			g.ss = append(g.ss, s)
		}
		home, _ := os.UserHomeDir()
		out := struct {
			Projects []projectJSON `json:"projects"`
			Home     string        `json:"home,omitempty"`
			// Looks: every agent a project or a carry can name, as its row
			// names it
			Looks map[string]projectLook `json:"looks,omitempty"`
			// Reads: which agents' sessions may be read; the page asks
			// first when nothing is decided, as Sessions does
			Reads readsJSON `json:"reads"`
		}{Projects: []projectJSON{}, Home: home, Looks: map[string]projectLook{}, Reads: readsNow()}
		for id, l := range looks {
			out.Looks[id] = projectLook{Name: l.Shared, Icon: l.Icon}
		}
		for _, g := range by {
			cwd, ss := g.cwd, g.ss
			if scratchProject(cwd) {
				continue
			}
			// a subagent's thread is part of the conversation over it, as
			// the Sessions page counts them
			convs := sessions.Conversations(ss)
			if len(convs) == 0 {
				continue
			}
			p := projectJSON{Cwd: cwd, Remote: g.remote, Sessions: len(convs), Agents: []projectAgentJSON{}, Recent: []projectSessionJSON{}}
			at := map[string]int{}
			for i, s := range convs {
				j := projectSessionJSON{Agent: s.Agent, ID: s.ID, Title: s.Title, Last: s.Last, Carry: s.Carry}
				k, ok := at[s.Agent]
				if !ok {
					k = len(p.Agents)
					at[s.Agent] = k
					a := projectAgentJSON{Agent: s.Agent, Name: s.Agent, Icon: "generic"}
					if l, ok := looks[s.Agent]; ok {
						a.Name, a.Icon = l.Shared, l.Icon
					}
					p.Agents = append(p.Agents, a)
				}
				p.Agents[k].Count++
				if s.Last.After(p.Agents[k].Last) {
					p.Agents[k].Last = s.Last
				}
				if i == 0 || s.Last.After(p.Latest.Last) {
					p.Latest = j
				}
			}
			sort.SliceStable(p.Agents, func(i, j int) bool {
				if p.Agents[i].Count != p.Agents[j].Count {
					return p.Agents[i].Count > p.Agents[j].Count
				}
				return p.Agents[i].Name < p.Agents[j].Name
			})
			// each agent's own newest few, for the page's by-agent view
			byAgent := map[string][]sessions.Session{}
			for _, s := range convs {
				byAgent[s.Agent] = append(byAgent[s.Agent], s)
			}
			for k := range p.Agents {
				mine := slices.Clone(byAgent[p.Agents[k].Agent])
				sort.SliceStable(mine, func(i, j int) bool { return mine[i].Last.After(mine[j].Last) })
				p.Agents[k].Recent = []projectSessionJSON{}
				for i, s := range mine {
					j := projectSessionJSON{Agent: s.Agent, ID: s.ID, Title: s.Title, Last: s.Last, Carry: s.Carry}
					if i == 0 {
						p.Agents[k].Latest = j
					}
					if i < projectRecent {
						p.Agents[k].Recent = append(p.Agents[k].Recent, j)
					}
				}
			}
			// the newest few, for the project's fold
			recent := slices.Clone(convs)
			sort.SliceStable(recent, func(i, j int) bool { return recent[i].Last.After(recent[j].Last) })
			for i, s := range recent {
				if i == projectRecent {
					break
				}
				p.Recent = append(p.Recent, projectSessionJSON{Agent: s.Agent, ID: s.ID, Title: s.Title, Last: s.Last, Carry: s.Carry})
			}
			out.Projects = append(out.Projects, p)
		}
		sort.SliceStable(out.Projects, func(i, j int) bool {
			a, b := out.Projects[i], out.Projects[j]
			if !a.Latest.Last.Equal(b.Latest.Last) {
				return a.Latest.Last.After(b.Latest.Last)
			}
			return a.Cwd < b.Cwd
		})
		writeJSON(rw, out)
	})
}

// projectRecent is how many of a project's newest sessions its row's fold
// lists: the rest are a click away in Sessions.
const projectRecent = 6

// A folder an app or the system made, not a project of the reader's: the
// disk's root, a temp folder, or one under a hidden folder of a home
// (~/.some-agent/…). The Sessions page folds them under "Other folders";
// Projects, about the folders the reader works in, leaves them out.
var scratchProjectPath = lazyre.New(`(?i)^([a-z]:)?/(Users|home)/[^/]+/\.[^/]|^/root/\.`)
var scratchProjectTemp = lazyre.New(`^/(private/)?(tmp|var/tmp|var/folders)(/|$)`)

func scratchProject(cwd string) bool {
	p := strings.TrimRight(strings.ReplaceAll(cwd, `\`, "/"), "/")
	return p == "" || (len(p) == 2 && p[1] == ':') ||
		scratchProjectTemp.MatchString(p) ||
		strings.Contains(strings.ToLower(p), "/appdata/local/temp") ||
		scratchProjectPath.MatchString(p)
}
