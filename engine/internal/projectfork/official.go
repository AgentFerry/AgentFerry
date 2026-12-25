package projectfork

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/library"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

// errAlreadyFerried is a write that found its own loop mark and the same
// text, so it is not written again.
var errAlreadyFerried = errors.New("already ferried")

// Step is one of the six ferry steps. A step that did not finish keeps Note.
type Step struct {
	Name string `json:"name"`
	Done bool   `json:"done"`
	Note string `json:"note,omitempty"`
}

// Official is one folder as the target agent lists or opens it.
// How is "list" when the agent's own project list names the folder, and
// "folder" when the agent treats the working directory as the project and
// the file it opens there was read back. Native is the independent read of
// the lists the agent's UI draws from: a ferry says what it could confirm,
// not what it wrote.
type Official struct {
	Agent  string   `json:"agent"`
	Path   string   `json:"path"`
	Name   string   `json:"name,omitempty"`
	How    string   `json:"how,omitempty"`
	Native string   `json:"native,omitempty"`
	Notes  []string `json:"notes,omitempty"`
}

// nativeVerdicts name the outcome of a read of the target's own lists.
const (
	nativeConfirmed = "confirmed"
	nativePartial   = "partial"
	nativeNone      = "none"
)

// CanReceiveProject says a project ferry can leave something this agent
// itself lists or opens: its project list, or a file in the working
// directory that it reads.
func CanReceiveProject(agent string) bool {
	if HasOfficialList(agent) {
		return true
	}
	return library.ProjectInstrFile(agent) != "" || library.ProjectMCPFile(agent) != "" || library.ProjectSkillsDir(agent) != ""
}

// HasOfficialList says agentferry knows a project list this agent reads.
func HasOfficialList(agent string) bool {
	if agent == "claude-desktop" {
		return true
	}
	_, ok := officialPath(".", agent)
	return ok
}

func officialPath(home, agent string) (string, bool) {
	switch agent {
	case "claude":
		if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
			return filepath.Join(d, ".claude.json"), true
		}
		if home == "" {
			return "", false
		}
		return filepath.Join(home, ".claude.json"), true
	case "gemini":
		if home == "" {
			return "", false
		}
		return filepath.Join(home, ".gemini", "projects.json"), true
	case "qwen":
		// Qwen Code's home is the Gemini CLI storage it forked
		// (getGlobalQwenDir). The project list is projects.json there,
		// the same map Gemini CLI reads.
		if d := os.Getenv("QWEN_HOME"); d != "" {
			return filepath.Join(d, "projects.json"), true
		}
		if home == "" {
			return "", false
		}
		return filepath.Join(home, ".qwen", "projects.json"), true
	case "codex":
		if d := os.Getenv("CODEX_HOME"); d != "" {
			return filepath.Join(d, "config.toml"), true
		}
		if home == "" {
			return "", false
		}
		return filepath.Join(home, ".codex", "config.toml"), true
	default:
		return "", false
	}
}

