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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/agent"
	"github.com/agentferry/agentferry/engine/internal/lazyre"
	"github.com/agentferry/agentferry/engine/internal/library"
	"github.com/agentferry/agentferry/engine/internal/projectfork"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

type projectAgentJSON struct {
	Agent string    `json:"agent"`
	Name  string    `json:"name"`
	Icon  string    `json:"icon"`
	Count int       `json:"count"`
	Last  time.Time `json:"last,omitzero"`
	// Latest and Recent: this agent's own newest sessions here, so the page
	// lists one agent's projects and their sessions without the others'
	Latest projectSessionJSON   `json:"latest"`
	Recent []projectSessionJSON `json:"recent"`
}

// projectSessionJSON is a session as a project's row lists it: enough to
// open it in Sessions, and, for the newest, the agents it can go on in.
type projectSessionJSON struct {
	Agent      string           `json:"agent"`
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	Last       time.Time        `json:"last,omitzero"`
	Carry      []sessions.Carry `json:"carry,omitempty"`
	Transcript bool             `json:"transcript,omitempty"`
}

func projectSession(s sessions.Session) projectSessionJSON {
	return projectSessionJSON{Agent: sessionAgent(s), ID: s.ID, Title: s.Title, Last: sessions.RecordedAt(s), Carry: s.Carry, Transcript: s.Transcript}
}

// sessionAgent is the agent a session is shown as: the one whose files hold
// it, unless another app ran it. A Claude Code session Claude Desktop's Code
// tab ran is Desktop's, and its conversations go with the project as such.
func sessionAgent(s sessions.Session) string {
	if s.App != "" {
		return s.App
	}
	return s.Agent
}

type projectJSON struct {
	Cwd string `json:"cwd"`
	// Name is the project's name as an agent shows it, where that is not the
	// folder's own name (Desktop's Cowork folderMountNames); the page falls
	// back to the folder's name.
	Name string `json:"name,omitempty"`
	// Remote is the git origin that made this one project with another
	// folder elsewhere ("host/owner/repo"), when the folder is a repository
	// with an origin; "" when it is not.
	Remote   string               `json:"remote,omitempty"`
	Sessions int                  `json:"sessions"` // conversations, a subagent's thread folded in
	Agents   []projectAgentJSON   `json:"agents"`
	Latest   projectSessionJSON   `json:"latest"`
	Recent   []projectSessionJSON `json:"recent"`
	// Fork is the project's newest recorded switch, which its row can put
	// back (projectfork).
	Fork *projectfork.ForkInfo `json:"fork,omitempty"`
	// Sync is the project's state against its last ferry: whether the source
	// has conversations the target has not got yet (F-303).
	Sync *projectSyncJSON `json:"sync,omitempty"`
	// Unattributed: the agent recorded no folder, so the session is not
	// filed under a project. It is shown, not guessed into one.
	Unattributed bool `json:"unattributed,omitempty"`
}

// projectSyncJSON is the incremental-sync state of a project that has been
// ferried: new or changed conversations on the source side since the last
// ferry, or that what was written is still listed by the target.
type projectSyncJSON struct {
	// State is "new" (the source has N conversations the target has not got),
	// "uptodate" (nothing changed since the last ferry) or "partial" (the
	// last ferry left something out).
	State   string    `json:"state"`
	New     int       `json:"new,omitempty"`
	Changed int       `json:"changed,omitempty"`
	At      time.Time `json:"at,omitzero"`
	From    string    `json:"from,omitempty"`
	To      string    `json:"to,omitempty"`
	Note    string    `json:"note,omitempty"`
	// Bidirectional says the last ferry left both ways syncing (F-306,
	// F-309); the row then offers stopping it without undoing the files.
	Bidirectional bool `json:"bidirectional,omitempty"`
}

