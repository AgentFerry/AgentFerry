package sessions

// Where each agent's session store is, and why: the folder the user named
// (settings.SessionStores), else the folder the agent's own variable names,
// else the platform's default. The Agents and Sessions pages show this so a
// store that moved can be confirmed and pointed at, rather than the listing
// silently going empty (a second account, a build that ignores its usual
// home, a store on another drive).
//
// Only the agents whose readers this package can point at another folder are
// here: each function below already reads its folder through the resolver,
// so a user-named folder is the one the listing reads.
//
// A user-named list replaces the agent's own folders, it is not added to
// them: the point is a store agentferry cannot find by itself.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/agentdocs"
	"github.com/agentferry/agentferry/engine/internal/appdir"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// Confidence of a store source, from the chain in the product map.
// A manual folder the user named outranks the agent's own variable,
// which outranks the platform default. An inferred folder is only a clue.
const (
	ConfidenceManual   = 100
	ConfidenceConfig   = 90
	ConfidenceAccount  = 80
	ConfidenceDefault  = 70
	ConfidenceExtra    = 60
	ConfidenceInferred = 40
)

// StoreSource is one folder an agent's sessions may be in, and why it is.
type StoreSource struct {
	Kind       string    `json:"kind"` // setting | variable | account | extra | default | inferred
	Var        string    `json:"var,omitempty"`
	Path       string    `json:"path"`
	Exists     bool      `json:"exists"`
	Confidence int       `json:"confidence"` // 100 manual, 90 config, 70 default, 40 inferred
	VerifiedAt time.Time `json:"verified_at,omitempty"`
	ExpiresAt  time.Time `json:"expires_at,omitempty"`
}

// StoreLocation is one agent's session folders as this computer resolves
// them, with the whole chain that led there.
type StoreLocation struct {
	Agent      string        `json:"agent"`
	Roots      []string      `json:"roots"`    // the folders in effect
	Defaults   []string      `json:"defaults"` // the folders the agent's own resolution finds
	Sources    []StoreSource `json:"sources"`  // why each is, the first ones being the ones in effect
	Several    bool          `json:"several"`  // more than one folder is read at once
	Overridden bool          `json:"overridden"`
}

// storeSpec is one agent's own resolution: the variables its CLI reads, and
// its folders when they name none.
type storeSpec struct {
	agent    string
	vars     []string
	several  bool
	accounts bool // its extra folders are other accounts' homes, not more of its own
	defaults []string
}

