package sessions

// Carrying a conversation over to an agent that can't read the session's
// own file (0xPlato on X): Claude Code's is converted into a new Codex
// session, and Codex's into a new Claude Code session, each in that agent's
// own folder and form, so its own resume opens it. The source file is only
// read. OpenCode (carry_opencode.go), Grok Build (carry_grok.go), Pi and
// oh-my-pi (carry_pi.go) are read and written through the same items, so
// each of the six goes on in any other. Raft's and Cindy's agents (Pi's
// files) and Qoder's CLI (Claude Code's) are read the same way, and go on
// in those six.
//
// What goes over: what the user and the agent said, a shell command and what
// it printed as the target's own tool call and result (Claude Code's Bash,
// Codex's exec_command), every other tool's call and result as words the
// agent said (the target has no tool of that name), and the user's pasted
// images. What doesn't: reasoning. Claude Code's thinking is checked by its
// signature and Codex's by its encrypted_content, neither of which the other
// vendor can read, and a summary of it is only what the model thought. The
// target picks its model as it does for any resumed session: Codex from its
// config.toml (the rollout names none and keeps no base_instructions, so
// Codex uses its own), Claude Code from its settings; the assistant lines
// say "<synthetic>", Claude Code's own name for a line no model wrote here,
// so agentferry's usage counts none of them as a call.
//
// The conversion runs when the user asks for it (CarryOver), never on a
// listing, and the one made from a file's bytes is handed back again while
// it is there, so a second click doesn't make a second session.

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agentferry/agentferry/engine/internal/codexsummary"
	"github.com/agentferry/agentferry/engine/internal/proc"
	"github.com/google/uuid"
)

// carryItem is one thing said in a conversation, in neither agent's form.
type carryItem struct {
	Kind   string   // user | assistant | call | result
	Text   string   // what was said; a result's output
	Images []string // a user's images, as data: URLs
	// a call's: its tool and input, the shell line when it ran one, and
	// the folder it ran in
	Name    string
	Input   string
	Shell   string
	Workdir string
	ID      string // a call's, and its result's
	IsError bool
	// a call's result, once paired
	Result string
	Done   bool
	Time   time.Time
}

// carryResultMax is the most of one tool's output carried over: the rest is
// cut, as a model's context would have cut it.
const carryResultMax = 64 << 10

// CarryResult is a session carried over: the new one, and the line that
// opens it in its folder.
type CarryResult struct {
	Agent   string `json:"agent"`
	ID      string `json:"id"`
	Path    string `json:"path"`
	Command string `json:"command"`
	// Truncated says the source was too long to read whole and the target
	// has only part of it. The source session is unchanged.
	Truncated bool `json:"truncated,omitempty"`
	// Restart says the target's app reads its session list only as it
	// starts (Claude Desktop does), so the copy shows there after the app
	// is quit and opened again. The files are already written.
	Restart bool `json:"restart,omitempty"`
	// Native are the rows of Codex's own lists this carry wrote, for
	// verification and Undo. Other agents keep none. It is a pointer so
	// a CarryResult stays comparable, as its callers expect.
	Native *CodexFerryResult `json:"native,omitempty"`
}