// projectLook is an agent as a row names it, for one the page carries a
// session on to that has no session here (a carry's target).
type projectLook struct {
	// Agent is the agent's id, on the targets a project can be switched to.
	Agent string `json:"agent,omitempty"`
	Name  string `json:"name"`
	Icon  string `json:"icon"`
	// Project is set when a project ferry can land where this agent opens
	// a project: its own list, or the file it reads in the working folder.
	Project bool `json:"project,omitempty"`
	// List is set when that landing is the agent's own project list.
	// A folder agent has Project and not List.
	List bool `json:"list,omitempty"`
	// Talk is set when a conversation can be written into this agent's
	// store even if it has no project list.
	Talk bool `json:"talk,omitempty"`
	// Mark is set when a shared folder can show which agent the project
	// came from, in the instruction file this agent opens. Otherwise the
	// confirm says the shared folder will not show that.
	Mark bool `json:"mark,omitempty"`
}

// projectFromSessions is one row for sessions that share no folder: they
// stay visible, and nothing invents a project path for them.
func projectFromSessions(ss []sessions.Session, looks map[string]agent.Look) (projectJSON, bool) {
	convs := sessions.Conversations(ss)
	if len(convs) == 0 {
		return projectJSON{}, false
	}
	p := projectJSON{Sessions: len(convs), Agents: []projectAgentJSON{}, Recent: []projectSessionJSON{}}
	at := map[string]int{}
	for i, s := range convs {
		j := projectSession(s)
		agent := sessionAgent(s)
		k, ok := at[agent]
		if !ok {
			k = len(p.Agents)
			at[agent] = k
			a := projectAgentJSON{Agent: agent, Name: agent, Icon: "generic"}
			if l, ok := looks[agent]; ok {
				a.Name, a.Icon = l.Shared, l.Icon
			}
			p.Agents = append(p.Agents, a)
		}
		p.Agents[k].Count++
		if when := sessions.RecordedAt(s); when.After(p.Agents[k].Last) {
			p.Agents[k].Last = when
		}
		if i == 0 || sessions.Newer(s, sessions.Session{Last: p.Latest.Last}) {
			p.Latest = j
		}
	}
	recent := slices.Clone(convs)
	sort.SliceStable(recent, func(i, j int) bool { return sessions.Newer(recent[i], recent[j]) })
	for i, s := range recent {
		if i == projectRecent {
			break
		}
		p.Recent = append(p.Recent, projectSession(s))
	}
	return p, true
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
		var loose []sessions.Session
		for _, s := range list {
			if s.Cwd == "" {
				loose = append(loose, s)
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
			// Targets: the agents a project can be switched to, the ones
			// found on this computer, as their rows name them
			Targets []projectLook `json:"targets,omitempty"`
			// Reads: which agents' sessions may be read; the page asks
			// first when nothing is decided, as Sessions does
			Reads readsJSON `json:"reads"`
		}{Projects: []projectJSON{}, Home: home, Looks: map[string]projectLook{}, Targets: []projectLook{}, Reads: readsNow()}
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
			// the name its agent shows the project by, when it is not the
			// folder's own (Desktop's Cowork sessions name their folders)
			name := ""
			for _, s := range convs {
				if s.ProjectName != "" {
					name = s.ProjectName
					break
				}
			}
			p := projectJSON{Cwd: cwd, Name: name, Remote: g.remote, Sessions: len(convs), Agents: []projectAgentJSON{}, Recent: []projectSessionJSON{}}
			if fork, err := projectfork.Last(cwd); err == nil && fork != nil {
				p.Fork = fork
				p.Sync = syncOf(cwd, fork, list)
			}
			at := map[string]int{}
			for i, s := range convs {
				j := projectSession(s)
				agent := sessionAgent(s)
				k, ok := at[agent]
				if !ok {
					k = len(p.Agents)
					at[agent] = k
					a := projectAgentJSON{Agent: agent, Name: agent, Icon: "generic"}
					if l, ok := looks[agent]; ok {
						a.Name, a.Icon = l.Shared, l.Icon
					}
					p.Agents = append(p.Agents, a)
				}
				p.Agents[k].Count++
				if when := sessions.RecordedAt(s); when.After(p.Agents[k].Last) {
					p.Agents[k].Last = when
				}
				if i == 0 || sessions.Newer(s, sessions.Session{Last: p.Latest.Last}) {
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
				byAgent[sessionAgent(s)] = append(byAgent[sessionAgent(s)], s)
			}
			for k := range p.Agents {
				mine := slices.Clone(byAgent[p.Agents[k].Agent])
				sort.SliceStable(mine, func(i, j int) bool { return sessions.Newer(mine[i], mine[j]) })
				p.Agents[k].Recent = []projectSessionJSON{}
				for i, s := range mine {
					j := projectSession(s)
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
			sort.SliceStable(recent, func(i, j int) bool { return sessions.Newer(recent[i], recent[j]) })
			for i, s := range recent {
				if i == projectRecent {
					break
				}
				p.Recent = append(p.Recent, projectSession(s))
			}
			out.Projects = append(out.Projects, p)
		}
		if looseP, ok := projectFromSessions(loose, looks); ok {
			looseP.Unattributed = true
			looseP.Cwd = ""
			out.Projects = append(out.Projects, looseP)
		}
		sort.SliceStable(out.Projects, func(i, j int) bool {
			a, b := out.Projects[i], out.Projects[j]
			if !a.Latest.Last.Equal(b.Latest.Last) {
				return sessions.Newer(sessions.Session{Last: a.Latest.Last}, sessions.Session{Last: b.Latest.Last})
			}
			return a.Cwd < b.Cwd
		})
		out.Targets = switchTargets(out.Projects)
		writeJSON(rw, out)
	})

	// GET /api/projects/switch: what giving a project to another agent would
	// do, as the page shows it before anything is written. The newest
	// conversation that agent can go on in is offered with it.
	mux.HandleFunc("GET /api/projects/switch", func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		req, err := switchRequest(q.Get("cwd"), q.Get("from"), q.Get("to"))
		if err != nil {
			fail(rw, err)
			return
		}
		full := q.Get("full") == "1" || q.Get("project") == "1"
		req.Full = full
		req.Project = q.Get("project") == "1"
		plan, err := projectfork.Plan(req)
		if err != nil {
			fail(rw, err)
			return
		}
		plan.Stats = ferryStatsFor(q.Get("cwd"), q.Get("from"), q.Get("to"))
		writeJSON(rw, switchAnswer(withConversationNote(plan, q.Get("cwd"), q.Get("from"), q.Get("to"), full), nil))
	})

	// POST /api/projects/switch: the switch the page previewed, made. The
	// newest conversation is carried over only when the page asked for it.
	mux.HandleFunc("POST /api/projects/switch", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Cwd, From, To, Mode        string
			Carry, Full                bool
			Incremental, Bidirectional bool
			Leave                      bool
			Project                    bool
			Retry                      string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		req, err := switchRequest(in.Cwd, in.From, in.To)
		if err != nil {
			fail(rw, err)
			return
		}
		req.Project = in.Project
		req.Carry = in.Carry && !in.Full && !in.Project
		req.Full = in.Full || (in.Project && sessions.CanTakeConversation(in.To))
		req.Mode = in.Mode
		req.Incremental = in.Incremental
		req.Bidirectional = in.Bidirectional
		req.Leave = in.Leave
		req.Retry = in.Retry
		var carry func(projectfork.Relay) (projectfork.Session, error)
		if req.Carry || req.Full {
			carry = func(got projectfork.Relay) (projectfork.Session, error) {
				s, ok := sessions.Find(got.Agent, got.ID)
				if !ok {
					return projectfork.Session{}, errors.New("the conversation is no longer there")
				}
				c, err := sessions.CarryOver(s, in.To)
				if err != nil {
					return projectfork.Session{}, err
				}
				var native []sessions.CodexCatalogRow
				if c.Native != nil {
					native = append(native, c.Native.Catalog...)
					native = append(native, c.Native.State...)
				}
				return projectfork.Session{Agent: c.Agent, ID: c.ID, Path: c.Path, Command: c.Command, Original: got.Last, Native: native}, nil
			}
		}
		applied, err := projectfork.Apply(req, carry)
		if err != nil {
			fail(rw, err)
			return
		}
		applied.Result.Stats = ferryStatsFor(in.Cwd, in.From, in.To)
		writeJSON(rw, switchAnswer(withConversationNote(applied.Result, in.Cwd, in.From, in.To, req.Full || req.Project), &applied))
	})

	// POST /api/projects/switch/undo: the folder's newest switch put back —
	// its files restored, what it copied taken away, and its carried
	// conversation removed.
	mux.HandleFunc("POST /api/projects/switch/undo", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Cwd, ID string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		u, err := projectfork.Undo(in.Cwd, in.ID)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, u)
	})
}