// storeSpecs are the agents a user-named folder can be read for, by the
// order the pages list them.
func storeSpecs() []storeSpec {
	specs := []storeSpec{
		{agent: "claude", vars: []string{"CLAUDE_CONFIG_DIR"}, several: true, accounts: true, defaults: appdir.ClaudeHomes()},
		{agent: "codex", vars: []string{"CODEX_HOME"}, several: true, accounts: true, defaults: appdir.CodexHomes()},
		{agent: "dsh", vars: []string{"DSH_HOME"}, defaults: []string{dshBaseDir()}},
		{agent: "opencode", vars: []string{"XDG_DATA_HOME"}, defaults: []string{openCodeBaseDir()}},
		{agent: "pi", vars: []string{"PI_CODING_AGENT_DIR", "PI_CODING_AGENT_SESSION_DIR"}, defaults: []string{piBaseDir()}},
		{agent: "omp", vars: []string{"OMP_PROFILE", "XDG_DATA_HOME"}, defaults: []string{ompBaseDir()}},
		{agent: "grok", vars: []string{"GROK_HOME"}, defaults: []string{grokBaseDir()}},
		{agent: "kimi", vars: []string{"KIMI_CODE_HOME", "KIMI_SHARE_DIR"}, defaults: []string{kimiBaseDir()}},
		{agent: "hermes", vars: []string{"HERMES_HOME"}, several: true, accounts: true, defaults: hermesBaseDirs()},
		{agent: "zcode", vars: []string{"USERPROFILE", "HOME"}, defaults: []string{zcodeBaseDir()}},
		{agent: "cursor", vars: []string{"CURSOR_DATA_DIR"}, defaults: []string{cursorBaseDir()}},
		{agent: "raft", vars: []string{"SLOCK_HOME"}, defaults: []string{slockBaseDir()}},
		{agent: "cindy", several: true, defaults: cindyBaseDirs()},
		{agent: "stepcode", vars: []string{"STEP_CODING_AGENT_DIR", "STEPCODE_CONFIG_DIR", "STEP_CODING_AGENT_SESSION_DIR"}, defaults: []string{stepcodeBaseDir()}},
		{agent: "cline", vars: []string{"CLINE_SESSION_DATA_DIR", "CLINE_DATA_DIR", "CLINE_DIR"}, defaults: []string{clineBaseDir()}},
		{agent: "qoder", vars: []string{"QODER_CONFIG_DIR"}, defaults: []string{qoderBaseDir("qoder")}},
		{agent: "qoder-cn", vars: []string{"QODERCN_CONFIG_DIR"}, defaults: []string{qoderBaseDir("qoder-cn")}},
		{agent: "workbuddy", vars: []string{"WORKBUDDY_CONFIG_DIR"}, defaults: []string{workBuddyBaseDir()}},
		{agent: "workbuddy-ai", defaults: []string{workBuddyAIBaseDir()}},
		{agent: "codebuddy", vars: []string{"CODEBUDDY_CONFIG_DIR"}, defaults: []string{codeBuddyBaseDir()}},
		{agent: "droid", vars: []string{"FACTORY_HOME_OVERRIDE"}, defaults: []string{factoryBaseDir()}},
		{agent: "alma", defaults: []string{almaBaseDir()}},
		{agent: "openmausbot", vars: []string{"OMB_DATA_DIR"}, defaults: []string{openMausBotBaseDir()}},
		{agent: "catpaw", defaults: []string{catPawBaseDir()}},
		{agent: "dim", vars: []string{"DIMCODE_HOME", "USERPROFILE", "HOME"}, defaults: []string{dimDirOn(runtime.GOOS, appdir.Getenv)}},
		{agent: "liveagent", vars: []string{"LIVEAGENT_HOME", "K_BRAIN_HOME"}, defaults: []string{liveAgentBaseDir()}},
		{agent: "minimax-code", vars: []string{"MINIMAX_DATA_DIR", "MAVIS_DATA_DIR"}, defaults: []string{minimaxBaseDir()}},
		{agent: "agy", defaults: []string{agyBaseDir()}},
		{agent: "devin", vars: []string{"DEVIN_SESSIONS_DIR"}, several: true, defaults: devinCLIBaseDirs()},
		{agent: "kirocrew", vars: []string{"KIROCREW_HOME"}, defaults: []string{kiroCrewSessions()}},
	}
	// The variable names come from docs/agents/agents.yaml. A name added
	// there is one the scanner reads; the list above is only the fallback
	// when the map has no entry.
	for i := range specs {
		a, ok := agentdocs.ByID(specs[i].agent)
		if !ok {
			continue
		}
		specs[i].vars = append([]string(nil), a.Vars...)
	}
	return specs
}

// storeOverride is the folders the user named for agent, or nil.
func storeOverride(agent string) []string {
	dirs := settings.Shared().SessionStores[agent]
	if len(dirs) == 0 {
		return nil
	}
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if d = strings.TrimSpace(d); d != "" {
			out = append(out, cleanStoreDir(d))
		}
	}
	return out
}

// storeRoots is agent's folders in effect: the user's, else def, else a
// folder the map only infers when nothing of the agent's own is on disk.
func storeRoots(agent string, def []string) []string {
	if o := storeOverride(agent); len(o) > 0 {
		return o
	}
	if storeAnyExists(def) {
		return def
	}
	if inf := inferredExisting(agent); len(inf) > 0 {
		return inf
	}
	return def
}

// inferredExisting is the map's inferred folders that exist. Tests replace it.
var inferredExisting = agentdocs.ExistingInferred

func storeAnyExists(dirs []string) bool {
	for _, d := range dirs {
		if isStoreDir(d) {
			return true
		}
	}
	return false
}

// storeRoot is a single-folder agent's folder in effect.
func storeRoot(agent, def string) string {
	if o := storeOverride(agent); len(o) > 0 {
		return o[0]
	}
	return def
}

// cleanStoreDir is dir with ~, $VAR and %VAR% resolved and a trailing
// separator dropped: a folder typed into another editor arrives as the user
// sees it.
func cleanStoreDir(dir string) string {
	dir = strings.TrimSpace(dir)
	dir = expandHome(dir)
	dir = os.ExpandEnv(dir)
	dir = expandPercentEnv(dir)
	if strings.TrimSpace(dir) == "" {
		return "" // not the current folder
	}
	return filepath.Clean(dir)
}

// expandPercentEnv is os.ExpandEnv for Windows' %VAR% spelling.
func expandPercentEnv(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			b.WriteString(s)
			return b.String()
		}
		name := s[i+1 : i+1+j]
		v, ok := os.LookupEnv(name)
		if !ok {
			b.WriteString(s[:i+1])
			s = s[i+1:]
			continue
		}
		b.WriteString(s[:i])
		b.WriteString(v)
		s = s[i+2+j:]
	}
}