// convertsTo are the agents a session of an agent can be converted for,
// in the order they are offered.
var convertsTo = map[string][]string{
	"kirocrew": {"codex", "claude", "pi"},
	"claude":   {"codex", "opencode", "grok", "pi", "omp", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	"codex":    {"claude", "opencode", "grok", "pi", "omp", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	"opencode": {"claude", "codex", "grok", "pi", "omp", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	"grok":     {"claude", "codex", "opencode", "pi", "omp", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	// a Pi session goes on in omp natively too (carries)
	"pi":  {"claude", "codex", "opencode", "grok", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	"omp": {"claude", "codex", "opencode", "grok", "pi", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	// Desktop's Code and Cowork sessions are Claude Code jsonl.
	"claude-desktop": {"claude", "codex", "opencode", "grok", "pi", "omp", "gemini", "qwen", "droid", "cline"},
	// read only as a target: Raft's and Cindy's agents are Pi files their
	// app starts, and Qoder's CLI keeps Claude Code's form, but no line of
	// agentferry's would open a session written for them
	"raft":     {"claude", "codex", "opencode", "grok", "pi", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	"cindy":    {"claude", "codex", "opencode", "grok", "pi", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	"qoder":    {"claude", "codex", "opencode", "grok", "pi", "omp", "claude-desktop", "gemini", "qwen", "droid", "cline"},
	"qoder-cn": {"claude", "codex", "opencode", "grok", "pi", "omp", "claude-desktop", "gemini", "qwen", "droid", "cline"},
}

// carryWriteTargets are the agents a conversation can be written into so
// the agent's own files list it again. Gemini CLI and Qwen Code get a new
// chat file in the project directory they already use. Droid and Cline get
// a new session file beside the ones they resume. Cursor, Kimi, ZCode and
// Hermes keep the conversation in a live database whose rows are not a
// session those apps open if only part of the schema is filled in.
var carryWriteTargets = []string{"claude", "codex", "opencode", "grok", "pi", "omp", "claude-desktop", "gemini", "qwen", "droid", "cline"}

func genericCarryTargets(agent string) []string {
	var out []string
	for _, to := range carryWriteTargets {
		if to != agent {
			out = append(out, to)
		}
	}
	return out
}

// CanTakeConversation says a conversation can be written into agent's own
// store. It does not mean the agent has a project list.
func CanTakeConversation(agent string) bool {
	if agent == "claude-desktop" {
		return true
	}
	for _, tos := range convertsTo {
		for _, to := range tos {
			if to == agent {
				return true
			}
		}
	}
	return false
}

// agentThere says whether an agent is installed: its command, or its folder.
// A var so tests can say. Answers are kept a little while, as the listing
// asks it of every session on every read, and only for the places they
// were looked for in: an answer kept by the agent's name alone was given
// for another folder, HOME or PATH for up to thereFor (#9593), so one
// listing offered a carry the next didn't.
var agentThere = func(agent string) bool {
	dir := ""
	switch agent {
	case "claude-desktop", "gemini", "qwen", "droid", "cline":
		return true
	case "claude":
		dir = ClaudeDir()
	case "codex":
		dir = CodexDir()
	case "opencode":
		// a session is made by OpenCode's own importer: no folder
	case "grok":
		dir = GrokDir()
	case "pi":
		dir = PiDir()
	case "omp":
		dir = OmpDir()
	default:
		return false
	}
	home, _ := os.UserHomeDir()
	where := thereWhere{dir, home, os.Getenv("PATH")}
	thereMu.Lock()
	defer thereMu.Unlock()
	if t, ok := thereAt[agent]; ok && t.where == where && time.Since(t.at) < thereFor {
		return t.ok
	}
	ok := lookOK(agent) || dir != "" && dirOK(dir)
	thereAt[agent] = there{ok, time.Now(), where}
	return ok
}

// thereFor is how long agentThere's answer for one place stands.
const thereFor = 30 * time.Second

// thereWhere is where agentThere looked: the agent's folder, and the home
// and PATH its command is found by (lookOK).
type thereWhere struct{ dir, home, path string }

type there struct {
	ok    bool
	at    time.Time
	where thereWhere
}

var (
	thereMu sync.Mutex
	thereAt = map[string]there{}
)

// forgetThere lets agentThere's answers go: a new start (Reset) looks again.
func forgetThere() {
	thereMu.Lock()
	clear(thereAt)
	thereMu.Unlock()
}

// lookOK says whether a command is installed, found as the Agents page
// finds an agent's (agent's binAt): on agentferry's PATH, else in a folder a
// user's tools are installed in (nvm, fnm, mise, bun, pnpm, Volta, npm's
// prefix), else, on Windows, on the PATH the registry has now
// (proc.FindTool). agentferry's own PATH alone misses a Pi installed under a
// Node manager its PATH doesn't reach, and its sessions lost Resume while
// the Agents page listed Pi (eachgo on Discord).
func lookOK(name string) bool { return proc.FindTool(name) != "" }
func dirOK(dir string) bool   { st, err := os.Stat(dir); return err == nil && st.IsDir() }

// carried keeps the session made from a file's bytes for a target.
var (
	carriedMu sync.Mutex
	carried   = map[carryKey]CarryResult{}
)

type carryKey struct {
	path, to, cwd string
	crew          [sha256.Size]byte
	size          int64
	mod           time.Time
}

// ErrCarryFolder asks the desktop to pick the project for the new
// session when Crew's project is remote, absent or has moved.
var ErrCarryFolder = errors.New("choose an existing project folder to continue this Kiro Crew session")

// CarryOver converts a session for the agent to (one carries offers it
// with Convert), and says how to open the new one.
func CarryOver(s Session, to string) (CarryResult, error) {
	return CarryOverInFolder(s, to, "")
}

// CarryOverInFolder accepts a local project selected by the desktop
// picker for Crew. With no selection the current header decides.
func CarryOverInFolder(s Session, to, folder string) (CarryResult, error) {
	if !Reads(s.Agent) {
		return CarryResult{}, ErrNotRead
	}
	ok := false
	for _, c := range carries(s) {
		if c.Agent == to && c.Convert {
			ok = true
		}
	}
	if !ok {
		return CarryResult{}, fmt.Errorf("a %s session can't be carried over to %s", s.Agent, to)
	}
	// an OpenCode session's path is its database's and #<id>: the session's
	// own time stands for its file's
	key := carryKey{path: s.Path, to: to, mod: s.Last}
	var items []carryItem
	var err error
	if s.Agent == "kirocrew" {
		h, turns, readErr := kiroCrewCarryItems(s.Path, &key)
		if readErr != nil {
			return CarryResult{}, readErr
		}
		items = turns
		s.Cwd = h.LocalProject()
		if folder != "" {
			s.Cwd = folder
		}
		if !filepath.IsAbs(s.Cwd) || strings.ContainsAny(s.Cwd, "\x00\r\n") || !dirOK(s.Cwd) {
			return CarryResult{}, ErrCarryFolder
		}
		// The same transcript can be opened in different chosen projects.
		key.cwd = s.Cwd
		key.mod = time.Time{} // keyed by content, independent of the listing's time
	} else {
		// a row of an agent's live database (OpenCode's, Hermes's, Alma's) is
		// db#row: the database's mtimes move with every write to any session,
		// so the row's own last time keys the copy instead.
		file := s.Path
		if i := strings.IndexByte(file, '#'); i > 0 {
			file = ""
		}
		if file != "" {
			if st, serr := os.Stat(file); serr == nil {
				key.size, key.mod = st.Size(), st.ModTime()
			} else if s.Agent != "opencode" {
				return CarryResult{}, serr
			}
		}
	}
	// Codex's app-server adds a thread when it opens a rollout, but two
	// carries of one source can write different rollout ids. Only the
	// fork's fork-only sources (a Crew transcript or a session read
	// through its transcript) have no native index of their own to keep
	// in step, so those skip the shortcut; the agents whose writes the
	// catalog tracks keep it.
	carriedMu.Lock()
	defer carriedMu.Unlock()
	if to != "codex" || s.Agent == "kirocrew" || s.Agent == "opencode" {
		if r, found := carried[key]; found {
			if _, serr := os.Stat(storePath(r.Path)); serr == nil {
				return r, nil
			}
		}
	}
	if items == nil {
		items, _, err = carryOverSource(s)
		if err != nil {
			return CarryResult{}, err
		}
	}
	r, err := writeCarryItems(items, s.Cwd, s.Title, s.Agent, to)
	if err != nil {
		return CarryResult{}, err
	}
	if to != "codex" || s.Agent == "kirocrew" || s.Agent == "opencode" {
		carried[key] = r
	}
	return r, nil
}

// carryOverSource reads a source's words for a carry. Fork readers reach
// the conversation through its transcript (carryOverItems).
func carryOverSource(s Session) ([]carryItem, bool, error) {
	switch s.Agent {
	case "claude", "claude-desktop", "qoder", "qoder-cn":
		items, err := claudeCarryItems(s.Path)
		return items, false, err
	case "codex":
		items, err := codexCarryItems(s.Path)
		return items, false, err
	case "opencode":
		items, err := openCodeCarryItems(s)
		return items, false, err
	case "grok":
		items, err := grokCarryItems(s.Path)
		return items, false, err
	case "pi", "omp", "raft", "cindy":
		items, err := piCarryItems(s.Path)
		return items, false, err
	default:
		if HasTranscript(s.Agent) {
			return transcriptCarryItems(s)
		}
		return nil, false, fmt.Errorf("a %s session can't be read for a carry", s.Agent)
	}
}

// carryOverItems reads the source's words and writes a session of to.

func carryOverItems(s Session, to string) (CarryResult, error) {
	items, cut, err := carryOverSource(s)
	if err != nil {
		return CarryResult{}, err
	}
	r, err := writeCarryItems(items, s.Cwd, s.Title, s.Agent, to)
	if err != nil {
		return CarryResult{}, err
	}
	r.Truncated = cut
	if err := verifyCarry(r); err != nil {
		return CarryResult{}, err
	}
	return r, nil
}

func writeCarryItems(items []carryItem, cwd, title, from, to string) (CarryResult, error) {
	items = pairCarry(items)
	if !saysSomething(items) {
		return CarryResult{}, errors.New("nothing was said in the session")
	}
	title = FerryTitle(from, title)
	var r CarryResult
	var err error
	switch to {
	case "claude", "claude-desktop":
		app := ""
		if to == "claude-desktop" {
			// Desktop's Code tab ran it: the transcript says so, and the
			// listing counts it under Desktop, as Desktop's own sessions are.
			app = "claude-desktop"
		}
		r, err = writeClaudeCarry(cwd, title, items, time.Now(), app)
		if err == nil && to == "claude-desktop" {
			if _, werr := WriteDesktopProject(cwd, title, r.ID); werr != nil {
				err = werr
			} else if _, _, serr := EnsureDesktopSpace(cwd, filepath.Base(cwd)); serr != nil {
				// The Code record alone lists the session, not the project
				// in Desktop's Projects sidebar; a conversation carried
				// without its folder registered would stay out of sight.
				err = serr
			} else {
				// Desktop reads claude-code-sessions once, at start: the
				// record is there, the app lists it on its next start.
				r.Restart = true
			}
		}
	case "codex":
		r, err = writeCodexCarry(CodexDir(), cwd, title, items, time.Now())
	case "opencode":
		r, err = writeOpenCodeCarry(from, cwd, title, items, time.Now())
	case "grok":
		r, err = writeGrokCarry(GrokDir(), cwd, title, items, time.Now())
	case "pi":
		r, err = writePiCarry(cwd, title, items, time.Now())
	case "omp":
		r, err = writeOmpCarry(cwd, title, items, time.Now())
	case "gemini":
		r, err = writeGeminiCarry(cwd, title, items, time.Now())
	case "qwen":
		r, err = writeQwenCarry(cwd, title, items, time.Now())
	case "droid":
		r, err = writeDroidCarry(cwd, title, items, time.Now())
	case "cline":
		r, err = writeClineCarry(cwd, title, items, time.Now())
	default:
		return CarryResult{}, fmt.Errorf("a conversation can't be carried into %s", to)
	}
	if err != nil {
		return CarryResult{}, err
	}
	r.Command = resumeCommand("", to, r.ID, cwd, r.Path)
	return r, nil
}

// verifyCarry reads the session a carry wrote back through the reader the

func verifyCarry(r CarryResult) error {
	if r.Path == "" {
		return fmt.Errorf("the %s session it wrote has no file", r.Agent)
	}
	if r.Agent == "opencode" {
		// OpenCode's own importer made the session, and its reply named the
		// id this carry returns: the import already read it back. Its store
		// is not read here, as a test's or a store's own read may have no
		// database.
		return nil
	}
	// The reader is the check: a path alone can name a store's database and
	// an id, so the target's own reader decides whether the session is one
	// its app can show.
	tr, err := readSessionTranscript(Session{Agent: r.Agent, ID: r.ID, Path: r.Path}, false)
	if err != nil {
		return fmt.Errorf("the %s session it wrote could not be read back: %w", r.Agent, err)
	}
	if len(tr.Parts) == 0 {
		return fmt.Errorf("the %s session it wrote has nothing to read", r.Agent)
	}
	return nil
}

func CarryArchive(from string, parts []Part, cwd, title, to string) (CarryResult, error) {
	if strings.TrimSpace(cwd) == "" {
		return CarryResult{}, errors.New("the conversation has no folder to carry into")
	}
	if !agentThere(to) {
		return CarryResult{}, fmt.Errorf("%s isn't installed on this computer", to)
	}
	var items []carryItem
	call, n := "", 0
	for _, p := range parts {
		switch p.Kind {
		case "tool_use":
			n++
			call = fmt.Sprintf("a%d", n)
			items = append(items, carryItem{Kind: "call", Name: p.Name, Input: p.Text, ID: call})
		case "tool_result":
			items = append(items, carryItem{Kind: "result", Text: p.Text, ID: call})
		case "thinking":
			if strings.TrimSpace(p.Text) != "" {
				items = append(items, carryItem{Kind: "assistant", Text: p.Text})
			}
		case "", "text":
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			switch p.Role {
			case "user":
				items = append(items, carryItem{Kind: "user", Text: p.Text})
			case "assistant":
				items = append(items, carryItem{Kind: "assistant", Text: p.Text})
			}
		}
	}
	r, err := writeCarryItems(items, cwd, title, from, to)
	if err != nil {
		return CarryResult{}, err
	}
	if err := verifyCarry(r); err != nil {
		return CarryResult{}, err
	}
	return r, nil
}

// storePath is the file a session's path is in: an OpenCode session's is
// its database's.
// storePath is the file a session's path is in: an OpenCode session's is
// its database's.
func storePath(p string) string {
	if db, _, ok := strings.Cut(p, "#"); ok && fileExists(db) {
		return db
	}
	return p
}

func saysSomething(items []carryItem) bool {
	for _, it := range items {
		if it.Kind == "user" {
			return true
		}
	}
	return false
}

// pairCarry puts each result on its call, in the call's place.
func pairCarry(items []carryItem) []carryItem {
	at := map[string]int{}
	out := items[:0:0]
	for _, it := range items {
		switch it.Kind {
		case "call":
			if it.ID != "" {
				at[it.ID] = len(out)
			}
			out = append(out, it)
		case "result":
			if i, ok := at[it.ID]; ok && !out[i].Done {
				out[i].Result, out[i].IsError, out[i].Done = cutResult(it.Text), it.IsError, true
			}
		default:
			out = append(out, it)
		}
	}
	return out
}

func cutResult(s string) string {
	if len(s) <= carryResultMax {
		return s
	}
	cut := carryResultMax
	for cut > 0 && cut < len(s) && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + "\n[…]"
}

// note is a call the target has no tool for, as words the agent said.
func (it carryItem) note() string {
	var b strings.Builder
	b.WriteString("[" + it.Name + "]\n")
	if strings.TrimSpace(it.Input) != "" {
		b.WriteString(fence(it.Input))
	}
	if it.Done {
		if it.IsError {
			b.WriteString("\n[error]\n")
		} else {
			b.WriteString("\n[result]\n")
		}
		b.WriteString(fence(it.Result))
	}
	return b.String()
}

// fence is text in a code block no line of it closes.
func fence(s string) string {
	f := "```"
	for strings.Contains(s, f) {
		f += "`"
	}
	return f + "\n" + strings.TrimRight(s, "\n") + "\n" + f + "\n"
}

// ---- reading Claude Code

type ccCarryLine struct {
	Type        string `json:"type"`
	UUID        string `json:"uuid"`
	ParentUUID  string `json:"parentUuid"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	Timestamp   string `json:"timestamp"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type ccCarryBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
	Source    struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
	} `json:"source"`
}

// claudeCarryItems reads the branch a Claude Code session is on: each line
// names its parent, and the last thing said is where it stands. A
// compaction's boundary has no parent, so what came before it is left to
// the summary after it, as Claude Code does.
//
// Claude Code can name a parent it never wrote to the file: the line after
// an auto-compaction points at a compact boundary uuid this file does not
// hold (#broken-chain). Following the parents from the leaf then keeps
// only the tail after the break — tool results and replies, with nothing
// the user said — and the whole session failed to carry ("nothing was said
// in the session"). When the walk does not reach a root, or reaches one
// without a word from the user, read the file in the order it was written
// instead, as the transcript does.
func claudeCarryItems(path string) ([]carryItem, error) {
	type node struct {
		parent string
		line   []byte // a user's or the assistant's, else nil
	}
	nodes := map[string]node{}
	var all [][]byte
	inAll := map[string]bool{}
	leaf := ""
	err := eachLine(path, func(b []byte) {
		var l ccCarryLine
		if json.Unmarshal(b, &l) != nil || l.UUID == "" {
			return
		}
		n := node{parent: l.ParentUUID}
		if (l.Type == "user" || l.Type == "assistant") && !l.IsSidechain {
			n.line = append([]byte(nil), b...)
			leaf = l.UUID
			if !inAll[l.UUID] {
				inAll[l.UUID] = true
				all = append(all, n.line)
			}
		}
		nodes[l.UUID] = n
	})
	if err != nil {
		return nil, err
	}
	var chain [][]byte
	seen := map[string]bool{}
	id := leaf
	for ; id != "" && !seen[id]; id = nodes[id].parent {
		seen[id] = true
		if n := nodes[id]; n.line != nil {
			chain = append(chain, n.line)
		}
	}
	// id != "" here: the walk stopped at a parent the file lacks (or a
	// cycle), so the chain is not the whole conversation.
	broken := id != ""
	items := claudeItemsFrom(chain, true)
	if broken || !claudeSaysSomething(items) {
		if len(all) > 0 {
			if alt := claudeItemsFrom(all, false); claudeSaysSomething(alt) {
				return alt, nil
			}
		}
	}
	return items, nil
}

// claudeItemsFrom reads lines oldest first (reverse) or in file order.
func claudeItemsFrom(lines [][]byte, reverse bool) []carryItem {
	var items []carryItem
	for i := 0; i < len(lines); i++ {
		at := i
		if reverse {
			at = len(lines) - 1 - i
		}
		var l ccCarryLine
		if json.Unmarshal(lines[at], &l) != nil || l.IsMeta {
			continue
		}
		ts, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
		items = append(items, claudeLineItems(l, ts)...)
	}
	return items
}

// claudeSaysSomething is saysSomething for a Claude carry: the user wrote
// something, not only tool results and replies.
func claudeSaysSomething(items []carryItem) bool {
	for _, it := range items {
		if it.Kind == "user" && (strings.TrimSpace(it.Text) != "" || len(it.Images) > 0) {
			return true
		}
	}
	return false
}

func claudeLineItems(l ccCarryLine, at time.Time) []carryItem {
	var text string
	if json.Unmarshal(l.Message.Content, &text) == nil {
		if l.Type == "user" && claudeOwnWords(text) {
			return nil
		}
		return []carryItem{{Kind: l.Type, Text: text, Time: at}}
	}
	var blocks []ccCarryBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return nil
	}
	var items []carryItem
	user := carryItem{Kind: "user", Time: at}
	var words []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if l.Type == "user" {
				if !claudeOwnWords(b.Text) {
					words = append(words, b.Text)
				}
			} else if strings.TrimSpace(b.Text) != "" {
				items = append(items, carryItem{Kind: "assistant", Text: b.Text, Time: at})
			}
		case "image":
			if l.Type == "user" && b.Source.Type == "base64" && b.Source.Data != "" {
				user.Images = append(user.Images, "data:"+b.Source.MediaType+";base64,"+b.Source.Data)
			}
		case "tool_use":
			it := carryItem{Kind: "call", Name: b.Name, ID: b.ID, Input: pretty(b.Input), Time: at}
			if b.Name == "Bash" {
				var in struct {
					Command string `json:"command"`
				}
				if json.Unmarshal(b.Input, &in) == nil {
					it.Shell = in.Command
				}
			}
			items = append(items, it)
		case "tool_result":
			items = append(items, carryItem{Kind: "result", ID: b.ToolUseID, Text: resultText(b.Content), IsError: b.IsError, Time: at})
		}
		// thinking and redacted_thinking stay behind: see the top
	}
	if l.Type == "user" && (len(words) > 0 || len(user.Images) > 0) {
		user.Text = strings.Join(words, "\n\n")
		items = append([]carryItem{user}, items...)
	}
	return items
}

// claudeOwnWords is a user line Claude Code wrote itself: a slash
// command's name or its output, a reminder, the caveat over them.
func claudeOwnWords(text string) bool {
	t := strings.TrimSpace(text)
	for _, p := range []string{"<command-name>", "<command-message>", "<command-args>", "<local-command-", "<system-reminder>", "Caveat: The messages below were generated"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return t == ""
}

// ---- reading Codex

type cxCarryPayload struct {
	Type      string          `json:"type"`
	Role      string          `json:"role"`
	Name      string          `json:"name"`
	Arguments string          `json:"arguments"`
	Input     string          `json:"input"`
	CallID    string          `json:"call_id"`
	Output    json.RawMessage `json:"output"`
	Content   []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL string `json:"image_url"`
	} `json:"content"`
	Action struct {
		Command          []string `json:"command"`
		WorkingDirectory string   `json:"working_directory"`
	} `json:"action"`
	EncryptedContent   string            `json:"encrypted_content"`
	Message            string            `json:"message"`
	ReplacementHistory []json.RawMessage `json:"replacement_history"`
}

// codexCarryItems reads a Codex rollout's items in order. A compaction
// stands for what came before it: the history it kept, or the user's
// words before it and its summary, as Codex rebuilds it.
func codexCarryItems(path string) ([]carryItem, error) {
	parts, err := codexHistoryParts(path)
	if err != nil {
		return nil, err
	}
	var items []carryItem
	for _, part := range parts {
		if err := codexCarryItemsPart(part.file, part.to, &items); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// codexCarryItemsPart reads one rollout of a paginated Codex thread, up to
// the byte where its history ends, into items oldest first.
func codexCarryItemsPart(path string, to int64, items *[]carryItem) error {
	return eachLineTo(path, to, func(b []byte) {
		var l struct {
			Type      string          `json:"type"`
			Timestamp string          `json:"timestamp"`
			Payload   json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(b, &l) != nil {
			return
		}
		at, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
		switch l.Type {
		case "response_item":
			var p cxCarryPayload
			if json.Unmarshal(l.Payload, &p) == nil {
				*items = append(*items, codexItem(p, at)...)
			}
		case "compacted":
			var p cxCarryPayload
			if json.Unmarshal(l.Payload, &p) != nil {
				return
			}
			if p.ReplacementHistory != nil {
				*items = nil
				for _, raw := range p.ReplacementHistory {
					var q cxCarryPayload
					if json.Unmarshal(raw, &q) == nil {
						*items = append(*items, codexItem(q, at)...)
					}
				}
			} else if p.Message != "" {
				var kept []carryItem
				for _, it := range *items {
					if it.Kind == "user" {
						kept = append(kept, it)
					}
				}
				*items = append(kept, carryItem{Kind: "user", Text: codexsummary.Prefix + "\n" + p.Message, Time: at})
			}
		}
	})
}

func codexItem(p cxCarryPayload, at time.Time) []carryItem {
	switch p.Type {
	case "message":
		var words, images []string
		for _, c := range p.Content {
			switch c.Type {
			case "input_text", "output_text", "text":
				if !codexWrap(c.Text) {
					words = append(words, c.Text)
				}
			case "input_image":
				if strings.HasPrefix(c.ImageURL, "data:") {
					images = append(images, c.ImageURL)
				}
			}
		}
		text := strings.Join(words, "\n")
		switch p.Role {
		case "user":
			if codexOwnWords(text) && len(images) == 0 {
				return nil
			}
			if codexOwnWords(text) {
				text = ""
			}
			return []carryItem{{Kind: "user", Text: text, Images: images, Time: at}}
		case "assistant":
			if strings.TrimSpace(text) == "" {
				return nil
			}
			return []carryItem{{Kind: "assistant", Text: text, Time: at}}
		}
	case "function_call":
		it := carryItem{Kind: "call", Name: p.Name, ID: p.CallID, Input: pretty(json.RawMessage(p.Arguments)), Time: at}
		var a struct {
			Cmd     string          `json:"cmd"`
			Command json.RawMessage `json:"command"`
			Workdir string          `json:"workdir"`
		}
		if json.Unmarshal([]byte(p.Arguments), &a) == nil {
			switch p.Name {
			case "exec_command":
				it.Shell = a.Cmd
			case "shell", "container.exec":
				var argv []string
				if json.Unmarshal(a.Command, &argv) == nil {
					it.Shell = shellLine(argv)
				}
			case "shell_command":
				json.Unmarshal(a.Command, &it.Shell)
			}
			it.Workdir = a.Workdir
		}
		return []carryItem{it}
	case "custom_tool_call":
		return []carryItem{{Kind: "call", Name: p.Name, ID: p.CallID, Input: p.Input, Time: at}}
	case "local_shell_call":
		return []carryItem{{Kind: "call", Name: "shell", ID: p.CallID, Input: strings.Join(p.Action.Command, " "),
			Shell: shellLine(p.Action.Command), Workdir: p.Action.WorkingDirectory, Time: at}}
	case "function_call_output", "custom_tool_call_output":
		return []carryItem{{Kind: "result", ID: p.CallID, Text: codexOutput(p.Output), Time: at}}
	case "compaction", "compaction_summary":
		// agentferry's own summary is read; OpenAI's is encrypted for OpenAI only
		if msg, ours := codexsummary.Message(p.EncryptedContent); ours && msg != nil {
			c, _ := msg["content"].([]map[string]any)
			if len(c) > 0 {
				if t, _ := c[0]["text"].(string); t != "" {
					return []carryItem{{Kind: "user", Text: t, Time: at}}
				}
			}
		}
	}
	// reasoning stays behind: see the top
	return nil
}

// codexOwnWords is a user message Codex wrote itself: its context (the
// folder, AGENTS.md, a skill, a turn's interruption, a subagent's word),
// not the user's words. Codex heads each with a tag of its own; a prompt of
// the user's that starts with a tag of theirs (Pi's <file name=…> of a file
// they named, pasted HTML) is theirs.
func codexOwnWords(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" || strings.HasPrefix(t, "# AGENTS.md") {
		return true
	}
	tag, ok := strings.CutPrefix(t, "<")
	if !ok {
		return false
	}
	if i := strings.IndexAny(tag, "> \n"); i > 0 {
		tag = tag[:i]
	}
	return codexContextTags[tag]
}

// codexWrap is the text part Codex puts on each side of an image or audio
// clip the user attached: <image name=[Image #1]> and </image>.
func codexWrap(t string) bool {
	if t == "</image>" || t == "</audio>" {
		return true
	}
	return (strings.HasPrefix(t, "<image name=") || strings.HasPrefix(t, "<audio name=")) && strings.HasSuffix(t, ">") && !strings.Contains(t, "\n")
}

// codexContextTags are the tags Codex (0.172 and before) heads its own user
// messages with.
var codexContextTags = map[string]bool{
	"environment_context": true, "user_instructions": true, "skill": true,
	"user_shell_command": true, "turn_aborted": true, "subagent_notification": true,
	"agent_message_board_notification": true, "in-app-browser-context": true,
	"external_codex_apps_open_page": true,
}

// shellLine is a command's argv as the line a shell would run: the script
// of `bash -lc <script>`, else the words quoted.
func shellLine(argv []string) string {
	if len(argv) == 3 && (argv[1] == "-lc" || argv[1] == "-c") {
		return argv[2]
	}
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = a
		if a == "" || strings.ContainsAny(a, " \t\n'\"\\$`*?[]{}()<>|&;#~!") {
			q[i] = shellQuote(a)
		}
	}
	return strings.Join(q, " ")
}

// eachLine tells fn each line of a session file, a packed one unpacked.
func eachLine(path string, fn func([]byte)) error {
	f, err := openLines(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	for {
		b, err := r.ReadBytes('\n')
		if len(b) > 0 {
			fn(b)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// ---- writing

func carryStamp(at, now time.Time) string {
	if at.IsZero() {
		at = now
	}
	return at.UTC().Format("2006-01-02T15:04:05.000Z")
}

// writeNew writes a new file through a temp file renamed into place.
func writeNew(path string, lines [][]byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s is there already", path)
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	w := bufio.NewWriter(f)
	for _, l := range lines {
		w.Write(l)
		w.WriteByte('\n')
	}
	err = w.Flush()
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// jsonLine is v as one line of JSON, <, > and & as they are, as the
// agents write them.
func jsonLine(v any) []byte {
	b, _ := marshalPlain(v)
	return b
}

func marshalPlain(v any) ([]byte, error) {
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// agentVersion is the version the agent wrote its newest listed session
// with, which a file written for it says too ("" when none says).
func agentVersion(agent string) string {
	for _, s := range listSessions(0) {
		if s.Agent != agent || s.Path == "" || s.WSL != "" {
			continue
		}
		v := ""
		n := 0
		eachLine(s.Path, func(b []byte) {
			if v != "" || n > 40 {
				return
			}
			n++
			var l struct {
				Version string `json:"version"`
				Payload struct {
					CLIVersion string `json:"cli_version"`
				} `json:"payload"`
			}
			if json.Unmarshal(b, &l) == nil {
				v = l.Version
				if agent == "codex" {
					v = l.Payload.CLIVersion
				}
			}
		})
		if v != "" {
			return v
		}
	}
	return ""
}

// writeClaudeCarry writes items as a new Claude Code session of the folder
// cwd: <claude dir>/projects/<cwd as Claude names it>/<uuid>.jsonl, each
// line naming the one before it as its parent, its fields in Claude Code's
// order.
func writeClaudeCarry(cwd, title string, items []carryItem, now time.Time, app string) (CarryResult, error) {
	name, err := claudeProjectName(cwd)
	if err != nil {
		return CarryResult{}, err
	}
	entrypoint := "cli"
	if app != "" {
		entrypoint = app
	}
	id := uuid.NewString()
	path := filepath.Join(ClaudeDir(), "projects", name, id+".jsonl")
	version := agentVersion("claude")
	if version == "" {
		version = "2.0.0"
	}
	var lines [][]byte
	parent := ""
	msgID := "" // the assistant message lines are part of, while it goes on
	line := func(typ string, message ord, at time.Time, extra ...any) string {
		u := uuid.NewString()
		l := o("parentUuid", nilIfEmpty(parent), "isSidechain", false, "type", typ, "message", message)
		l = append(l, o(extra...)...)
		l = append(l, o("uuid", u, "timestamp", carryStamp(at, now), "userType", "external",
			"entrypoint", entrypoint, "cwd", cwd, "sessionId", id, "version", version)...)
		lines = append(lines, jsonLine(l))
		parent = u
		return u
	}
	assistant := func(block ord, stop string, at time.Time) string {
		if msgID == "" {
			msgID = "msg_" + randHex(12)
		}
		return line("assistant", o("id", msgID, "type", "message", "role", "assistant", "model", "<synthetic>",
			"content", []any{block}, "stop_reason", stop, "stop_sequence", nil,
			"usage", o("input_tokens", 0, "cache_creation_input_tokens", 0, "cache_read_input_tokens", 0, "output_tokens", 0)), at)
	}
	for _, it := range items {
		switch it.Kind {
		case "user":
			msgID = ""
			var content any = it.Text
			if len(it.Images) > 0 {
				var blocks []any
				if it.Text != "" {
					blocks = append(blocks, o("type", "text", "text", it.Text))
				}
				for _, img := range it.Images {
					if mt, data, ok := splitDataURL(img); ok {
						blocks = append(blocks, o("type", "image", "source", o("type", "base64", "media_type", mt, "data", data)))
					}
				}
				content = blocks
			}
			line("user", o("role", "user", "content", content), it.Time)
		case "assistant":
			assistant(o("type", "text", "text", it.Text), "end_turn", it.Time)
		case "call":
			if it.Shell == "" {
				assistant(o("type", "text", "text", it.note()), "end_turn", it.Time)
				continue
			}
			command := it.Shell
			if it.Workdir != "" && it.Workdir != cwd {
				command = "cd " + shellQuote(it.Workdir) + " && " + command
			}
			callID := "toolu_" + randHex(12)
			by := assistant(o("type", "tool_use", "id", callID, "name", "Bash", "input", o("command", command)), "tool_use", it.Time)
			msgID = ""
			out := it.Result
			if !it.Done {
				out = "[no output was recorded]"
			}
			line("user", o("role", "user", "content", []any{o("tool_use_id", callID, "type", "tool_result", "content", out, "is_error", it.IsError)}), it.Time,
				"toolUseResult", o("stdout", out, "stderr", "", "interrupted", false, "isImage", false),
				"sourceToolAssistantUUID", by)
		}
	}
	if strings.TrimSpace(title) != "" {
		lines = append(lines, jsonLine(o("type", "custom-title", "customTitle", title, "sessionId", id)))
	}
	if err := writeNew(path, lines); err != nil {
		return CarryResult{}, err
	}
	return CarryResult{Agent: "claude", ID: id, Path: path}, nil
}

// ord is a JSON object whose fields are written in the order given, as the
// agent's own files have them (some readers look for a line's type near
// its start).
type ord []kv

type kv struct {
	k string
	v any
}

// o is an ord of key, value pairs.
func o(pairs ...any) ord {
	out := make(ord, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, kv{pairs[i].(string), pairs[i+1]})
	}
	return out
}

func (m ord) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for i, f := range m {
		if i > 0 {
			b = append(b, ',')
		}
		k, _ := marshalPlain(f.k)
		v, err := marshalPlain(f.v)
		if err != nil {
			return nil, err
		}
		b = append(append(append(b, k...), ':'), v...)
	}
	return append(b, '}'), nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// splitDataURL is a data: URL's media type and base64 data.
func splitDataURL(u string) (string, string, bool) {
	rest, ok := strings.CutPrefix(u, "data:")
	if !ok {
		return "", "", false
	}
	head, data, ok := strings.Cut(rest, ",")
	mt, b64 := strings.CutSuffix(head, ";base64")
	if !ok || !b64 || mt == "" {
		return "", "", false
	}
	return mt, data, true
}

// writeCodexCarry writes items as a new Codex session of the folder cwd:
// <codex home>/sessions/YYYY/MM/DD/rollout-<local time>-<uuid v7>.jsonl.
// Its session_meta says what a rollout's must (the provider is the one
// Codex uses now, so its history lists it) and no base_instructions: Codex
// gives its own. Each user message and answer is written as Codex's own
// event too, which its TUI shows a resumed session's history from. The
// Codex app's own lists are filled in by CodexFerryThread, so the thread is
// listed before anyone opens it.
func writeCodexCarry(home, cwd, title string, items []carryItem, now time.Time) (CarryResult, error) {
	u, err := uuid.NewV7()
	if err != nil {
		return CarryResult{}, err
	}
	id := u.String()
	local := now.Local()
	path := filepath.Join(home, "sessions", local.Format("2006"), local.Format("01"), local.Format("02"),
		"rollout-"+local.Format("2006-01-02T15-04-05")+"-"+id+".jsonl")
	version := agentVersion("codex")
	if version == "" {
		version = "0.0.0"
	}
	stamp := carryStamp(now, now)
	lines := [][]byte{jsonLine(o("timestamp", stamp, "type", "session_meta", "payload", o(
		"session_id", id, "id", id, "timestamp", stamp, "cwd", cwd, "originator", "codex_cli_rs",
		"cli_version", version, "source", "cli", "model_provider", CodexProviderIn(home))))}
	add := func(at time.Time, typ string, payload ord) {
		lines = append(lines, jsonLine(o("timestamp", carryStamp(at, now), "type", typ, "payload", payload)))
	}
	say := func(at time.Time, text string) {
		add(at, "response_item", o("type", "message", "role", "assistant",
			"content", []any{o("type", "output_text", "text", text)}))
		add(at, "event_msg", o("type", "agent_message", "message", text))
	}
	firstUser := ""
	for _, it := range items {
		switch it.Kind {
		case "user":
			if firstUser == "" && strings.TrimSpace(it.Text) != "" {
				firstUser = it.Text
			}
			content := []any{}
			if it.Text != "" {
				content = append(content, o("type", "input_text", "text", it.Text))
			}
			images := []string{}
			for _, img := range it.Images {
				if _, _, ok := splitDataURL(img); ok {
					content = append(content, o("type", "input_image", "image_url", img))
					images = append(images, img)
				}
			}
			add(it.Time, "response_item", o("type", "message", "role", "user", "content", content))
			add(it.Time, "event_msg", o("type", "user_message", "message", it.Text,
				"images", images, "local_images", []any{}, "text_elements", []any{}))
		case "assistant":
			say(it.Time, it.Text)
		case "call":
			if it.Shell == "" {
				say(it.Time, it.note())
				continue
			}
			callID := "call_" + randHex(12)
			workdir := it.Workdir
			if workdir == "" {
				workdir = cwd
			}
			add(it.Time, "response_item", o("type", "function_call", "name", "exec_command",
				"arguments", string(jsonLine(o("cmd", it.Shell, "workdir", workdir))), "call_id", callID))
			out := it.Result
			if !it.Done {
				out = "[no output was recorded]"
			}
			add(it.Time, "response_item", o("type", "function_call_output", "call_id", callID, "output", out))
		}
	}
	if err := writeNew(path, lines); err != nil {
		return CarryResult{}, err
	}
	if err := appendCodexTitle(home, id, title, now); err != nil {
		_ = os.Remove(path)
		return CarryResult{}, err
	}
	// The Codex app lists conversations from its own catalog, and takes in
	// from its app-server only threads newer than its watermark: a carried
	// one would never appear there. Write its row, and put the rollout back
	// if that fails, so a ferry that cannot be seen fails instead.
	if err := AddCodexCarryToCatalog(home, id, title, firstUser, cwd, now); err != nil {
		_ = os.Remove(path)
		return CarryResult{}, err
	}
	native, err := CodexFerryThread(home, id, path, cwd, title, now)
	if err != nil {
		return CarryResult{}, err
	}
	return CarryResult{Agent: "codex", ID: id, Path: path, Native: &native}, nil
}

// appendCodexTitle adds one thread_name row. Codex shows that name instead
// of the first prompt. Existing rows are left as they are.
func appendCodexTitle(home, id, title string, now time.Time) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	path := filepath.Join(home, "session_index.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	return enc.Encode(map[string]any{"id": id, "thread_name": title, "updated_at": now.UTC().Format(time.RFC3339Nano)})
}

type geminiCarryMessage struct {
	ID        string       `json:"id"`
	Type      string       `json:"type"`
	Timestamp time.Time    `json:"timestamp"`
	Content   string       `json:"content,omitempty"`
	ToolCalls []geminiTool `json:"toolCalls,omitempty"`
}

// transcriptCarryItems reads a session through the same scanner the
// Sessions page uses, so any agent whose transcript can be shown can be
// a conversion source. Agents with their own carry reader keep that. cut
// says the scanner stopped before the session's end: the source was too
// long to read whole, and the target gets only what was read.
func transcriptCarryItems(s Session) (items []carryItem, cut bool, err error) {
	tr, err := TranscriptOf(s)
	if err != nil {
		return nil, false, err
	}
	return carryItemsFromTranscript(tr)
}

// carryItemsFromTranscript is a transcript as a carry: its parts, and
// whether the read stopped before the session's end.

// carryItemsFromTranscript is a transcript as a carry: its parts, and
// whether the read stopped before the session's end.
func carryItemsFromTranscript(tr Transcript) ([]carryItem, bool, error) {
	items := carryItemsFromParts(tr.Parts)
	if !saysSomething(items) {
		return nil, false, errors.New("nothing was said in the session")
	}
	return items, tr.Cut, nil
}

// carryItemsFromParts is parts as a carry: each tool call keeps its own id
// when the agent's file named one, and its result goes on that call. A
// result whose file names no id goes on the oldest call still waiting for
// one, in the order the calls were made, so parallel calls do not all take
// the last result. A call's Args is its whole input, where Text may be a
// display-sized version.

// carryItemsFromParts is parts as a carry: each tool call keeps its own id
// when the agent's file named one, and its result goes on that call. A
// result whose file names no id goes on the oldest call still waiting for
// one, in the order the calls were made, so parallel calls do not all take
// the last result. A call's Args is its whole input, where Text may be a
// display-sized version.
func carryItemsFromParts(parts []Part) []carryItem {
	var items []carryItem
	var waiting []string
	n := 0
	for _, p := range parts {
		switch p.Kind {
		case "tool_use":
			n++
			id := p.CallID
			if id == "" {
				id = fmt.Sprintf("t%d", n)
			}
			waiting = append(waiting, id)
			input := p.Args
			if input == "" {
				input = p.Text
			}
			items = append(items, carryItem{Kind: "call", Name: p.Name, Input: input, ID: id, Time: partTime(p.At)})
		case "tool_result":
			id := p.CallID
			if id == "" && len(waiting) > 0 {
				id = waiting[0]
			}
			if id == "" {
				continue
			}
			items = append(items, carryItem{Kind: "result", Text: p.Text, ID: id, Time: partTime(p.At)})
			if i := slices.Index(waiting, id); i >= 0 {
				waiting = slices.Delete(waiting, i, i+1)
			}
		case "thinking":
		case "", "text":
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			kind := "assistant"
			if p.Role == "user" {
				kind = "user"
			}
			items = append(items, carryItem{Kind: kind, Text: p.Text, Time: partTime(p.At)})
		}
	}
	return items
}

func partTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t, err = time.Parse(time.RFC3339, s)
	}
	if err != nil {
		return time.Time{}
	}
	return t
}

// writeGeminiCarry writes items as the JSONL chat Gemini CLI writes now:
// ~/.gemini/tmp/<project slug>/chats/session-<time>-<id>.jsonl. The slug is
// the one projects.json already gives this folder, otherwise the slug

// writeGeminiCarry writes items as the JSONL chat Gemini CLI writes now:
// ~/.gemini/tmp/<project slug>/chats/session-<time>-<id>.jsonl. The slug is
// the one projects.json already gives this folder, otherwise the slug
// Gemini would claim from the folder's name. An existing mapping is left
// as it was. The file carries projectHash, the SHA-256 of the absolute
// project root, and kind "main". Tool calls stay on the reply that made
// them. No API key is written.
func writeGeminiCarry(cwd, title string, items []carryItem, now time.Time) (CarryResult, error) {
	abs := geminiAbs(cwd)
	if abs == "" {
		return CarryResult{}, errors.New("the conversation has no folder to carry into")
	}
	slug, err := geminiProjectSlug(abs)
	if err != nil {
		return CarryResult{}, err
	}
	id := uuid.NewString()
	short := strings.ReplaceAll(id, "-", "")
	if len(short) > 8 {
		short = short[:8]
	}
	dir := filepath.Join(geminiTmpDir(), slug, "chats")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CarryResult{}, err
	}
	stamp := now.UTC().Format("2006-01-02T15-04")
	path := filepath.Join(dir, "session-"+stamp+"-"+short+".jsonl")
	for n := 1; fileExists(path); n++ {
		path = filepath.Join(dir, fmt.Sprintf("session-%s-%d-%s.jsonl", stamp, n, short))
	}
	msgs := geminiCarryMessages(items, now)
	last := now
	if n := len(msgs); n > 0 {
		last = msgs[n-1].Timestamp
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	meta := struct {
		Kind        string    `json:"kind"`
		SessionID   string    `json:"sessionId"`
		ProjectHash string    `json:"projectHash"`
		Start       time.Time `json:"startTime"`
		Last        time.Time `json:"lastUpdated"`
		Summary     string    `json:"summary,omitempty"`
	}{Kind: "main", SessionID: id, ProjectHash: geminiProjectHash(abs), Start: now, Last: last, Summary: strings.TrimSpace(title)}
	if err := enc.Encode(meta); err != nil {
		return CarryResult{}, err
	}
	for _, m := range msgs {
		if err := enc.Encode(m); err != nil {
			return CarryResult{}, err
		}
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return CarryResult{}, err
	}
	return CarryResult{Agent: "gemini", ID: id, Path: path}, nil
}

func geminiCarryMessages(items []carryItem, now time.Time) []geminiCarryMessage {
	var msgs []geminiCarryMessage
	lastGem := -1
	for i, it := range items {
		at := it.Time
		if at.IsZero() {
			at = now.Add(time.Duration(i) * time.Second)
		}
		switch it.Kind {
		case "user":
			msgs = append(msgs, geminiCarryMessage{ID: uuid.NewString(), Type: "user", Timestamp: at, Content: it.Text})
			lastGem = -1
		case "assistant":
			msgs = append(msgs, geminiCarryMessage{ID: uuid.NewString(), Type: "gemini", Timestamp: at, Content: it.Text})
			lastGem = len(msgs) - 1
		case "call":
			tool := geminiTool{Name: cmpOr(it.Name, "tool"), Args: geminiRaw(it.Input), Status: "success", Timestamp: at}
			if it.IsError {
				tool.Status = "error"
			}
			if it.Done {
				tool.Result = geminiRaw(it.Result)
			}
			if lastGem < 0 {
				msgs = append(msgs, geminiCarryMessage{ID: uuid.NewString(), Type: "gemini", Timestamp: at})
				lastGem = len(msgs) - 1
			}
			msgs[lastGem].ToolCalls = append(msgs[lastGem].ToolCalls, tool)
		}
	}
	return msgs
}

func geminiRaw(s string) json.RawMessage {
	if json.Valid([]byte(s)) && strings.TrimSpace(s) != "" {
		return json.RawMessage(s)
	}
	b, _ := json.Marshal(s)
	return b
}

// geminiProjectHash is Gemini CLI's getProjectHash: SHA-256 of the absolute
// project root, not lowercased.

// geminiProjectHash is Gemini CLI's getProjectHash: SHA-256 of the absolute
// project root, not lowercased.
func geminiProjectHash(abs string) string {
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:])
}

// geminiAbs is the project root Gemini would hash. A Windows drive path
// keeps its backslashes on every OS, so a carry of C:\work\app hashes the
// same string Gemini's path.resolve produces.

// geminiAbs is the project root Gemini would hash. A Windows drive path
// keeps its backslashes on every OS, so a carry of C:\work\app hashes the
// same string Gemini's path.resolve produces.
func geminiAbs(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	if geminiWinPath(cwd) {
		return geminiWinClean(cwd)
	}
	// A path that starts with / is absolute on macOS and Linux even when
	// this runs on Windows: a listing carried from another computer keeps
	// its folder as it was written, and Abs would put it on this drive.
	if strings.HasPrefix(cwd, "/") {
		return path.Clean(cwd)
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return filepath.Clean(cwd)
	}
	return filepath.Clean(abs)
}

func geminiWinPath(p string) bool {
	if len(p) < 3 || p[1] != ':' {
		return false
	}
	c := p[0]
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func geminiWinClean(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	for strings.Contains(p, `\\`) {
		p = strings.ReplaceAll(p, `\\`, `\`)
	}
	return strings.TrimRight(p, `\`)
}

func geminiSamePath(a, b string) bool {
	if a == b {
		return true
	}
	af, bf := geminiPathForms(a), geminiPathForms(b)
	for _, x := range af {
		for _, y := range bf {
			if x == y {
				return true
			}
			if geminiWinPath(x) && geminiWinPath(y) && strings.EqualFold(x, y) {
				return true
			}
		}
	}
	return false
}

func geminiPathForms(p string) []string {
	p = strings.TrimSpace(p)
	if p == "" {
		return nil
	}
	out := []string{p}
	add := func(s string) {
		for _, h := range out {
			if h == s {
				return
			}
		}
		out = append(out, s)
	}
	if geminiWinPath(p) {
		add(geminiWinClean(p))
		add(strings.ReplaceAll(geminiWinClean(p), `\`, "/"))
	}
	return out
}

// geminiProjectSlug is the directory under ~/.gemini/tmp Gemini uses for
// abs. A mapping already in projects.json is used and not rewritten.

// geminiProjectSlug is the directory under ~/.gemini/tmp Gemini uses for
// abs. A mapping already in projects.json is used and not rewritten.
func geminiProjectSlug(abs string) (string, error) {
	reg := filepath.Join(filepath.Dir(geminiTmpDir()), "projects.json")
	projects, root, raw, err := geminiReadProjects(reg)
	if err != nil {
		return "", err
	}
	if slug, ok := geminiMappedSlug(projects, abs); ok {
		// The mapping is the directory current Gemini lists. Leave that
		// folder alone apart from the new session file.
		return slug, nil
	}
	if slug, ok := geminiSlugFromMarkers(abs); ok {
		return slug, nil
	}
	// Older Gemini CLI keeps chats in tmp/<sha256(project root)>/chats and
	// may have no projects.json entry. A directory of that name is this
	// project's, so the carry goes there instead of a new slug that CLI
	// does not list.
	if slug, ok := geminiLegacyHashDir(abs); ok {
		return slug, nil
	}
	slug := geminiClaimSlug(projects, abs)
	if err := geminiWriteRootMarker(slug, geminiRegistryKey(abs)); err != nil {
		return "", err
	}
	if err := geminiAddProject(reg, root, raw, projects, geminiRegistryKey(abs), slug); err != nil {
		return "", err
	}
	return slug, nil
}

func geminiRegistryKey(abs string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(abs)
	}
	return abs
}

func geminiReadProjects(path string) (map[string]string, map[string]json.RawMessage, []byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, map[string]json.RawMessage{}, nil, nil
		}
		return nil, nil, nil, err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return map[string]string{}, map[string]json.RawMessage{}, b, nil
	}
	root := map[string]json.RawMessage{}
	if json.Unmarshal(b, &root) != nil {
		return nil, nil, b, errors.New("Gemini's projects.json could not be read, so it was left unchanged")
	}
	projects := map[string]string{}
	if raw := root["projects"]; len(raw) > 0 && string(raw) != "null" {
		if json.Unmarshal(raw, &projects) != nil {
			return nil, nil, b, errors.New("Gemini's projects.json could not be read, so it was left unchanged")
		}
	}
	return projects, root, b, nil
}

func geminiMappedSlug(projects map[string]string, abs string) (string, bool) {
	for k, v := range projects {
		if geminiSamePath(k, abs) && v != "" {
			return v, true
		}
	}
	return "", false
}

func geminiLegacyHashDir(abs string) (string, bool) {
	hash := geminiProjectHash(abs)
	st, err := os.Stat(filepath.Join(geminiTmpDir(), hash))
	if err != nil || !st.IsDir() {
		return "", false
	}
	if owner, ok := geminiMarkerOwner(hash); ok && !geminiSamePath(owner, abs) {
		return "", false
	}
	return hash, true
}

func geminiSlugFromMarkers(abs string) (string, bool) {
	tmp := geminiTmpDir()
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		owner, ok := geminiMarkerOwner(e.Name())
		if ok && geminiSamePath(owner, abs) {
			return e.Name(), true
		}
	}
	return "", false
}

func geminiMarkerOwner(slug string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(geminiTmpDir(), slug, ".project_root"))
	if err != nil {
		return "", false
	}
	s := strings.TrimSpace(string(b))
	return s, s != ""
}

func geminiClaimSlug(projects map[string]string, abs string) string {
	base := geminiSlugify(filepath.Base(abs))
	for n := 0; ; n++ {
		cand := base
		if n > 0 {
			cand = fmt.Sprintf("%s-%d", base, n)
		}
		if geminiSlugTaken(projects, cand, abs) {
			continue
		}
		if owner, ok := geminiMarkerOwner(cand); ok && !geminiSamePath(owner, abs) {
			continue
		}
		return cand
	}
}

func geminiSlugTaken(projects map[string]string, slug, abs string) bool {
	for k, v := range projects {
		if v == slug && !geminiSamePath(k, abs) {
			return true
		}
	}
	return false
}

func geminiSlugify(text string) string {
	text = strings.ToLower(text)
	var b strings.Builder
	dash := false
	for _, r := range text {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "project"
	}
	return s
}

func geminiWriteRootMarker(slug, path string) error {
	dir := filepath.Join(geminiTmpDir(), slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	marker := filepath.Join(dir, ".project_root")
	if b, err := os.ReadFile(marker); err == nil {
		if geminiSamePath(strings.TrimSpace(string(b)), path) {
			return nil
		}
		return nil
	}
	return os.WriteFile(marker, []byte(path), 0o644)
}

func geminiAddProject(path string, root map[string]json.RawMessage, raw []byte, projects map[string]string, key, slug string) error {
	if _, ok := geminiMappedSlug(projects, key); ok {
		return nil
	}
	if root == nil {
		root = map[string]json.RawMessage{}
	}
	projects[key] = slug
	pb, err := json.Marshal(projects)
	if err != nil {
		return err
	}
	root["projects"] = pb
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	if raw != nil && bytes.Equal(bytes.TrimSpace(raw), bytes.TrimSpace(out)) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// writeQwenCarry writes items as the JSONL Qwen Code keeps under
// ~/.qwen/projects/<sanitized cwd>/chats/<session id>.jsonl. The directory
// is the one sanitizeCwd derives, so a second carry of the same folder
// lands beside the first. Qwen's projects.json is not rewritten.

// writeQwenCarry writes items as the JSONL Qwen Code keeps under
// ~/.qwen/projects/<sanitized cwd>/chats/<session id>.jsonl. The directory
// is the one sanitizeCwd derives, so a second carry of the same folder
// lands beside the first. Qwen's projects.json is not rewritten.
func writeQwenCarry(cwd, title string, items []carryItem, now time.Time) (CarryResult, error) {
	abs := geminiAbs(cwd)
	if abs == "" {
		return CarryResult{}, errors.New("the conversation has no folder to carry into")
	}
	id := uuid.NewString()
	dir := filepath.Join(qwenHome(), "projects", qwenProjectID(abs), "chats")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CarryResult{}, err
	}
	path := filepath.Join(dir, id+".jsonl")
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	var parent any
	write := func(rec map[string]any) error {
		if rec == nil {
			return nil
		}
		if err := enc.Encode(rec); err != nil {
			return err
		}
		parent = rec["uuid"]
		return nil
	}
	for i, it := range items {
		at := it.Time
		if at.IsZero() {
			at = now.Add(time.Duration(i) * time.Second)
		}
		if err := write(qwenRecord(id, parent, abs, at, it)); err != nil {
			return CarryResult{}, err
		}
		if it.Kind == "call" && it.Done {
			if err := write(qwenRecord(id, parent, abs, at, carryItem{Kind: "result", Name: it.Name, Text: it.Result})); err != nil {
				return CarryResult{}, err
			}
		}
	}
	if strings.TrimSpace(title) != "" {
		rec := qwenRecord(id, parent, abs, now, carryItem{})
		if rec == nil {
			rec = map[string]any{
				"uuid": uuid.NewString(), "parentUuid": parent, "sessionId": id,
				"timestamp": now.UTC().Format(time.RFC3339Nano), "cwd": abs, "version": "0.0.0",
			}
		}
		rec["type"] = "system"
		rec["subtype"] = "custom_title"
		rec["systemPayload"] = map[string]any{"customTitle": title, "titleSource": "manual"}
		delete(rec, "message")
		if err := enc.Encode(rec); err != nil {
			return CarryResult{}, err
		}
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return CarryResult{}, err
	}
	return CarryResult{Agent: "qwen", ID: id, Path: path}, nil
}

func qwenRecord(session string, parent any, cwd string, at time.Time, it carryItem) map[string]any {
	base := func(typ string) map[string]any {
		return map[string]any{
			"uuid": uuid.NewString(), "parentUuid": parent, "sessionId": session,
			"timestamp": at.UTC().Format(time.RFC3339Nano), "type": typ,
			"cwd": cwd, "version": "0.0.0",
		}
	}
	switch it.Kind {
	case "user":
		rec := base("user")
		rec["message"] = map[string]any{"role": "user", "parts": []any{map[string]any{"text": it.Text}}}
		return rec
	case "assistant":
		rec := base("assistant")
		rec["message"] = map[string]any{"role": "model", "parts": []any{map[string]any{"text": it.Text}}}
		return rec
	case "call":
		args := any(map[string]any{})
		if json.Valid([]byte(it.Input)) && strings.TrimSpace(it.Input) != "" {
			args = json.RawMessage(it.Input)
		} else if it.Input != "" {
			args = map[string]any{"input": it.Input}
		}
		rec := base("assistant")
		rec["message"] = map[string]any{"role": "model", "parts": []any{map[string]any{
			"functionCall": map[string]any{"name": cmpOr(it.Name, "tool"), "args": args},
		}}}
		return rec
	case "result":
		rec := base("tool_result")
		rec["message"] = map[string]any{"role": "user", "parts": []any{map[string]any{
			"functionResponse": map[string]any{"name": cmpOr(it.Name, "tool"), "response": map[string]any{"output": it.Text}},
		}}}
		return rec
	default:
		return nil
	}
}

// writeDroidCarry writes a new Droid session file. Droid resumes
// sessions/<project>/<id>.jsonl, and the project folder is the same slug

// writeDroidCarry writes a new Droid session file. Droid resumes
// sessions/<project>/<id>.jsonl, and the project folder is the same slug
// Claude Code uses for the working directory. The new file is the only
// one touched.
func writeDroidCarry(cwd, title string, items []carryItem, now time.Time) (CarryResult, error) {
	abs := geminiAbs(cwd)
	if abs == "" {
		return CarryResult{}, errors.New("the conversation has no folder to carry into")
	}
	name, err := claudeProjectName(abs)
	if err != nil {
		return CarryResult{}, err
	}
	id := uuid.NewString()
	dir := filepath.Join(FactoryDir(), "sessions", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CarryResult{}, err
	}
	path := filepath.Join(dir, id+".jsonl")
	if strings.TrimSpace(title) == "" {
		title = "carried conversation"
		for _, it := range items {
			if it.Kind == "user" && strings.TrimSpace(it.Text) != "" {
				title = titleOf(it.Text)
				break
			}
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(map[string]any{"type": "session_start", "id": id, "title": title, "version": 2, "cwd": abs}); err != nil {
		return CarryResult{}, err
	}
	if err := encodeAnthropicCarry(&buf, items, now, true); err != nil {
		return CarryResult{}, err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return CarryResult{}, err
	}
	return CarryResult{Agent: "droid", ID: id, Path: path}, nil
}

// writeClineCarry writes a new Cline session: <id>/<id>.json and
// <id>/<id>.messages.json, the two files cline --id reads. No other
// session folder is changed.

// writeClineCarry writes a new Cline session: <id>/<id>.json and
// <id>/<id>.messages.json, the two files cline --id reads. No other
// session folder is changed.
func writeClineCarry(cwd, title string, items []carryItem, now time.Time) (CarryResult, error) {
	abs := geminiAbs(cwd)
	if abs == "" {
		return CarryResult{}, errors.New("the conversation has no folder to carry into")
	}
	id := uuid.NewString()
	dir := filepath.Join(ClineSessionDir(), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CarryResult{}, err
	}
	prompt := ""
	for _, it := range items {
		if it.Kind == "user" && strings.TrimSpace(it.Text) != "" {
			prompt = it.Text
			break
		}
	}
	if strings.TrimSpace(title) == "" {
		title = titleOf(prompt)
	}
	manifest := map[string]any{
		"session_id": id,
		"started_at": now.UTC().Format(time.RFC3339Nano),
		"cwd":        abs,
		"prompt":     prompt,
		"metadata":   map[string]any{"title": title},
	}
	b, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return CarryResult{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, id+".json"), append(b, '\n'), 0o644); err != nil {
		return CarryResult{}, err
	}
	var msgs []map[string]any
	for i, it := range items {
		at := it.Time
		if at.IsZero() {
			at = now.Add(time.Duration(i) * time.Second)
		}
		if msg := anthropicCarryMessage(it, at); msg != nil {
			msgs = append(msgs, msg)
		}
		if it.Kind == "call" && it.Done {
			msgs = append(msgs, anthropicCarryMessage(carryItem{Kind: "result", ID: it.ID, Text: it.Result}, at))
		}
	}
	body, err := json.Marshal(map[string]any{"messages": msgs})
	if err != nil {
		return CarryResult{}, err
	}
	path := filepath.Join(dir, id+".messages.json")
	if err := os.WriteFile(path, append(body, '\n'), 0o644); err != nil {
		return CarryResult{}, err
	}
	return CarryResult{Agent: "cline", ID: id, Path: path}, nil
}

func encodeAnthropicCarry(buf *bytes.Buffer, items []carryItem, now time.Time, wrap bool) error {
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	for i, it := range items {
		at := it.Time
		if at.IsZero() {
			at = now.Add(time.Duration(i) * time.Second)
		}
		write := func(msg map[string]any) error {
			if msg == nil {
				return nil
			}
			if !wrap {
				return enc.Encode(msg)
			}
			return enc.Encode(map[string]any{
				"type": "message", "id": uuid.NewString(),
				"timestamp": at.UTC().Format(time.RFC3339Nano),
				"message":   msg,
			})
		}
		if err := write(anthropicCarryMessage(it, at)); err != nil {
			return err
		}
		if it.Kind == "call" && it.Done {
			if err := write(anthropicCarryMessage(carryItem{Kind: "result", ID: it.ID, Text: it.Result}, at)); err != nil {
				return err
			}
		}
	}
	return nil
}

func anthropicCarryMessage(it carryItem, at time.Time) map[string]any {
	switch it.Kind {
	case "user":
		return map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": it.Text}}, "ts": at.UnixMilli()}
	case "assistant":
		return map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": it.Text}}, "ts": at.UnixMilli()}
	case "call":
		input := any(map[string]any{})
		if json.Valid([]byte(it.Input)) && strings.TrimSpace(it.Input) != "" {
			input = json.RawMessage(it.Input)
		} else if it.Input != "" {
			input = map[string]any{"input": it.Input}
		}
		return map[string]any{"role": "assistant", "content": []any{map[string]any{
			"type": "tool_use", "id": cmpOr(it.ID, uuid.NewString()), "name": cmpOr(it.Name, "tool"), "input": input,
		}}, "ts": at.UnixMilli()}
	case "result":
		return map[string]any{"role": "user", "content": []any{map[string]any{
			"type": "tool_result", "tool_use_id": it.ID, "content": it.Text,
		}}, "ts": at.UnixMilli()}
	default:
		return nil
	}
}

func titleOf(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "carried conversation"
	}
	if t := title(s); t != "" {
		return t
	}
	return s
}

// writeClaudeCarry writes items as a new Claude Code session of the folder
// cwd: <claude dir>/projects/<cwd as Claude names it>/<uuid>.jsonl, each
// line naming the one before it as its parent, its fields in Claude Code's
// order.
// writeClaudeCarry writes the conversation as Claude Code's jsonl in cwd.
// app is the entrypoint the lines record: "" for Claude Code's own "cli",
// "claude-desktop" for a conversation carried into Claude Desktop's Code
// tab, whose listing attributes the session to the app that ran it.