// withConversationNote says how many conversations are left behind: all of
// them when none can go on in the target agent, or every one but the newest
// when that one is carried — a switch is not silent about them (the plan's
// F-025).
func withConversationNote(plan projectfork.Result, cwd, from, to string, full bool) projectfork.Result {
	defer sessions.OneListing()()
	list := sessions.List(sessions.All)
	mine := sourceSessions(list, cwd, from)
	nameTo, nameFrom := to, from
	if l, ok := agentLooks()[to]; ok {
		nameTo = l.Shared
	}
	if l, ok := agentLooks()[from]; ok {
		nameFrom = l.Shared
	}
	if plan.Relay != nil {
		// A project ferry (or one that asked for every conversation) takes
		// them all; only a handoff that carries the newest leaves the rest
		// behind, and then it says where they stay (the source agent).
		if !full {
			if others := len(mine) - 1; others > 0 {
				plan.Items = append(plan.Items, projectfork.Item{Kind: projectfork.Conversation, Action: projectfork.Unsupported,
					Note: fmt.Sprintf("%d other conversation(s) here stay with %s", others, nameFrom)})
			}
		}
		return plan
	}
	if len(mine) == 0 {
		return plan
	}
	note := fmt.Sprintf("%d conversation(s) here can't be converted to %s", len(mine), nameTo)
	plan.Items = append(plan.Items, projectfork.Item{Kind: projectfork.Conversation, Action: projectfork.Unsupported, Note: note})
	return plan
}