// ReadOfficial reads the target agent's own project list. It does not
// look at agentferry's Projects page.
func ReadOfficial(home, agent string) ([]Official, error) {
	if agent == "claude-desktop" {
		var out []Official
		names := sessions.DesktopProjectNames()
		for _, p := range sessions.DesktopListedProjects() {
			name := names[filepath.Clean(p)]
			if name == "" {
				name = filepath.Base(p)
			}
			out = append(out, Official{Agent: agent, Path: p, Name: name, How: "list"})
		}
		return out, nil
	}
	path, ok := officialPath(home, agent)
	if !ok {
		return nil, fmt.Errorf("%s", ProjectFerry(agent, false).Why)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	switch agent {
	case "claude":
		var m struct {
			Projects map[string]struct {
				Trusted bool `json:"hasTrustDialogAccepted"`
			} `json:"projects"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, err
		}
		var out []Official
		for p, e := range m.Projects {
			if e.Trusted {
				out = append(out, Official{Agent: agent, Path: p})
			}
		}
		return out, nil
	case "gemini", "qwen":
		var m struct {
			Projects map[string]string `json:"projects"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, err
		}
		var out []Official
		for p, name := range m.Projects {
			out = append(out, Official{Agent: agent, Path: p, Name: name})
		}
		for i := range out {
			out[i].How = "list"
		}
		return out, nil
	case "codex":
		out := codexProjects(b)
		for i := range out {
			out[i].How = "list"
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s", ProjectFerry(agent, false).Why)
	}
}

func registerOfficial(r Request) (*Official, string, error) {
	if !HasOfficialList(r.To) {
		return readFolderProject(r)
	}
	if r.To != "claude-desktop" && r.Home == "" && os.Getenv("CLAUDE_CONFIG_DIR") == "" {
		return nil, "no home was given, so the target agent's project list was not written", nil
	}
	prevPath, _ := officialPath(r.Home, r.To)
	if r.To == "claude-desktop" {
		prevPath = sessions.DesktopProjectFile(r.Dir)
	}
	prev, _ := os.ReadFile(prevPath)
	spaceBefore := ""
	if r.To == "claude-desktop" {
		spaceBefore = sessions.DesktopSpaceID(r.Dir)
	}
	restoreDesktopSpace := func() {
		if r.To != "claude-desktop" || spaceBefore != "" {
			return
		}
		if id, file := sessions.DesktopSpaceOf(r.Dir); id != "" {
			_ = sessions.RemoveDesktopSpace(file, id)
		}
	}
	if err := writeOfficial(r.Home, r.To, r.Dir); err != nil {
		if len(prev) > 0 {
			_ = os.WriteFile(prevPath, prev, 0o600)
		}
		restoreDesktopSpace()
		return nil, "", err
	}
	listed, err := ReadOfficial(r.Home, r.To)
	if err != nil || !officialHas(listed, r.Dir) {
		if len(prev) == 0 {
			_ = os.Remove(prevPath)
		} else {
			_ = os.WriteFile(prevPath, prev, 0o600)
		}
		restoreDesktopSpace()
		if err != nil {
			return nil, "", err
		}
		return nil, "", errors.New("the target agent's project list does not show this folder")
	}
	if r.To == "codex" {
		// config.toml is what the codex CLI trusts; the ChatGPT app's
		// Projects page reads the app-server's own store. A ferry that
		// only wrote config.toml succeeds in the CLI and stays invisible
		// in the app, so add the folder there too and read it back.
		// Without a codex executable there is no app store to update.
		if _, _, err := codexAppEnsure(r.Dir); err != nil && !errors.Is(err, errCodexAppUnavailable) {
			if len(prev) == 0 {
				_ = os.Remove(prevPath)
			} else {
				_ = os.WriteFile(prevPath, prev, 0o600)
			}
			return nil, "", err
		}
	}
	name := filepath.Base(r.Dir)
	official := &Official{Agent: r.To, Path: r.Dir, Name: name, How: "list"}
	// The read above is of the file just written. Ask the target's own
	// lists as well, through the sessions package's independent readers.
	read, err := nativeVisible(r.Home, r.To, r.Dir, nil)
	if err != nil {
		return nil, "", err
	}
	nativeVerdictOf(official, read)
	return official, "", nil
}

// readFolderProject checks the file in the working directory that this
// agent opens. Agents that keep no separate project list are not given
// one. A missing file is written under the name the agent already reads,
// then read back.
func readFolderProject(r Request) (*Official, string, error) {
	rel := library.ProjectInstrFile(r.To)
	if rel != "" {
		path := filepath.Join(r.Dir, filepath.FromSlash(rel))
		b, err := os.ReadFile(path)
		if err != nil || len(strings.TrimSpace(string(b))) == 0 {
			body := strings.TrimSpace(r.Seed)
			if body == "" {
				body = "# " + filepath.Base(r.Dir)
			}
			if note := sessions.FerryNote(r.From); !strings.Contains(body, note) {
				body = note + "\n\n" + body
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return nil, "", err
			}
			if err := os.WriteFile(path, []byte(body+"\n"), 0o644); err != nil {
				return nil, "", err
			}
			b, err = os.ReadFile(path)
			if err != nil || len(strings.TrimSpace(string(b))) == 0 {
				return nil, "", errors.New("the file this agent opens in the project could not be read back")
			}
		}
		return &Official{Agent: r.To, Path: r.Dir, Name: filepath.Base(r.Dir), How: "folder"}, "", nil
	}
	// A project MCP file that is already there is the one the agent opens.
	// A missing or empty file means this project has no servers: that must
	// not stop the ferry, and the file is not invented over the user's text.
	if rel = library.ProjectMCPFile(r.To); rel != "" {
		path := projectRelPath(r.Dir, rel)
		if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			return &Official{Agent: r.To, Path: r.Dir, Name: filepath.Base(r.Dir), How: "folder"}, "", nil
		}
	}
	if rel = library.ProjectSkillsDir(r.To); rel != "" {
		path := projectRelPath(r.Dir, rel)
		if err := os.MkdirAll(path, 0o755); err != nil {
			return nil, "", err
		}
		st, err := os.Stat(path)
		if err != nil || !st.IsDir() {
			return nil, "this agent reads project skills from " + rel + ", and that folder could not be read back", nil
		}
		return &Official{Agent: r.To, Path: r.Dir, Name: filepath.Base(r.Dir), How: "folder"}, "", nil
	}
	if rel = library.ProjectMCPFile(r.To); rel != "" {
		return writeEmptyProjectMCP(r, rel)
	}
	return nil, ProjectFerry(r.To, false).Why, nil
}

// projectRelPath joins a project folder and a slash-separated relative
// path with this operating system's separator.
func projectRelPath(dir, rel string) string {
	return filepath.Join(dir, filepath.FromSlash(rel))
}

// writeEmptyProjectMCP writes a server list with no entries when the
// agent has no other project file to open, then reads that file back.
// An existing file is left as it is. Nothing in the new file is a secret.
func writeEmptyProjectMCP(r Request, rel string) (*Official, string, error) {
	path := projectRelPath(r.Dir, rel)
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		return &Official{Agent: r.To, Path: r.Dir, Name: filepath.Base(r.Dir), How: "folder"}, "", nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, "", err
	}
	body := emptyProjectMCP(r.To)
	if body == "" {
		return nil, "this agent reads " + rel + " in the project folder, and that file could not be read back", nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return nil, "", err
	}
	b, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(b)) != strings.TrimSpace(body) {
		return nil, "this agent reads " + rel + " in the project folder, and that file could not be read back", nil
	}
	if !emptyMCPReads(path, r.To) {
		return nil, "this agent reads " + rel + " in the project folder, and that file could not be read back", nil
	}
	return &Official{Agent: r.To, Path: r.Dir, Name: filepath.Base(r.Dir), How: "folder"}, "", nil
}