// StoreLocations is every supported agent's session folders as this computer
// resolves them, and the chain that led there.
func StoreLocations() []StoreLocation {
	specs := storeSpecs()
	out := make([]StoreLocation, 0, len(specs))
	for _, s := range specs {
		loc := StoreLocation{Agent: s.agent, Several: s.several}
		names := map[string]string{} // folder → the variable naming it
		for _, v := range s.vars {
			if x := appdir.Getenv(v); x != "" {
				names[cleanStoreDir(x)] = v
			}
		}
		seen := map[string]bool{}
		// the folders the agent's own resolution finds, wherever the
		// folders in effect are
		first := ""
		for _, d := range s.defaults {
			d = cleanStoreDir(d)
			if d == "" || seen[d] {
				continue
			}
			seen[d] = true
			loc.Defaults = append(loc.Defaults, d)
			if first == "" {
				first = d
			}
		}
		if o := storeOverride(s.agent); len(o) > 0 {
			loc.Overridden = true
			seen = map[string]bool{}
			for _, d := range o {
				if seen[d] {
					continue
				}
				seen[d] = true
				loc.Roots = append(loc.Roots, d)
				loc.Sources = append(loc.Sources, stampProbe(StoreSource{Kind: "setting", Path: d, Exists: isStoreDir(d), Confidence: ConfidenceManual}, time.Now()))
			}
			// the chain the agent would resolve on its own, still told so the
			// pages can name what a named folder replaces
			for _, d := range loc.Defaults {
				if seen[d] {
					continue
				}
				loc.Sources = append(loc.Sources, storeSource(d, first, names, s.accounts))
			}
			out = append(out, loc)
			continue
		}
		if !storeAnyExists(loc.Defaults) {
			for _, d := range inferredExisting(s.agent) {
				if seen[d] {
					continue
				}
				seen[d] = true
				loc.Roots = append(loc.Roots, d)
				loc.Sources = append(loc.Sources, stampProbe(StoreSource{Kind: "inferred", Path: d, Exists: true, Confidence: ConfidenceInferred}, time.Now()))
			}
		}
		if len(loc.Roots) == 0 {
			for _, d := range loc.Defaults {
				loc.Roots = append(loc.Roots, d)
				loc.Sources = append(loc.Sources, storeSource(d, first, names, s.accounts))
			}
		}
		out = append(out, loc)
	}
	return out
}

// storeSource is why dir is one of an agent's own folders: the variable that
// named it, another account's home (accounts), another folder the agent reads
// (extra), or the platform's default.
func storeSource(d, first string, names map[string]string, accounts bool) StoreSource {
	src := StoreSource{Kind: "default", Path: d, Exists: isStoreDir(d), Confidence: ConfidenceDefault}
	if v, ok := names[d]; ok {
		src.Kind, src.Var, src.Confidence = "variable", v, ConfidenceConfig
	} else if d != first {
		if accounts {
			src.Kind, src.Confidence = "account", ConfidenceAccount
		} else {
			src.Kind, src.Confidence = "extra", ConfidenceExtra
		}
	}
	return stampProbe(src, time.Now())
}

// isStoreDir says whether dir holds something: an agent's store can be a
// folder or, for the database readers, the folder its database is in.
func isStoreDir(dir string) bool {
	st, err := os.Stat(dir)
	return err == nil && st.IsDir()
}

// ErrStoreDir: not a folder agentferry can read a store from.
var ErrStoreDir = errors.New("that is not an absolute folder")

// SetStoreRoots names agent's session folders as the user chose them, and
// forgets the kept listings so the next one reads them; dirs empty puts the
// agent's own resolution back.
func SetStoreRoots(agent string, dirs []string) error {
	spec := StoreLocation{}
	for _, s := range storeSpecs() {
		if s.agent == agent {
			spec.Agent = agent
			break
		}
	}
	if spec.Agent == "" {
		return fmt.Errorf("unknown agent %q", agent)
	}
	var clean []string
	seen := map[string]bool{}
	for _, d := range dirs {
		d = cleanStoreDir(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if !filepath.IsAbs(d) && !(len(d) > 1 && d[1] == ':') {
			return fmt.Errorf("%w: %s", ErrStoreDir, d)
		}
		if seen[d] {
			continue
		}
		seen[d] = true
		clean = append(clean, d)
	}
	if err := settings.SetSessionStores(agent, clean); err != nil {
		return err
	}
	Reset()
	return nil
}