// switchAnswer is a plan as the page reads it: its items, and the names of
// the two agents, with a made switch's record when one was made.
func switchAnswer(plan projectfork.Result, applied *projectfork.Applied) any {
	looks := agentLooks()
	name := func(id string) string {
		if l, ok := looks[id]; ok {
			return l.Shared
		}
		return id
	}
	out := struct {
		projectfork.Result
		FromName  string                 `json:"fromName"`
		ToName    string                 `json:"toName"`
		Fork      *projectfork.ForkInfo  `json:"fork,omitempty"`
		Session   *projectfork.Session   `json:"session,omitempty"`
		Sessions  []projectfork.Session  `json:"sessions,omitempty"`
		Tally     *projectfork.Tally     `json:"tally,omitempty"`
		Steps     []projectfork.Step     `json:"steps,omitempty"`
		Official  *projectfork.Official  `json:"official,omitempty"`
		Delivery  string                 `json:"delivery,omitempty"`
		Project   bool                   `json:"project,omitempty"`
		Restart   bool                   `json:"restart,omitempty"`
		Native    string                 `json:"native,omitempty"`
		Reconcile *projectfork.Reconcile `json:"reconcile,omitempty"`
	}{Result: plan, FromName: name(plan.From), ToName: name(plan.To)}
	if applied != nil {
		out.Fork, out.Session = &applied.Fork, applied.Session
		out.Sessions = applied.Sessions
		out.Tally, out.Steps, out.Official, out.Delivery = &applied.Tally, applied.Steps, applied.Official, applied.Delivery
		out.Project = applied.Project
		out.Restart = applied.Restart
		out.Reconcile = applied.Reconcile
		if applied.Official != nil {
			out.Native = applied.Official.Native
		}
	}
	return out
}

// sameFolder says whether two paths name one folder. Windows and macOS
// write a path's case as the code that made it did (D:\work here, d:\work
// there), and one folder's sessions may carry both.
func sameFolder(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return false
}

// sourceSessions are the source agent's conversations in this folder. A
// conversation an earlier ferry wrote into that agent is read, never
// offered as a source back (F-307): it does not loop.
func sourceSessions(list []sessions.Session, cwd, from string) []sessions.Session {
	ferried := projectfork.FerriedIDs(cwd, from)
	var mine []sessions.Session
	for _, s := range list {
		if sameFolder(s.Cwd, cwd) && sessionAgent(s) == from && !ferried[s.ID] {
			mine = append(mine, s)
		}
	}
	return sessions.Conversations(mine)
}