// emptyProjectMCP is a project MCP file with no servers and no secrets.
// "" when this package does not know a shape the agent will open.
func emptyProjectMCP(agent string) string {
	switch agent {
	case "zcode":
		return "{\n  \"mcp\": {\"servers\": {}}\n}\n"
	case "agy", "antigravity", "omp", "trae-cn", "pi", "claude", "codebuddy", "droid", "cursor", "gemini", "qwen", "qoder", "qoder-cn":
		return "{\n  \"mcpServers\": {}\n}\n"
	default:
		return ""
	}
}

// emptyMCPReads says the written file is a server list this agent's
// project reader accepts, and that the list is empty.
func emptyMCPReads(path, agent string) bool {
	switch agent {
	case "zcode":
		var root struct {
			MCP struct {
				Servers map[string]json.RawMessage `json:"servers"`
			} `json:"mcp"`
		}
		b, err := os.ReadFile(path)
		return err == nil && json.Unmarshal(b, &root) == nil && root.MCP.Servers != nil && len(root.MCP.Servers) == 0
	default:
		shape := mcpShapes[agent]
		if shape == "" || shape == "unsupported" {
			return false
		}
		got, err := readMCP(path, shape)
		return err == nil && len(got) == 0
	}
}

func officialHas(list []Official, dir string) bool {
	for _, o := range list {
		if sameProjectPath(o.Path, dir) {
			return true
		}
	}
	return false
}

// sameProjectPath reports one folder. Windows and macOS keep a path's case
// as the program that wrote it did, so those two compare without case.
func sameProjectPath(a, b string) bool {
	// A Windows path can keep its extended-length prefix and drive letter
	// in a project list read on another OS. Judge the paths by the flavor
	// they were written in, not by the OS doing the reading; the explicit
	// goos argument below is for the tests of that rule.
	goos := runtime.GOOS
	if isWindowsPath(a) || isWindowsPath(b) {
		goos = "windows"
	}
	return projectPathsEqual(goos, a, b)
}