// canImport says the target agent can take this conversation as its own.
func canImport(s sessions.Session, to string) bool {
	for _, c := range s.Carry {
		if c.Agent == to && c.Convert {
			return true
		}
	}
	return false
}

// ferryStatsFor counts the source's conversations, their bytes and span,
// and how many the target can import (F-275, F-276).
func ferryStatsFor(cwd, from, to string) *projectfork.FerryStats {
	defer sessions.OneListing()()
	list := sessions.List(sessions.All)
	mine := sourceSessions(list, cwd, from)
	st := &projectfork.FerryStats{Sessions: len(mine)}
	for _, s := range mine {
		at := sessions.RecordedAt(s)
		if st.First.IsZero() || at.Before(st.First) {
			st.First = at
		}
		if at.After(st.Last) {
			st.Last = at
		}
		p := s.Path
		if i := strings.IndexByte(p, '#'); i > 0 {
			p = ""
		}
		if p != "" {
			if fi, err := os.Stat(p); err == nil {
				st.Bytes += fi.Size()
			}
		}
		if canImport(s, to) {
			st.Importable++
		}
	}
	return st
}

// syncOf says whether the source has conversations the target has not got
// since the folder's last ferry (F-303).
func syncOf(cwd string, fork *projectfork.ForkInfo, list []sessions.Session) *projectSyncJSON {
	st := &projectSyncJSON{State: "uptodate", At: fork.At, From: fork.From, To: fork.To}
	if fork.Native == "partial" || fork.Native == "none" {
		st.State = "partial"
		st.Note = "Native visibility not confirmed in the target agent."
	} else if fork.Failed > 0 {
		st.State = "partial"
		st.Note = "Some conversations were not written in the last ferry."
	}
	if link, ok := projectfork.LinkOf(cwd); ok && len(link.Source.Items) > 0 {
		st.Bidirectional = link.Bidirectional
		now := projectfork.SummaryOf(projectSessions(list, cwd, link.From))
		added, changed := projectfork.DiffSide(link.Source, now)
		st.New, st.Changed = added, changed
		if added+changed > 0 {
			st.State = "new"
		}
		if link.From != "" {
			st.From = link.From
		}
		if link.To != "" {
			st.To = link.To
		}
	}
	return st
}

// projectSessions are the source agent's conversations in this folder,
// newest first, with the time the session itself recorded and the summary
// an incremental ferry compares (F-304).
func projectSessions(list []sessions.Session, cwd, from string) []projectfork.FerrySession {
	mine := sourceSessions(list, cwd, from)
	sort.SliceStable(mine, func(i, j int) bool { return sessions.Newer(mine[i], mine[j]) })
	out := make([]projectfork.FerrySession, 0, len(mine))
	for _, s := range mine {
		msgs, lastID, rev := sessions.FerryFingerprint(s)
		out = append(out, projectfork.FerrySession{Agent: s.Agent, ID: s.ID, Title: s.Title, At: sessions.RecordedAt(s), Rev: rev, Messages: msgs, LastID: lastID})
	}
	return out
}

// switchRequest checks a switch's folder and agents against the listing,
// so a page can only give a folder some session of the source agent's ran
// in to an agent agentferry knows, and finds the conversation to carry.
func switchRequest(cwd, from, to string) (projectfork.Request, error) {
	if strings.TrimSpace(cwd) == "" || from == "" || to == "" {
		return projectfork.Request{}, errors.New("the folder and both agents are needed")
	}
	if !switcher(to) {
		return projectfork.Request{}, fmt.Errorf("agentferry can't give a project to %s", to)
	}
	defer sessions.OneListing()()
	list := sessions.List(sessions.All)
	mine := false
	for _, s := range list {
		if sameFolder(s.Cwd, cwd) && sessionAgent(s) == from {
			mine = true
			break
		}
	}
	if !mine {
		return projectfork.Request{}, errors.New("no session of that agent's ran in this folder")
	}
	home, _ := os.UserHomeDir()
	req := projectfork.Request{Dir: cwd, From: from, To: to, Home: home, Sessions: projectSessions(list, cwd, from), Other: projectSessions(list, cwd, to)}
	req.Relay = newestRelay(list, cwd, from, to)
	// a project with no instructions file gets one made from what
	// agentferry knows of it, so the target has a project memory to read
	req.Seed = projectSeed(cwd, list)
	return req, nil
}