func projectPathsEqual(goos, a, b string) bool {
	trim := func(p string) string {
		if goos == "windows" {
			p = strings.TrimPrefix(p, `\\?\`)
			p = strings.TrimPrefix(p, `//?/`)
		}
		return filepath.Clean(p)
	}
	a, b = trim(a), trim(b)
	if a == b {
		return true
	}
	if goos == "windows" || goos == "darwin" {
		return strings.EqualFold(a, b)
	}
	return false
}

// isWindowsPath reports a path whose drive letter or UNC form only Windows
// writes. A reader may see one in a project list made on Windows even when
// it is running elsewhere.
func isWindowsPath(p string) bool {
	if strings.HasPrefix(p, `\\`) {
		return true
	}
	return len(p) >= 2 && p[1] == ':' && (p[0] >= 'A' && p[0] <= 'Z' || p[0] >= 'a' && p[0] <= 'z')
}

func writeOfficial(home, agent, dir string) error {
	if agent == "claude-desktop" {
		// Conversations already wrote one record each. A folder record
		// would reuse one filename and drop their cliSessionId.
		if len(sessions.DesktopLinkedIDs(dir)) == 0 {
			if _, err := sessions.WriteDesktopProject(dir, filepath.Base(dir), ""); err != nil {
				return err
			}
		}
		// The Code tab's records list sessions; the app's Projects sidebar
		// reads the account's spaces.json, so the folder itself is added as
		// a project there too. A project the user already made is reused.
		_, _, err := sessions.EnsureDesktopSpace(dir, filepath.Base(dir))
		return err
	}
	path, ok := officialPath(home, agent)
	if !ok {
		return fmt.Errorf("%s", ProjectFerry(agent, false).Why)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if agent == "codex" {
		return writeCodexList(path, dir)
	}
	root := map[string]json.RawMessage{}
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &root); err != nil {
			return err
		}
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	switch agent {
	case "claude":
		projects := map[string]json.RawMessage{}
		if raw := root["projects"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &projects); err != nil {
				return err
			}
		}
		entry := map[string]any{}
		if raw := projects[dir]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &entry); err != nil {
				return err
			}
		}
		entry["hasTrustDialogAccepted"] = true
		entry["agentferryFerry"] = LoopMark
		eb, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		projects[dir] = eb
		pb, err := json.Marshal(projects)
		if err != nil {
			return err
		}
		root["projects"] = pb
	case "gemini", "qwen":
		projects := map[string]string{}
		if raw := root["projects"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &projects); err != nil {
				return err
			}
		}
		projects[dir] = filepath.Base(dir)
		pb, err := json.Marshal(projects)
		if err != nil {
			return err
		}
		root["projects"] = pb
		root["ferry"] = json.RawMessage(strconvQuote(LoopMark))
	default:
		return fmt.Errorf("%s", ProjectFerry(agent, false).Why)
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	if !Marked(string(out)) {
		return errors.New("the project list was written without the loop mark")
	}
	return os.WriteFile(path, append(out, '\n'), 0o600)
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// writeCodexList adds one [projects."dir"] table to Codex's config.toml.
// A key already in the file stays. The table carries the loop mark as a comment.
func writeCodexList(path, dir string) error {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(b)
	header := "[projects." + strconv.Quote(dir) + "]"
	if !strings.Contains(text, header) {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if text != "" && !strings.HasSuffix(text, "\n\n") {
			text += "\n"
		}
		text += header + "\ntrust_level = \"trusted\"\n# " + LoopMark + "\n"
	} else if !Marked(text) {
		text = strings.Replace(text, header+"\n", header+"\n# "+LoopMark+"\n", 1)
	}
	if !Marked(text) {
		return errors.New("the project list was written without the loop mark")
	}
	return os.WriteFile(path, []byte(text), 0o600)
}

func codexProjects(b []byte) []Official {
	var cur string
	var trusted bool
	var out []Official
	flush := func() {
		if cur != "" && trusted {
			out = append(out, Official{Agent: "codex", Path: cur})
		}
	}
	for _, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			flush()
			cur, trusted = "", false
			if rest, ok := strings.CutPrefix(t, "[projects."); ok {
				q := strings.TrimSuffix(rest, "]")
				if p, err := strconv.Unquote(q); err == nil {
					cur = p
				}
			}
			continue
		}
		if cur != "" && strings.HasPrefix(t, "trust_level") && strings.Contains(t, `"trusted"`) {
			trusted = true
		}
	}
	flush()
	return out
}

// dropOfficial removes the folder this ferry wrote into the agent's list.
// Other entries and other keys stay.
func dropOfficial(agent, path, dir string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if agent == "codex" {
		return os.WriteFile(path, []byte(dropCodexTable(string(b), dir)), 0o600)
	}
	if agent == "claude-desktop" {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(b, &root) != nil || root["projects"] == nil {
		return nil
	}
	switch agent {
	case "claude":
		projects := map[string]json.RawMessage{}
		if json.Unmarshal(root["projects"], &projects) != nil {
			return nil
		}
		delete(projects, dir)
		pb, err := json.Marshal(projects)
		if err != nil {
			return err
		}
		root["projects"] = pb
	case "gemini", "qwen":
		projects := map[string]string{}
		if json.Unmarshal(root["projects"], &projects) != nil {
			return nil
		}
		delete(projects, dir)
		pb, err := json.Marshal(projects)
		if err != nil {
			return err
		}
		root["projects"] = pb
	default:
		return nil
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o600)
}

func dropCodexTable(text, dir string) string {
	header := "[projects." + strconv.Quote(dir) + "]"
	lines := strings.Split(text, "\n")
	var out []string
	skip := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			skip = t == header
		}
		if skip {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func handoffText(ss []FerrySession) string {
	var b strings.Builder
	b.WriteString("## Handoff\n")
	n := len(ss)
	if n > 8 {
		n = 8
	}
	for _, s := range ss[:n] {
		b.WriteString("- ")
		if s.Title != "" {
			b.WriteString(s.Title)
		} else {
			b.WriteString(s.ID)
		}
		if s.At.Year() > 1 {
			b.WriteString(" (")
			b.WriteString(s.At.UTC().Format(time.RFC3339))
			b.WriteString(")")
		}
		b.WriteString("\n")
	}
	notes := handoffNotes(ss)
	for _, part := range notes {
		b.WriteString("\n## ")
		b.WriteString(part.name)
		b.WriteByte('\n')
		for _, line := range part.lines {
			b.WriteString("- ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	b.WriteString("Recall stays read-only through the source. These sessions were not copied.\n")
	return b.String()
}

type handoffPart struct {
	name  string
	lines []string
}

// handoffNotes pulls goal, decision, pitfall and next-step lines from
// recorded conversation text. A heading with no such line is left out.
// A field that is not written as a label or a heading is omitted.
func handoffNotes(ss []FerrySession) []handoffPart {
	var texts []string
	n := len(ss)
	if n > 3 {
		n = 3
	}
	for _, s := range ss[:n] {
		got, ok := sessions.Find(s.Agent, s.ID)
		if !ok {
			continue
		}
		tr, err := sessions.TranscriptOf(got)
		if err != nil {
			continue
		}
		for _, p := range tr.Parts {
			if p.Kind == "thinking" {
				continue
			}
			texts = append(texts, p.Text)
		}
	}
	return collectHandoff(texts...)
}

// collectHandoff keeps lines the conversation already labeled, and the
// lines under a heading that names the field. Other prose is left out.
func collectHandoff(texts ...string) []handoffPart {
	var goal, decision, pitfall, next []string
	seen := map[string]bool{}
	var section *[]string
	add := func(bucket *[]string, line string) {
		line = clipHandoff(line)
		if line == "" || seen[line] || len(*bucket) >= 8 {
			return
		}
		seen[line] = true
		*bucket = append(*bucket, line)
	}
	for _, text := range texts {
		section = nil
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if name, ok := handoffHeading(line); ok {
				section = handoffBucket(name, &goal, &decision, &pitfall, &next)
				continue
			}
			body := handoffBullet(line)
			if kind, rest, ok := handoffLabel(body); ok {
				add(handoffBucket(kind, &goal, &decision, &pitfall, &next), rest)
				continue
			}
			if section != nil {
				add(section, body)
			}
		}
	}
	var out []handoffPart
	if len(goal) > 0 {
		out = append(out, handoffPart{"Goal", goal})
	}
	if len(decision) > 0 {
		out = append(out, handoffPart{"Decisions", decision})
	}
	if len(pitfall) > 0 {
		out = append(out, handoffPart{"Pitfalls", pitfall})
	}
	if len(next) > 0 {
		out = append(out, handoffPart{"Next steps", next})
	}
	return out
}

func handoffBucket(kind string, goal, decision, pitfall, next *[]string) *[]string {
	switch kind {
	case "goal":
		return goal
	case "decision":
		return decision
	case "pitfall":
		return pitfall
	case "next":
		return next
	}
	return nil
}

func handoffHeading(line string) (string, bool) {
	s := strings.TrimSpace(line)
	if strings.HasPrefix(s, "#") {
		s = strings.TrimSpace(strings.TrimLeft(s, "#"))
	} else if strings.ContainsAny(s, ":：") {
		return "", false
	}
	return handoffKind(s)
}

func handoffBullet(line string) string {
	s := strings.TrimSpace(line)
	s = strings.TrimLeft(s, "-*• \t")
	if n := strings.Index(s, ". "); n > 0 && n < 4 && isDigits(s[:n]) {
		s = strings.TrimSpace(s[n+2:])
	}
	return strings.TrimSpace(s)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func handoffLabel(line string) (kind, rest string, ok bool) {
	idx := strings.IndexAny(line, ":：")
	if idx <= 0 {
		return "", "", false
	}
	kind, ok = handoffKind(line[:idx])
	if !ok {
		return "", "", false
	}
	rest = strings.TrimSpace(line[idx:])
	rest = strings.TrimLeft(rest, ":：")
	rest = strings.TrimSpace(rest)
	return kind, rest, rest != ""
}

func handoffKind(label string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "goal", "goals", "目标":
		return "goal", true
	case "decision", "decisions", "decided", "决定":
		return "decision", true
	case "pitfall", "pitfalls", "坑":
		return "pitfall", true
	case "next", "next step", "next steps", "下一步":
		return "next", true
	}
	return "", false
}

func clipHandoff(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 240 {
		s = string(r[:240])
	}
	return s
}

func ferrySteps(listNote string, listed bool, delivery string) []Step {
	list := Step{Name: "list", Done: listed, Note: listNote}
	read := Step{Name: "readback", Done: listed, Note: listNote}
	return []Step{
		{Name: "preview", Done: true},
		{Name: "write", Done: true},
		list,
		{Name: "sessions", Done: true, Note: delivery},
		{Name: "stamp", Done: true},
		read,
	}
}

// ferryStepsWithNative keeps the six steps but makes "readback" report what
// an independent read of the target's own lists confirmed. "list" still
// says whether the folder or the app's list file was written and read back.
func ferryStepsWithNative(listNote string, listed bool, delivery string, read nativeRead) []Step {
	out := ferrySteps(listNote, listed, delivery)
	ok := read.verdict == nativeConfirmed
	out[5].Done = ok
	out[5].Note = ""
	if !ok {
		out[5].Note = strings.Join(read.notes, "; ")
	}
	return out
}

const batchFile = ".agentferry/ferry-batch.json"

// batchState is what a project's full ferries already wrote, by target
// agent. A ferry to a second agent is not a resume of the first, and an
// undone ferry's conversations are carried again.
type batchState map[string][]string

// loadBatch is the source conversations a full ferry to one target already
// wrote there.
func loadBatch(dir, to string) map[string]bool {
	out := map[string]bool{}
	for _, id := range readBatch(dir)[to] {
		out[id] = true
	}
	return out
}

func saveBatch(dir, to string, done map[string]bool) error {
	state := readBatch(dir)
	ids := make([]string, 0, len(done))
	for id := range done {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		delete(state, to)
	} else {
		state[to] = ids
	}
	return writeBatch(dir, state)
}

// readBatch reads the file. A file written before the state was kept by
// target is a bare id list: its ids belong to the folder's newest ferry.
// A Claude Desktop ferry from before its Code tab's store was written is
// not believed, because those records went where that tab does not read, so
// its conversations are carried again.
func readBatch(dir string) batchState {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(batchFile)))
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		return batchState{}
	}
	var state batchState
	if json.Unmarshal(b, &state) == nil && state != nil {
		return state
	}
	var ids []string
	if json.Unmarshal(b, &ids) != nil {
		return batchState{}
	}
	last, err := Last(dir)
	if err != nil || last == nil || last.To == "" || last.To == "claude-desktop" {
		return batchState{}
	}
	return batchState{last.To: ids}
}

func writeBatch(dir string, state batchState) error {
	for to, ids := range state {
		if len(ids) == 0 {
			delete(state, to)
		}
	}
	p := filepath.Join(dir, filepath.FromSlash(batchFile))
	if len(state) == 0 {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

// forgetBatch takes back the source conversations an undone ferry wrote, so
// a ferry after the undo carries them again. A manifest from before ferries
// recorded them takes the whole target's list out.
func forgetBatch(dir, to string, ids []string) error {
	state := readBatch(dir)
	have := state[to]
	if len(have) == 0 {
		return nil
	}
	if len(ids) == 0 {
		delete(state, to)
		return writeBatch(dir, state)
	}
	drop := map[string]bool{}
	for _, id := range ids {
		drop[id] = true
	}
	keep := make([]string, 0, len(have))
	for _, id := range have {
		if !drop[id] {
			keep = append(keep, id)
		}
	}
	if len(keep) == 0 {
		delete(state, to)
	} else {
		state[to] = keep
	}
	return writeBatch(dir, state)
}

func carrySessions(r Request, carry func(Relay) (Session, error)) ([]Session, Tally, error) {
	list := r.Sessions
	var tally Tally
	tally.Source = len(list)
	if r.Full {
		if carry == nil && tally.Source > 0 {
			return nil, tally, errors.New("no writer was given for the conversation")
		}
		done := loadBatch(r.Dir, r.To)
		was := map[string]SideItem{}
		if link, ok := readLink(r.Dir); ok && link.To == r.To {
			for _, it := range link.Source.Items {
				was[it.ID] = it
			}
		}
		var reasons []string
		var out []Session
		for _, s := range list {
			// F-279: a conversation whose fingerprint matches the last
			// ferry is not written again. A changed one is, even though
			// its id is in the batch.
			if prev, ok := was[s.ID]; ok && s.Rev != "" && prev.Rev == s.Rev && prev.Messages == s.Messages && prev.LastID == s.LastID {
				tally.Skipped++
				reasons = append(reasons, s.ID+": unchanged since the last ferry")
				continue
			}
			if done[s.ID] {
				if _, ok := was[s.ID]; !ok || s.Rev == "" {
					tally.Skipped++
					reasons = append(reasons, s.ID+": already written in this batch")
					continue
				}
			}
			c, err := carry(Relay{Agent: s.Agent, ID: s.ID, Title: s.Title, Last: s.At})
			if err != nil {
				tally.Failed++
				reasons = append(reasons, s.ID+": "+err.Error())
				continue
			}
			c.Source = s.ID
			if c.Original.Year() <= 1 {
				c.Original = s.At
			}
			if c.Imported.Year() <= 1 {
				c.Imported = time.Now().UTC()
			}
			out = append(out, c)
			tally.Written++
			done[s.ID] = true
			if err := saveBatch(r.Dir, r.To, done); err != nil {
				return out, tally, err
			}
		}
		tally.Reasons = reasons
		return out, tally, tally.Balanced()
	}
	var out []Session
	var reasons []string
	carried := ""
	if r.Carry && r.Relay != nil {
		if carry == nil {
			return nil, tally, errors.New("no writer was given for the conversation")
		}
		c, err := carry(*r.Relay)
		if err != nil {
			return nil, tally, err
		}
		c.Source = r.Relay.ID
		if c.Original.Year() <= 1 {
			c.Original = r.Relay.Last
		}
		if c.Imported.Year() <= 1 {
			c.Imported = time.Now().UTC()
		}
		out = append(out, c)
		tally.Written++
		carried = r.Relay.ID
		if len(list) == 0 {
			tally.Source = 1
		}
	}
	seen := false
	for _, s := range list {
		if s.ID == carried {
			seen = true
			continue
		}
		tally.Skipped++
	}
	if carried != "" && !seen && len(list) > 0 {
		tally.Source++
	}
	if tally.Skipped > 0 {
		reasons = append(reasons, "default delivery is L1+L2+L4; full import was not chosen")
	}
	if tally.Source == 0 && r.Relay != nil && !r.Carry {
		tally.Source = 1
		tally.Skipped = 1
		reasons = []string{"default delivery is L1+L2+L4; full import was not chosen"}
	}
	tally.Reasons = reasons
	return out, tally, tally.Balanced()
}