// projectSeed is the memory a project with no instructions file is given:
// its name, its folder, the agents that worked there and the newest
// conversations' titles. It is written into the source agent's own
// instructions file, then carried to the target like the project's text.
func projectSeed(cwd string, list []sessions.Session) string {
	name := filepath.Base(filepath.Clean(cwd))
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = cwd
	}
	looks := agentLooks()
	var mine []sessions.Session
	agents := []string{}
	seenAgent := map[string]bool{}
	for _, s := range list {
		if !sameFolder(s.Cwd, cwd) {
			continue
		}
		mine = append(mine, s)
		agent := sessionAgent(s)
		if !seenAgent[agent] {
			seenAgent[agent] = true
			n := agent
			if l, ok := looks[agent]; ok {
				n = l.Shared
			}
			agents = append(agents, n)
		}
	}
	mine = sessions.Conversations(mine)
	sort.SliceStable(mine, func(i, j int) bool { return sessions.Newer(mine[i], mine[j]) })

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", name)
	b.WriteString("<!-- agentferry: this project's memory seed -->\n")
	fmt.Fprintf(&b, "Folder: %s\n", cwd)
	if len(agents) > 0 {
		fmt.Fprintf(&b, "Agents here: %s\n", strings.Join(agents, ", "))
	}
	seen := map[string]bool{}
	var lines []string
	for _, s := range mine {
		title := strings.Join(strings.Fields(s.Title), " ")
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true
		if len(lines) == 5 {
			break
		}
		when := ""
		if t := sessions.RecordedAt(s); !t.IsZero() {
			when = " (" + t.Format("2006-01-02") + ")"
		}
		lines = append(lines, "- "+title+when)
	}
	if len(lines) > 0 {
		b.WriteString("\nRecent work:\n")
		for _, l := range lines {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// switcher says whether agentferry can give a project to an agent.
func switcher(id string) bool {
	return library.ProjectInstrFile(id) != "" || library.ProjectMCPFile(id) != "" ||
		library.ProjectSkillsDir(id) != "" || library.ProjectSubagentsDir(id) != ""
}

// switchTargets is the agents a project can be switched to: the ones found
// on this computer that agentferry can give a project to, and any agent
// that already worked in one of the projects listed.
func switchTargets(projects []projectJSON) []projectLook {
	seen := map[string]bool{}
	out := []projectLook{}
	add := func(id, name, icon string) {
		if id == "" || seen[id] {
			return
		}
		project := projectfork.CanReceiveProject(id)
		talk := sessions.CanTakeConversation(id)
		if !switcher(id) && !project && !talk {
			return
		}
		seen[id] = true
		out = append(out, projectLook{Agent: id, Name: name, Icon: icon, Project: project, List: projectfork.HasOfficialList(id), Talk: talk, Mark: library.ProjectInstrFile(id) != "" || library.ProjectSkillsDir(id) != ""})
	}
	for _, a := range agent.Detected() {
		add(a.ID, a.SharedName(), a.Icon)
	}
	for _, p := range projects {
		for _, a := range p.Agents {
			add(a.Agent, a.Name, a.Icon)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// newestRelay is the newest conversation of from's in cwd that can go on
// in to, when there is one.
func newestRelay(list []sessions.Session, cwd, from, to string) *projectfork.Relay {
	var mine []sessions.Session
	for _, s := range list {
		if sameFolder(s.Cwd, cwd) && sessionAgent(s) == from {
			mine = append(mine, s)
		}
	}
	mine = sessions.Conversations(mine)
	sort.SliceStable(mine, func(i, j int) bool { return sessions.Newer(mine[i], mine[j]) })
	for _, s := range mine {
		for _, c := range s.Carry {
			if c.Agent == to && c.Convert {
				return &projectfork.Relay{Agent: s.Agent, ID: s.ID, Title: s.Title, Last: sessions.RecordedAt(s)}
			}
		}
	}
	return nil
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
