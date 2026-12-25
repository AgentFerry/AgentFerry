// Package projectfork gives a project — a folder an agent worked in — to
// another agent, as the Projects page's switch: the source agent's project
// instructions, skills, subagents and MCP servers are read from the files
// it keeps in the folder and written into the files the target agent reads
// there, and the newest conversation may be carried over as a new session
// of the target's (sessions.CarryOver).
//
// A switch is a fork, not a move: the source agent's files are only read,
// and the target's own files keep everything that was in them — the
// instructions are appended as a block agentferry marks, servers are added
// under their names only when the target has none by that name, and skills
// and subagents are copied only into an empty place. The target folder is
// the same folder by default (the plan's F-046), so both agents work in one
// checkout.
//
// Nothing is written before the plan was shown. Apply copies every target
// file it changes into .agentferry/backup/<id>/ and records the switch in
// .agentferry/forks/<id>.json, so Undo puts the project back as it was:
// files restored, copied skills and subagents taken away, and the carried
// conversation's file removed. What can't be carried — Codex's TOML MCP
// servers, Claude Code's hooks, a target agent's file agentferry doesn't
// know — is listed as unsupported in the plan, never silently dropped.
package projectfork

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tidwall/jsonc"

	"github.com/agentferry/agentferry/engine/internal/library"
	"github.com/agentferry/agentferry/engine/internal/sessions"
)

// Item actions a plan shows.
const (
	Add         = "add"         // the target gets this
	Change      = "change"      // the target's file gets a block or a server
	Skip        = "skip"        // nothing to do, and why
	Unsupported = "unsupported" // agentferry can't carry this yet
)

// Item kinds a plan shows.
const (
	Instructions = "instructions"
	Skills       = "skills"
	MCP          = "mcp"
	Subagents    = "subagents"
	Hooks        = "hooks"
	Settings     = "settings"
	Ignore       = "ignore"
	Conversation = "session"
)

// Item is one thing a switch carries, or can't.
type Item struct {
	Kind   string `json:"kind"`
	Action string `json:"action"`
	// Name is the skill's, subagent's or server's name; "" for a file.
	Name string `json:"name,omitempty"`
	// Source and Target are the paths, relative to the project folder, the
	// item is read from and written to; Target is "" when it isn't.
	Source string `json:"source,omitempty"`
	Target string `json:"target,omitempty"`
	// Note is why a skip or an unsupported item is one, in the plan's words.
	Note string `json:"note,omitempty"`
}

// Relay is a conversation a switch may carry over: the newest one of the
// source agent's in the folder that can become a session of the target's.
type Relay struct {
	Agent string    `json:"agent"`
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Last  time.Time `json:"last"`
}

// Request is a switch's two agents and folder, and the conversation to
// carry, when the caller found one.
type Request struct {
	Dir   string `json:"dir"`
	From  string `json:"from"`
	To    string `json:"to"`
	Relay *Relay `json:"relay,omitempty"`
	Carry bool   `json:"carry,omitempty"`
	// Full copies every session of this project into the target. Left off,
	// the delivery is the seed, a handoff of recent titles, and a read-only
	// recall note. The source sessions stay where they are either way.
	Full bool `json:"full,omitempty"`
	// Project is a project-level ferry. It copies every session the target
	// can import and is done only when that agent's own project list shows
	// the folder. A fork leaves this off.
	Project bool `json:"project,omitempty"`
	// Home is the target agent's configuration home. When it is set and the
	// target has a project list agentferry can write, the folder is added
	// there and that list is read back.
	Home string `json:"home,omitempty"`
	// Sessions are this project's conversations, newest first. A ferry
	// counts every one. Full writes them; the default leaves them in the source.
	Sessions []FerrySession `json:"sessions,omitempty"`
	// Incremental writes only when this project's session summary changed
	// since the last ferry to the same target. Bidirectional records that
	// either side may be the source. Leave stops that without deleting
	// what was already written. Other is the target side's own sessions,
	// used to see a conflict.
	Incremental   bool `json:"incremental,omitempty"`
	Bidirectional bool `json:"bidirectional,omitempty"`
	Leave         bool `json:"leave,omitempty"`
	// Retry runs one ferry step again. The other steps stay as they were.
	Retry string         `json:"retry,omitempty"`
	Other []FerrySession `json:"other,omitempty"`
	// Mode is where the target's files go. share (the default) writes into
	// the same folder. copy duplicates the folder beside it and writes
	// there. unbound makes an empty folder that holds only what is ferried.
	// The source folder is never removed.
	Mode string `json:"mode,omitempty"`
	// Seed is the project memory a switch makes in the source agent's
	// instructions file when the project has none: its name, its folder and
	// the recent work there. It is then carried to the target like any
	// project's own instructions.
	Seed string `json:"seed,omitempty"`
}

// FerrySession is one conversation that belongs to the project being ferried.
type FerrySession struct {
	Agent string    `json:"agent"`
	ID    string    `json:"id"`
	Title string    `json:"title"`
	At    time.Time `json:"at,omitzero"`
	// Rev is a fingerprint of the conversation body. A title change with
	// the same Rev is metadata. A Rev change on both sides is a fork.
	Rev string `json:"rev,omitempty"`
	// Messages and LastID are the other two parts of the summary an
	// incremental ferry exchanges: the message count and an id for the last
	// message (F-304).
	Messages int    `json:"messages,omitempty"`
	LastID   string `json:"lastId,omitempty"`
}

// ForkInfo names a switch recorded in a folder, for the plan and the
// response.
type ForkInfo struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	From string    `json:"from"`
	To   string    `json:"to"`
	// Native is what the last independent read of the target agent's own
	// lists said: confirmed, partial or none. The project row's badge
	// shows it so a ferry that only wrote files is not called a success.
	Native string `json:"native,omitempty"`
	// Sessions is how many conversations that ferry carried.
	Sessions int `json:"sessions,omitempty"`
	// Failed is how many source conversations that ferry could not write.
	Failed int `json:"failed,omitempty"`
}

// FerryStats is what a project ferry would carry, before anything is
// written: how many conversations the source agent has in this folder, how
// many the target can take, their total size and the time they span.
type FerryStats struct {
	Sessions   int       `json:"sessions"`
	Importable int       `json:"importable"`
	Bytes      int64     `json:"bytes,omitempty"`
	First      time.Time `json:"first,omitzero"`
	Last       time.Time `json:"last,omitzero"`
}

// Reconcile is a ferry counted back from the target: what was written and
// how many the target's own store lists in this folder now. A difference
// from the source is named, never rounded away.
type Reconcile struct {
	Source     int      `json:"source"`
	Importable int      `json:"importable"`
	Target     int      `json:"target"`
	Missing    []string `json:"missing,omitempty"`
	Ok         bool     `json:"ok"`
	Note       string   `json:"note,omitempty"`
}

// Result is a switch's plan: everything it would do, and the last switch
// recorded in the folder, which Undo puts back.
type Result struct {
	Dir   string `json:"dir"`
	From  string `json:"from"`
	To    string `json:"to"`
	Items []Item `json:"items"`
	// Relay is the conversation the switch would carry, when one was found.
	Relay *Relay `json:"relay,omitempty"`
	// Undo is the folder's newest recorded switch, if any.
	Undo *ForkInfo `json:"undo,omitempty"`
	// Stats is the project's conversations as a prepage counts them, set by
	// the caller that has the listing (gui).
	Stats *FerryStats `json:"stats,omitempty"`
}

// Session is a conversation carried over, as the caller's writers say it.
// Original is the source session's own time. Imported is when this ferry
// wrote the copy. The words inside the file keep the source times.
type Session struct {
	Agent string `json:"agent"`
	ID    string `json:"id"`
	// Source is the conversation this one was carried from.
	Source   string    `json:"source,omitempty"`
	Path     string    `json:"path"`
	Command  string    `json:"command"`
	Original time.Time `json:"original,omitzero"`
	Imported time.Time `json:"imported,omitzero"`
	// OriginLinkID, OriginSessionID and WrittenBy tag a conversation this
	// program wrote, so a later scan knows it came from a ferry and never
	// ferries it back as new (F-307).
	OriginLinkID    string `json:"originLinkId,omitempty"`
	OriginSessionID string `json:"originSessionId,omitempty"`
	WrittenBy       string `json:"writtenBy,omitempty"`
	// SourceAgent, SourceProject and BatchID are the lineage a carried
	// conversation records so a project page can filter by ferry batch
	// (F-280).
	SourceAgent   string `json:"sourceAgent,omitempty"`
	SourceProject string `json:"sourceProject,omitempty"`
	BatchID       string `json:"batchId,omitempty"`
	// Native are the target's own list rows this conversation was put in.
	// Only Codex's app has them; Undo takes exactly these rows out.
	Native []sessions.CodexCatalogRow `json:"native,omitempty"`
}

// Applied is a switch made: its plan's items as done, and what it recorded.
type Applied struct {
	Result
	Fork     ForkInfo  `json:"fork"`
	Session  *Session  `json:"session,omitempty"`
	Sessions []Session `json:"sessions,omitempty"`
	Tally    Tally     `json:"tally"`
	Steps    []Step    `json:"steps,omitempty"`
	Official *Official `json:"official,omitempty"`
	// Delivery is "L1+L2+L4" unless Full was set, which is "full".
	// A project-level ferry is "project".
	Delivery string `json:"delivery,omitempty"`
	// Project is set when this was a project-level ferry. The page stays
	// on the target project instead of opening one conversation.
	Project bool `json:"project,omitempty"`
	// Restart says the target's desktop app reads its project and session
	// lists only as it starts, so what was written shows there once the
	// app is quit and opened again. Claude Desktop is one.
	Restart bool `json:"restart,omitempty"`
	// Reconcile is the source count checked against the target's own
	// sessions in this folder after the ferry (F-281).
	Reconcile *Reconcile `json:"reconcile,omitempty"`
}

// Plan reads the folder and says what a switch to another agent would do.
// It writes nothing.
func Plan(r Request) (Result, error) {
	if err := check(r.Dir, r.From, r.To); err != nil {
		return Result{}, err
	}
	out := Result{Dir: r.Dir, From: r.From, To: r.To, Items: []Item{}}
	out.Items = append(out.Items, instructionsPlan(r)...)
	out.Items = append(out.Items, skillsPlan(r.Dir, r.From, r.To)...)
	out.Items = append(out.Items, subagentsPlan(r.Dir, r.From, r.To)...)
	out.Items = append(out.Items, mcpPlan(r.Dir, r.From, r.To)...)
	out.Items = append(out.Items, settingsPlan(r.Dir, r.From, r.To)...)
	out.Items = append(out.Items, ignorePlan(r.Dir, r.From, r.To)...)
	out.Items = append(out.Items, hooksPlan(r.Dir, r.From, r.To)...)
	out.Items = append(out.Items, otherAgentsHere(r)...)
	if r.Relay != nil {
		out.Relay = r.Relay
		out.Items = append(out.Items, Item{Kind: Conversation, Action: Add, Name: r.Relay.Title, Note: "a new conversation of the target agent's, from this one"})
	}
	if cap := ProjectFerry(r.To, HasOfficialList(r.To)); cap.Project {
		out.Items = append(out.Items, Item{Kind: "project", Action: Add, Note: "the target agent's own project list is updated and read back"})
	} else {
		out.Items = append(out.Items, Item{Kind: "project", Action: Unsupported, Note: cap.Why})
	}
	if u, err := latest(r.Dir); err == nil && u != nil {
		out.Undo = u
	}
	return out, nil
}

func check(dir, from, to string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("no project folder")
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s isn't a folder", dir)
	}
	if from == "" || to == "" {
		return errors.New("both agents are needed")
	}
	if from == to {
		return errors.New("the project is already this agent's")
	}
	return nil
}

// ---- the plan -------------------------------------------------------------

func instructionsPlan(r Request) []Item {
	dir, from, to := r.Dir, r.From, r.To
	srcNames := library.ProjectInstrNames(from)
	srcRel, text, ok := sourceInstr(dir, from)
	seed := strings.TrimSpace(r.Seed) != "" && !ok
	if !ok && seed {
		// the project has no instructions file: the seed becomes one, so
		// there is something for the target to read (and the source gets a
		// project memory of its own)
		if len(srcNames) == 0 {
			return []Item{{Kind: Instructions, Action: Unsupported, Note: "agentferry knows of no project instructions file this agent reads"}}
		}
		srcRel, text = srcNames[0], r.Seed
	} else if !ok || strings.TrimSpace(text) == "" {
		return nil
	}
	names := library.ProjectInstrNames(to)
	if len(names) == 0 {
		return []Item{{Kind: Instructions, Action: Unsupported, Source: srcRel, Note: "agentferry knows of no project instructions file this agent reads"}}
	}
	var out []Item
	if seed {
		out = append(out, Item{Kind: Instructions, Action: Add, Target: srcRel, Note: "the project has no instructions file: a memory seed is made here"})
	}
	if sameRel(srcRel, names) {
		if !seed {
			return []Item{{Kind: Instructions, Action: Skip, Source: srcRel, Target: srcRel, Note: "both agents read this file"}}
		}
		return out
	}
	target := library.ProjectInstrShown(dir, to)
	tfi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(target)))
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return append(out, Item{Kind: Instructions, Action: Unsupported, Source: srcRel, Target: target, Note: err.Error()})
	case err == nil && tfi.IsDir():
		return append(out, Item{Kind: Instructions, Action: Unsupported, Source: srcRel, Target: target, Note: "the target path is a folder"})
	}
	if hasSwitchBlock(dir, target) {
		if !seed {
			return []Item{{Kind: Instructions, Action: Skip, Source: srcRel, Target: target, Note: "it already holds an agentferry switch block"}}
		}
		return out
	}
	action := Add
	if err == nil {
		action = Change
	}
	note := "appended in an agentferry block; the file's own text is kept"
	if seed {
		note = "the project memory seed is appended here"
	}
	return append(out, Item{Kind: Instructions, Action: action, Source: srcRel, Target: target, Note: note})
}

// sourceInstr is the project instructions file agent reads here.
func sourceInstr(dir, agent string) (rel, text string, ok bool) {
	rel = library.ProjectInstrShown(dir, agent)
	if rel == "" {
		return "", "", false
	}
	p := filepath.Join(dir, filepath.FromSlash(rel))
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return "", "", false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", "", false
	}
	return rel, string(b), true
}

func sameRel(rel string, names []string) bool {
	src := pathClean(rel)
	for _, n := range names {
		if pathClean(n) == src {
			return true
		}
	}
	return false
}

func pathClean(rel string) string {
	return filepath.Clean(filepath.FromSlash(rel))
}

func skillsPlan(dir, from, to string) []Item {
	srcDir := library.ProjectSkillsDir(from)
	// An agent with no project skills folder has none to give: the project
	// root is not one (Claude Desktop reads skills user-wide only).
	if srcDir == "" {
		return nil
	}
	dstDir := library.ProjectSkillsDir(to)
	entries := entriesIn(filepath.Join(dir, filepath.FromSlash(srcDir)), true)
	if len(entries) == 0 {
		return nil
	}
	if dstDir == "" {
		return []Item{{Kind: Skills, Action: Unsupported, Source: srcDir, Note: "agentferry knows of no project skills folder this agent reads"}}
	}
	items := make([]Item, 0, len(entries))
	for _, name := range entries {
		rel := pathJoin(dstDir, name)
		action, note := Skip, "already there"
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); errors.Is(err, fs.ErrNotExist) {
			action, note = Add, ""
		}
		items = append(items, Item{Kind: Skills, Action: action, Name: name, Source: pathJoin(srcDir, name), Target: rel, Note: note})
	}
	return items
}

func subagentsPlan(dir, from, to string) []Item {
	srcDir := library.ProjectSubagentsDir(from)
	// As in skillsPlan: no project subagents folder means nothing to copy,
	// not every file at the project root.
	if srcDir == "" {
		return nil
	}
	dstDir := library.ProjectSubagentsDir(to)
	entries := entriesIn(filepath.Join(dir, filepath.FromSlash(srcDir)), false)
	if len(entries) == 0 {
		return nil
	}
	if dstDir == "" {
		return []Item{{Kind: Subagents, Action: Unsupported, Source: srcDir, Note: "agentferry knows of no project subagents folder this agent reads"}}
	}
	items := make([]Item, 0, len(entries))
	for _, name := range entries {
		rel := pathJoin(dstDir, name)
		action, note := Skip, "already there"
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); errors.Is(err, fs.ErrNotExist) {
			action, note = Add, ""
		}
		items = append(items, Item{Kind: Subagents, Action: action, Name: name, Source: pathJoin(srcDir, name), Target: rel, Note: note})
	}
	return items
}

func hooksPlan(dir, from, to string) []Item {
	src := library.ProjectHooksFile(from)
	if src == "" {
		return nil
	}
	p := filepath.Join(dir, filepath.FromSlash(src))
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() || fi.Size() == 0 {
		return nil
	}
	dst := library.ProjectHooksFile(to)
	if dst == "" {
		return []Item{{Kind: Hooks, Action: Unsupported, Source: src, Note: "agentferry knows of no project hooks file this agent reads"}}
	}
	if dst == src {
		return []Item{{Kind: Hooks, Action: Skip, Source: src, Target: dst, Note: "both agents read this file"}}
	}
	return []Item{{Kind: Hooks, Action: Unsupported, Source: src, Target: dst, Note: "hook commands stay in the source file; the target's hook file has a different shape, so they are not copied"}}
}

// projectSettingsFiles are the project files an agent may keep its model and
// provider choice in. They are read to say a switch won't carry that choice;
// a file with none of the keys modelSettingsKeys names is left out of the
// plan, as it holds something else (permissions, plugins) a switch doesn't
// touch either.
var projectSettingsFiles = map[string][]string{
	"claude":   {".claude/settings.json", ".claude/settings.local.json"},
	"codex":    {".codex/config.toml"},
	"gemini":   {".gemini/settings.json"},
	"qwen":     {".qwen/settings.json"},
	"qoder":    {".qoder/settings.json"},
	"qoder-cn": {".qoder/settings.json"},
	"opencode": {"opencode.json", "opencode.jsonc", ".opencode/opencode.json"},
}

var modelSettingsKeys = []string{"model", "provider", "providers", "model_provider", "modelprovider"}

func settingsPlan(dir, from, to string) []Item {
	var out []Item
	model, src := "", ""
	for _, rel := range projectSettingsFiles[from] {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		b, err := os.ReadFile(p)
		if err != nil || !hasModelSetting(rel, b) {
			continue
		}
		if model == "" {
			if m := plainModel(rel, b); m != "" {
				model, src = m, rel
			}
		}
		out = append(out, Item{Kind: Settings, Action: Unsupported, Source: rel, Note: "API keys and tokens in this file are not copied"})
	}
	if model == "" {
		return out
	}
	dsts := projectSettingsFiles[to]
	if len(dsts) == 0 {
		return append(out, Item{Kind: Settings, Action: Unsupported, Source: src, Name: model, Note: "this agent has no project file with a model field"})
	}
	dst := dsts[0]
	for _, rel := range dsts {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			dst = rel
			break
		}
	}
	if cur := modelIn(dir, dst); cur != "" {
		if cur == model {
			return append(out, Item{Kind: Settings, Action: Skip, Source: src, Target: dst, Name: model, Note: "already there"})
		}
		return append(out, Item{Kind: Settings, Action: Unsupported, Source: src, Target: dst, Name: model, Note: "the target already names a model, and it was left as it is"})
	}
	return append(out, Item{Kind: Settings, Action: Add, Source: src, Target: dst, Name: model, Note: "only the model name; API keys and tokens stay in the source file"})
}

// plainModel is a top-level model name, never a key, a token, or a nested
// provider block.
func plainModel(rel string, b []byte) string {
	low := strings.ToLower(filepath.Base(rel))
	if strings.HasSuffix(low, ".toml") {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimPrefix(strings.TrimSpace(line), "\ufeff")
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if strings.HasPrefix(line, "[") {
				// A table header ends the top-level keys: a model named
				// under one belongs to that table, not to the project.
				return ""
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok || strings.TrimSpace(k) != "model" {
				continue
			}
			v = strings.TrimSpace(v)
			if v != "" && (v[0] == '"' || v[0] == '\'') {
				q := v[0]
				end := strings.IndexByte(v[1:], q)
				if end < 0 {
					return ""
				}
				v = v[1 : 1+end]
			} else if i := strings.IndexByte(v, '#'); i >= 0 {
				v = strings.TrimSpace(v[:i])
			}
			if safeModel(v) {
				return v
			}
			return ""
		}
		return ""
	}
	raw := b
	if !json.Valid(raw) {
		raw = jsonc.ToJSON(raw)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	val, ok := obj["model"]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(val, &s) != nil || !safeModel(s) {
		return ""
	}
	return s
}

func modelIn(dir, rel string) string {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return plainModel(rel, b)
}

func safeModel(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 120 || strings.ContainsAny(s, "\r\n") {
		return false
	}
	low := strings.ToLower(s)
	for _, bad := range []string{"sk-", "api_key", "api-key", "token", "secret", "bearer "} {
		if strings.Contains(low, bad) {
			return false
		}
	}
	return true
}

// writeModel sets the target's model field to name when it has none.
// Every other field stays. A key or a token is never written.
func writeModel(dir, rel, name string) error {
	if !safeModel(name) {
		return nil
	}
	path := filepath.Join(dir, filepath.FromSlash(rel))
	low := strings.ToLower(filepath.Base(rel))
	if strings.HasSuffix(low, ".toml") {
		b, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if plainModel(rel, b) != "" {
			return nil
		}
		q, err := json.Marshal(name)
		if err != nil {
			return err
		}
		field := "model = " + string(q) + "\n"
		body := string(b)
		if body == "" {
			body = field
		} else {
			at := tomlTopLevelEnd(body)
			head, tail := body[:at], body[at:]
			if head != "" && !strings.HasSuffix(head, "\n") {
				head += "\n"
			}
			body = head + field + tail
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(body), 0o644)
	}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if plainModel(rel, b) != "" {
		return nil
	}
	out, err := insertJSONModel(string(b), name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

// tomlTopLevelEnd is the offset of the first table header: the point after
// the file's own keys, where a new key would belong to a table instead.
func tomlTopLevelEnd(body string) int {
	at := 0
	for _, line := range strings.SplitAfter(body, "\n") {
		t := strings.TrimPrefix(strings.TrimSpace(line), "\xef\xbb\xbf")
		if strings.HasPrefix(t, "[") {
			return at
		}
		at += len(line)
	}
	return len(body)
}

// insertJSONModel adds a top-level model field without parsing the object
// back out. Comments, key order and every other byte stay. An empty file
// becomes one object. A file that is not an object is refused.
func insertJSONModel(body, name string) (string, error) {
	q, err := json.Marshal(name)
	if err != nil {
		return "", err
	}
	field := `"model": ` + string(q)
	if strings.TrimSpace(body) == "" {
		return "{\n  " + field + "\n}\n", nil
	}
	start := jsonObjectStart(body)
	if start < 0 {
		return "", errors.New("the settings file is not a JSON object")
	}
	next := skipJSONSpace(body, start+1)
	if next < len(body) && body[next] == '}' {
		return body[:next] + "\n  " + field + "\n" + body[next:], nil
	}
	return body[:start+1] + "\n  " + field + "," + body[start+1:], nil
}

func jsonObjectStart(s string) int {
	inStr := false
	esc := false
	for i := 0; i < len(s); i++ {
		if inStr {
			if esc {
				esc = false
				continue
			}
			if s[i] == '\\' {
				esc = true
				continue
			}
			if s[i] == '"' {
				inStr = false
			}
			continue
		}
		if strings.HasPrefix(s[i:], "//") {
			if n := strings.IndexByte(s[i:], '\n'); n < 0 {
				return -1
			} else {
				i += n
			}
			continue
		}
		if strings.HasPrefix(s[i:], "/*") {
			n := strings.Index(s[i+2:], "*/")
			if n < 0 {
				return -1
			}
			i += 2 + n + 1
			continue
		}
		if s[i] == '"' {
			inStr = true
			continue
		}
		if s[i] == '{' {
			return i
		}
	}
	return -1
}

func skipJSONSpace(s string, i int) int {
	for i < len(s) {
		switch s[i] {
		case ' ', '\t', '\n', '\r':
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "//") {
			n := strings.IndexByte(s[i:], '\n')
			if n < 0 {
				return len(s)
			}
			i += n + 1
			continue
		}
		if strings.HasPrefix(s[i:], "/*") {
			n := strings.Index(s[i+2:], "*/")
			if n < 0 {
				return len(s)
			}
			i += 2 + n + 2
			continue
		}
		return i
	}
	return i
}

// hasModelSetting says a settings file picks a model or a provider, by the
// keys it has: a TOML file's lines, a JSON/JSONC/YAML file's key names.
func hasModelSetting(rel string, b []byte) bool {
	low := strings.ToLower(filepath.Base(rel))
	if strings.HasSuffix(low, ".toml") || strings.HasSuffix(low, ".yaml") || strings.HasSuffix(low, ".yml") {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if strings.HasPrefix(line, "[model_providers") {
				return true
			}
			k, _, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			if isModelKey(strings.TrimSpace(k)) {
				return true
			}
		}
		return false
	}
	raw := b
	if !json.Valid(raw) {
		raw = jsonc.ToJSON(raw)
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	return anyModelKey(v)
}

func anyModelKey(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if isModelKey(k) {
				return true
			}
			if anyModelKey(val) {
				return true
			}
		}
	case []any:
		for _, val := range x {
			if anyModelKey(val) {
				return true
			}
		}
	}
	return false
}

func isModelKey(k string) bool {
	k = strings.ToLower(strings.Trim(k, "\"' "))
	for _, m := range modelSettingsKeys {
		if k == m {
			return true
		}
	}
	// a provider's endpoint or key is a provider setting too: an env var in
	// Claude Code's settings, or a provider block's key
	return strings.HasSuffix(k, "_base_url") || strings.HasSuffix(k, "_api_key") ||
		strings.HasSuffix(k, "_auth_token") || k == "apikeyhelper"
}

// projectIgnoreFiles are the agent-specific ignore files an agent reads in a
// project, by agent. A switch keeps the folder, so .gitignore — which every
// agent here honors — needs nothing; these don't transfer, as each agent
// reads only its own name.
var projectIgnoreFiles = map[string]string{
	"cursor":   ".cursorignore",
	"aider":    ".aiderignore",
	"cline":    ".clineignore",
	"continue": ".continueignore",
	"roo":      ".rooignore",
}

func ignorePlan(dir, from, to string) []Item {
	name := projectIgnoreFiles[from]
	if name == "" {
		return nil
	}
	p := filepath.Join(dir, filepath.FromSlash(name))
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() || fi.Size() == 0 {
		return nil
	}
	dst := projectIgnoreFiles[to]
	if dst == "" {
		return []Item{{Kind: Ignore, Action: Unsupported, Source: name, Note: "agentferry knows of no ignore file this agent reads"}}
	}
	if dst == name {
		return []Item{{Kind: Ignore, Action: Skip, Source: name, Target: dst, Note: "both agents read this file"}}
	}
	tb, terr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(dst)))
	if terr == nil {
		sb, _ := os.ReadFile(p)
		got := string(tb)
		if got == string(sb) || (strings.Contains(got, LoopMark) && strings.Contains(got, strings.TrimSpace(string(sb)))) {
			return []Item{{Kind: Ignore, Action: Skip, Source: name, Target: dst, Note: "already there"}}
		}
		return []Item{{Kind: Ignore, Action: Unsupported, Source: name, Target: dst, Note: "the target already has its own ignore file, and it was left as it is"}}
	}
	return []Item{{Kind: Ignore, Action: Add, Source: name, Target: dst, Note: "copied as the target's ignore file"}}
}

// entriesIn lists a folder's entries, directories only (skills) or files
// only (subagents), sorted. No folder is no entries.
func entriesIn(p string, dirs bool) []string {
	es, err := os.ReadDir(p)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, e := range es {
		if e.IsDir() != dirs || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func pathJoin(dir, name string) string {
	if dir == "" {
		return name
	}
	return filepath.ToSlash(filepath.Join(filepath.FromSlash(dir), name))
}

// ---- MCP servers ----------------------------------------------------------

// mcpShapes is the shape each agent's project file has, as library's
// projectMCPFiles writes it; "" for one agentferry doesn't write a
// project's servers for, "unsupported" for one this package can't read or
// write.
var mcpShapes = map[string]string{
	"claude": "claude", "codebuddy": "claude", "droid": "claude",
	"gemini": "gemini", "qwen": "qwen",
	"cursor": "cursor", "opencode": "opencode",
	"pi": "pi", "omp": "omp", "qoder": "omp", "qoder-cn": "omp",
	"trae-cn": "trae", "agy": "antigravity", "antigravity": "antigravity",
	"codex": "unsupported", "zcode": "unsupported",
}

type mcpServer struct {
	Name    string
	Type    string // stdio | http | sse
	Command string
	Args    []string
	Env     map[string]string
	URL     string
	Headers map[string]string
}

func mcpPlan(dir, from, to string) []Item {
	srcRel := library.ProjectMCPFile(from)
	if srcRel == "" {
		return nil
	}
	srcPath := filepath.Join(dir, filepath.FromSlash(srcRel))
	if fi, err := os.Stat(srcPath); err != nil || fi.IsDir() {
		return nil
	}
	srcShape := mcpShapes[from]
	dstRel := library.ProjectMCPFile(to)
	dstShape := mcpShapes[to]
	unsupported := func(why string) []Item {
		return []Item{{Kind: MCP, Action: Unsupported, Source: srcRel, Target: dstRel, Note: why}}
	}
	if srcShape == "unsupported" {
		return unsupported(fmt.Sprintf("%s keeps its servers in a form agentferry can't read here", from))
	}
	if dstRel == "" {
		return unsupported("agentferry knows of no project MCP file this agent reads")
	}
	if dstShape == "unsupported" {
		return unsupported(fmt.Sprintf("%s keeps its servers in a form agentferry can't write here", to))
	}
	srcServers, err := readMCP(srcPath, srcShape)
	if err != nil {
		return unsupported(err.Error())
	}
	if len(srcServers) == 0 {
		return nil
	}
	dstPath := filepath.Join(dir, filepath.FromSlash(dstRel))
	have := map[string]bool{}
	if b, err := os.ReadFile(dstPath); err == nil {
		// a file with comments or other JSONC is the user's text as much as
		// its servers: rewriting it as plain JSON would take that away
		if !json.Valid(b) {
			return unsupported(fmt.Sprintf("%s has comments or isn't plain JSON, so agentferry won't rewrite it", dstRel))
		}
		old, err := readMCP(dstPath, dstShape)
		if err != nil {
			return unsupported(err.Error())
		}
		for n := range old {
			have[n] = true
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return unsupported(err.Error())
	}
	names := make([]string, 0, len(srcServers))
	for n := range srcServers {
		names = append(names, n)
	}
	sort.Strings(names)
	items := make([]Item, 0, len(names))
	for _, n := range names {
		s := srcServers[n]
		action, note := Add, ""
		switch {
		case have[n]:
			action, note = Skip, "the target already has a server by this name"
		case dstShape == "pi" && s.Type == "sse":
			action, note = Unsupported, "Pi's own MCP can't reach an SSE server"
		case dstShape == "trae" && s.Type == "sse":
			action, note = Unsupported, "TRAE CN has no way to name an SSE server"
		}
		items = append(items, Item{Kind: MCP, Action: action, Name: n, Source: srcRel, Target: dstRel, Note: note})
	}
	return items
}

// readMCP reads a project MCP file in one agent's shape. Only plain JSON
// (and OpenCode's JSONC) is read: a TOML file or one with expressions isn't
// something agentferry can rewrite without losing the user's own text.
func readMCP(path, shape string) (map[string]mcpServer, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(strings.ToLower(path), ".toml") {
		return nil, fmt.Errorf("%s keeps its servers in TOML, which agentferry doesn't rewrite", filepath.Base(path))
	}
	raw := b
	if !json.Valid(raw) {
		raw = jsonc.ToJSON(raw)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("%s isn't plain JSON, so agentferry won't rewrite it", filepath.Base(path))
	}
	key := "mcpServers"
	if shape == "opencode" {
		key = "mcp"
	}
	m, ok := root[key].(map[string]any)
	if !ok {
		return map[string]mcpServer{}, nil
	}
	out := map[string]mcpServer{}
	for name, v := range m {
		e, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if s, ok := decodeServer(shape, name, e); ok {
			out[name] = s
		}
	}
	return out, nil
}

func decodeServer(shape, name string, m map[string]any) (mcpServer, bool) {
	s := mcpServer{Name: name}
	local := func(cmd string, args any, env any) bool {
		if cmd == "" {
			return false
		}
		s.Type, s.Command = "stdio", cmd
		s.Args = strList(args)
		s.Env = strMap(env)
		return true
	}
	remote := func(t, u string, headers any) bool {
		if u == "" {
			return false
		}
		s.Type, s.URL = t, u
		s.Headers = strMap(headers)
		return true
	}
	switch shape {
	case "claude", "cursor":
		if u := str(m, "url"); u != "" {
			return s, remote(transportOf(m), u, m["headers"])
		}
		return s, local(str(m, "command"), m["args"], m["env"])
	case "gemini", "qwen":
		if u := str(m, "httpUrl"); u != "" {
			return s, remote("http", u, m["headers"])
		}
		if u := str(m, "url"); u != "" {
			t := "sse"
			if str(m, "type") == "http" || str(m, "type") == "streamable-http" {
				t = "http"
			}
			return s, remote(t, u, m["headers"])
		}
		return s, local(str(m, "command"), m["args"], m["env"])
	case "opencode":
		if str(m, "type") == "remote" {
			return s, remote("http", str(m, "url"), m["headers"])
		}
		c := strList(m["command"])
		if len(c) == 0 {
			return s, false
		}
		s.Type, s.Command = "stdio", c[0]
		s.Args, s.Env = c[1:], strMap(m["environment"])
		return s, true
	case "pi", "omp":
		if u := str(m, "url"); u != "" {
			t := "http"
			if str(m, "type") == "sse" || str(m, "transport") == "sse" || str(m, "httpTransport") == "sse" {
				t = "sse"
			}
			return s, remote(t, u, m["headers"])
		}
		return s, local(str(m, "command"), m["args"], m["env"])
	case "trae":
		if u := str(m, "url"); u != "" {
			return s, remote("http", u, m["headers"])
		}
		return s, local(str(m, "command"), m["args"], m["env"])
	case "antigravity":
		u := str(m, "serverUrl")
		if u == "" {
			u = str(m, "url")
		}
		if u != "" {
			t := "http"
			if str(m, "type") == "sse" {
				t = "sse"
			}
			return s, remote(t, u, m["headers"])
		}
		return s, local(str(m, "command"), m["args"], m["env"])
	}
	return s, false
}

func transportOf(m map[string]any) string {
	if str(m, "type") == "sse" {
		return "sse"
	}
	return "http"
}

// writeServer is a server in one agent's shape, as the library's mcpFile
// writes it.
func writeServer(shape string, s mcpServer) map[string]any {
	o := map[string]any{}
	put := func(k string, v any) {
		if v != nil {
			o[k] = v
		}
	}
	switch shape {
	case "claude":
		if s.Type == "stdio" {
			put("command", s.Command)
			put("args", strSlice(s.Args))
			put("env", envMap(s.Env))
		} else {
			put("type", s.Type)
			put("url", s.URL)
			put("headers", envMap(s.Headers))
		}
	case "cursor", "trae":
		if s.Type == "stdio" {
			put("command", s.Command)
			put("args", strSlice(s.Args))
			put("env", envMap(s.Env))
		} else {
			put("url", s.URL)
			put("headers", envMap(s.Headers))
		}
	case "gemini":
		if s.Type == "stdio" {
			put("command", s.Command)
			put("args", strSlice(s.Args))
			put("env", envMap(s.Env))
		} else if s.Type == "http" {
			put("httpUrl", s.URL)
			put("headers", envMap(s.Headers))
		} else {
			put("url", s.URL)
			put("headers", envMap(s.Headers))
		}
	case "qwen":
		if s.Type == "stdio" {
			put("command", s.Command)
			put("args", strSlice(s.Args))
			put("env", envMap(s.Env))
		} else if s.Type == "http" {
			put("httpUrl", s.URL)
			put("headers", envMap(s.Headers))
		} else {
			put("type", "sse")
			put("url", s.URL)
			put("headers", envMap(s.Headers))
		}
	case "opencode":
		if s.Type == "stdio" {
			put("type", "local")
			put("command", append([]string{s.Command}, s.Args...))
			put("environment", envMap(s.Env))
		} else {
			put("type", "remote")
			put("url", s.URL)
			put("headers", envMap(s.Headers))
		}
		put("enabled", true)
	case "pi":
		if s.Type == "stdio" {
			put("command", s.Command)
			put("args", strSlice(s.Args))
			put("env", envMap(s.Env))
		} else {
			put("type", s.Type)
			put("url", s.URL)
			put("headers", envMap(s.Headers))
		}
	case "omp":
		if s.Type == "stdio" {
			put("command", s.Command)
			put("args", strSlice(s.Args))
			put("env", envMap(s.Env))
		} else {
			put("type", s.Type)
			put("url", s.URL)
			put("headers", envMap(s.Headers))
		}
	case "antigravity":
		if s.Type == "stdio" {
			put("command", s.Command)
			put("args", strSlice(s.Args))
			put("env", envMap(s.Env))
		} else {
			if s.Type == "sse" {
				put("type", "sse")
			}
			put("serverUrl", s.URL)
			put("headers", envMap(s.Headers))
		}
	}
	return o
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func strList(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func strMap(v any) map[string]string {
	m, _ := v.(map[string]any)
	out := map[string]string{}
	for k, x := range m {
		if s, ok := x.(string); ok {
			out[k] = s
		}
	}
	return out
}

func strSlice(s []string) []any {
	out := make([]any, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}

func envMap(m map[string]string) any {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// ---- applying a switch ----------------------------------------------------

const (
	metaDir    = ".agentferry"
	forksDir   = metaDir + "/forks"
	backupDir  = metaDir + "/backup"
	blockBegin = "<!-- >>> agentferry: project switched from "
	blockEnd   = "<!-- <<< agentferry <<< -->"
)

type fileRec struct {
	Rel     string `json:"rel"`
	Existed bool   `json:"existed"`
	// Backup is the copy's path, relative to the project folder.
	Backup string `json:"backup,omitempty"`
}

type relayRec struct {
	Agent   string `json:"agent"`
	ID      string `json:"id"`
	Path    string `json:"path,omitempty"`
	Command string `json:"command,omitempty"`
	// NativeRows are the Codex catalog and state rows this carry wrote.
	NativeRows []sessions.CodexCatalogRow `json:"nativeRows,omitempty"`
	// The loop mark of a carried conversation (F-307).
	OriginLinkID    string `json:"originLinkId,omitempty"`
	OriginSessionID string `json:"originSessionId,omitempty"`
	WrittenBy       string `json:"writtenBy,omitempty"`
	// The source agent, source project and ferry batch (F-280).
	SourceAgent   string `json:"sourceAgent,omitempty"`
	SourceProject string `json:"sourceProject,omitempty"`
	BatchID       string `json:"batchId,omitempty"`
	// The source's own time and when this ferry wrote the copy (F-278).
	Original time.Time `json:"original,omitzero"`
	Imported time.Time `json:"imported,omitzero"`
}

type manifest struct {
	ID       string     `json:"id"`
	At       time.Time  `json:"at"`
	Dir      string     `json:"dir"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Files    []fileRec  `json:"files,omitempty"`
	Added    []string   `json:"added,omitempty"`
	MadeDirs []string   `json:"madeDirs,omitempty"`
	Relay    *relayRec  `json:"relay,omitempty"`
	Carried  []relayRec `json:"carried,omitempty"`
	// ListFile is the target agent's own project list, and ListDir the
	// folder written into it. Undo takes that entry back out.
	ListFile string `json:"listFile,omitempty"`
	ListDir  string `json:"listDir,omitempty"`
	// DesktopFiles are the Claude Desktop records this ferry created.
	// Undo removes these and leaves every other record in the account folder.
	DesktopFiles []string `json:"desktopFiles,omitempty"`
	// DesktopSpaceFile, DesktopSpaceID and DesktopSpaceMade are the Claude
	// Desktop project (a Space in spaces.json) this ferry added. Undo
	// removes it only when this ferry made it, never one the user has.
	DesktopSpaceFile string `json:"desktopSpaceFile,omitempty"`
	DesktopSpaceID   string `json:"desktopSpaceId,omitempty"`
	DesktopSpaceMade bool   `json:"desktopSpaceMade,omitempty"`
	// Batch is the source conversations this ferry wrote into the target's
	// store. Undo takes them back out of the ferry batch, so they are carried
	// again.
	Batch []string `json:"batch,omitempty"`
	// Native is what an independent read of the target's own lists said
	// when this ferry finished.
	Native string `json:"native,omitempty"`
	// Failed is how many source conversations the ferry could not write.
	Failed int `json:"failed,omitempty"`
}

// Apply makes a switch: the plan's additions and changes are written, the
// conversation is carried when Carry is set and the plan found one, and a
// manifest records what was done for Undo. A failure partway puts back
// everything this switch wrote before it is returned.
// placeDir puts a copy or an unbound folder beside the source. share
// leaves the request's folder as it is. The source is never deleted.
func placeDir(r *Request) error {
	switch r.Mode {
	case "", "share":
		return nil
	case "copy", "unbound":
	default:
		return fmt.Errorf("unknown directory mode %s", r.Mode)
	}
	parent, base := filepath.Dir(r.Dir), filepath.Base(r.Dir)
	// The new folder's name is what a file list shows. share keeps the
	// source folder's name, because renaming it would rename the source.
	suffix := "from-" + r.From
	if r.Mode == "unbound" {
		suffix += "-unbound"
	}
	dest := ""
	for i := 1; i < 50; i++ {
		name := base + "-" + suffix
		if i > 1 {
			name = fmt.Sprintf("%s-%s-%d", base, suffix, i)
		}
		cand := filepath.Join(parent, name)
		if _, err := os.Stat(cand); errors.Is(err, fs.ErrNotExist) {
			dest = cand
			break
		}
	}
	if dest == "" {
		return errors.New("no free folder name beside the project")
	}
	if r.Mode == "copy" {
		if err := copyProject(r.Dir, dest); err != nil {
			return err
		}
	} else if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	r.Dir = dest
	return nil
}

func copyProject(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.Name() == ".agentferry" && rel != "." {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target)
	})
}

func Apply(r Request, carry func(Relay) (Session, error)) (Applied, error) {
	if r.Project {
		r.Carry = false
		// Copy conversations only when this agent can store one. Otherwise
		// the project still ferries, and the page says the sessions stay put.
		r.Full = sessions.CanTakeConversation(r.To)
	}
	if r.Retry != "" {
		return retryStep(r, carry)
	}
	if r.Project && !CanReceiveProject(r.To) {
		return Applied{}, errors.New(ProjectFerry(r.To, false).Why)
	}
	if err := placeDir(&r); err != nil {
		return Applied{}, err
	}
	plan, err := Plan(r)
	if err != nil {
		return Applied{}, err
	}
	if r.Leave {
		if err := leaveLink(r.Dir); err != nil {
			return Applied{}, err
		}
		return Applied{Result: plan, Delivery: "L1+L2+L4", Steps: ferrySteps("bidirectional sync stopped; files already written stay", false, "L1+L2+L4")}, nil
	}
	sum := SummaryOf(r.Sessions)
	other := SummaryOf(r.Other)
	if r.Incremental {
		if link, ok := readLink(r.Dir); ok && link.Source.Hash == sum.Hash && (!r.Bidirectional || link.Target.Hash == other.Hash) {
			listed := false
			spaceAdded := false
			if r.Project {
				if r.To == "claude-desktop" {
					// A ferry from before Desktop's projects were
					// registered wrote only Code records: add the missing
					// project here instead of reporting nothing to do.
					if _, created, err := sessions.EnsureDesktopSpace(r.Dir, filepath.Base(r.Dir)); err != nil {
						listed = false
					} else {
						spaceAdded = created
						if !created {
							// A project an earlier ferry made was written
							// without isStarred, which keeps it out of
							// Desktop's Pinned sidebar; pin it now.
							if prev, perr := find(r.Dir, ""); perr == nil && prev != nil && prev.DesktopSpaceMade && prev.DesktopSpaceID != "" && prev.DesktopSpaceFile != "" {
								if pinned, _ := sessions.StarDesktopSpace(prev.DesktopSpaceFile, prev.DesktopSpaceID); pinned {
									spaceAdded = true
								}
							}
						}
						got, err := ReadOfficial(r.Home, r.To)
						listed = err == nil && officialHas(got, r.Dir)
					}
				} else {
					got, err := ReadOfficial(r.Home, r.To)
					listed = err == nil && officialHas(got, r.Dir)
				}
			}
			if !r.Project || listed {
				tally := Tally{Source: len(r.Sessions), Skipped: len(r.Sessions), Reasons: []string{"summary unchanged"}}
				if len(r.Sessions) == 0 {
					tally = Tally{}
				}
				delivery := "L1+L2+L4"
				if r.Project {
					delivery = "project"
				}
				out := Applied{Result: plan, Tally: tally, Delivery: delivery, Project: r.Project, Steps: ferrySteps("summary unchanged", listed, delivery), Restart: spaceAdded}
				if prev, err := latest(r.Dir); err == nil && prev != nil {
					out.Fork = *prev
				}
				out.Reconcile = reconcileFerry(r, nil, tally)
				return out, nil
			}
		}
	}
	if r.Bidirectional {
		if link, ok := readLink(r.Dir); ok && link.Bidirectional && link.Source.Hash != sum.Hash && link.Target.Hash != other.Hash && other.Hash != "" {
			kind := ClassifySessions(sessionsOf(link.Source.Items), sessionsOf(link.Target.Items), r.Sessions, r.Other)
			if kind == "both-new" || kind == "meta" {
				saved := Link{From: r.From, To: r.To, Bidirectional: true, Source: sum, Target: other}
				reason := "both sides added different sessions"
				if kind == "meta" {
					saved.Meta = MetaWinners(sessionsOf(link.Source.Items), sessionsOf(link.Target.Items), r.Sessions, r.Other)
					reason = "metadata last-write-wins; the other title is kept"
				}
				_ = saveLink(r.Dir, saved)
				return Applied{Tally: Tally{Source: len(r.Sessions), Skipped: len(r.Sessions), Reasons: []string{reason}}}, nil
			}
			note := "both sides changed; nothing was written"
			if kind != "" {
				note = kind + ": " + note
			}
			return Applied{}, errors.New(note)
		}
	}
	sessionWork := r.Full && len(r.Sessions) > 0 || r.Carry && plan.Relay != nil
	if !hasWork(plan.Items) && !sessionWork {
		if !r.Project {
			return Applied{}, errors.New("nothing to switch: the target already has this project's setup")
		}
		if err := ensureFerryMark(r.Dir, r.From, r.To); err != nil {
			return Applied{}, err
		}
		official, note, err := registerOfficial(r)
		if err != nil {
			return Applied{}, err
		}
		if official == nil {
			if note == "" {
				note = "the target agent's project could not be read back"
			}
			return Applied{}, errors.New(note)
		}
		// Nothing was copied because it was all there already: the source's
		// conversations are the ones the target already has (or cannot take).
		read, err := nativeVisible(r.Home, r.To, r.Dir, nil)
		if err != nil {
			return Applied{}, err
		}
		return Applied{Result: plan, Official: official, Project: true, Delivery: "project",
			Tally: Tally{Source: len(r.Sessions), Skipped: len(r.Sessions)}, Steps: ferryStepsWithNative(note, true, "project", read)}, nil
	}
	prevManifest, _ := find(r.Dir, "")
	m := &manifest{ID: nextID(r.Dir), At: time.Now(), Dir: r.Dir, From: r.From, To: r.To}
	desktopSpaceBefore := ""
	if r.To == "claude-desktop" {
		desktopSpaceBefore = sessions.DesktopSpaceID(r.Dir)
	}
	written := map[string]bool{}
	snapshot := func(rel string) (fileRec, error) {
		p := filepath.Join(r.Dir, filepath.FromSlash(rel))
		fi, err := os.Stat(p)
		rec := fileRec{Rel: rel}
		if errors.Is(err, fs.ErrNotExist) {
			return rec, nil
		}
		if err != nil {
			return rec, err
		}
		if fi.IsDir() {
			return rec, fmt.Errorf("%s is a folder", rel)
		}
		rec.Existed = true
		rec.Backup = pathJoin(pathJoin(backupDir, m.ID), rel)
		dst := filepath.Join(r.Dir, filepath.FromSlash(rec.Backup))
		if err := copyFile(p, dst); err != nil {
			return rec, err
		}
		return rec, nil
	}
	fail := func(err error) (Applied, error) {
		_ = rollback(r.Dir, m)
		if r.To == "claude-desktop" && desktopSpaceBefore == "" {
			if id, file := sessions.DesktopSpaceOf(r.Dir); id != "" {
				_ = sessions.RemoveDesktopSpace(file, id)
			}
		}
		return Applied{}, err
	}
	var text string
	for _, it := range plan.Items {
		switch {
		case it.Kind == Instructions && it.Source == "" && it.Action == Add:
			// the source had no instructions file: the seed makes one, and
			// the target's item below reads it
			p := filepath.Join(r.Dir, filepath.FromSlash(it.Target))
			_, err := os.Stat(p)
			if errors.Is(err, fs.ErrNotExist) {
				dirs, err := makeParents(r.Dir, filepath.Dir(filepath.FromSlash(it.Target)))
				if err != nil {
					return fail(err)
				}
				if err := os.WriteFile(p, []byte(Stamp(strings.TrimSpace(r.Seed)+"\n")), 0o644); err != nil {
					return fail(err)
				}
				m.Added = append(m.Added, it.Target)
				m.MadeDirs = append(m.MadeDirs, dirs...)
			} else if err != nil {
				return fail(err)
			}
		case it.Kind == Instructions && (it.Action == Add || it.Action == Change):
			if !written[it.Target] {
				rec, err := snapshot(it.Target)
				if err != nil {
					return fail(err)
				}
				m.Files = append(m.Files, rec)
				written[it.Target] = true
			}
			_, srcText, ok := sourceInstr(r.Dir, r.From)
			if !ok {
				return fail(errors.New("the source instructions file went away"))
			}
			text = srcText
			dirs, err := makeParents(r.Dir, filepath.Dir(filepath.FromSlash(it.Target)))
			if err != nil {
				return fail(err)
			}
			m.MadeDirs = append(m.MadeDirs, dirs...)
			if err := appendBlock(filepath.Join(r.Dir, filepath.FromSlash(it.Target)), r.From, text); err != nil && !errors.Is(err, errAlreadyFerried) {
				return fail(err)
			}
		case it.Kind == MCP && it.Action == Add:
			if !written[it.Target] {
				rec, err := snapshot(it.Target)
				if err != nil {
					return fail(err)
				}
				m.Files = append(m.Files, rec)
				written[it.Target] = true
				dirs, err := makeParents(r.Dir, filepath.Dir(filepath.FromSlash(it.Target)))
				if err != nil {
					return fail(err)
				}
				m.MadeDirs = append(m.MadeDirs, dirs...)
			}
			added, err := addServers(r.Dir, it, r.From, r.To)
			if err != nil {
				return fail(err)
			}
			if !added {
				m.Files = forgetFile(r.Dir, m.Files, it.Target)
			}
		case it.Kind == Settings && it.Action == Add:
			rec, err := snapshot(it.Target)
			if err != nil {
				return fail(err)
			}
			dirs, err := makeParents(r.Dir, filepath.Dir(filepath.FromSlash(it.Target)))
			if err != nil {
				return fail(err)
			}
			m.MadeDirs = append(m.MadeDirs, dirs...)
			if err := writeModel(r.Dir, it.Target, it.Name); err != nil {
				return fail(err)
			}
			if rec.Existed {
				m.Files = append(m.Files, rec)
			} else {
				m.Added = append(m.Added, it.Target)
			}
		case it.Kind == Ignore && it.Action == Add:
			src := filepath.Join(r.Dir, filepath.FromSlash(it.Source))
			b, err := os.ReadFile(src)
			if err != nil {
				return fail(err)
			}
			body := string(b)
			if !strings.Contains(body, LoopMark) {
				if !strings.HasSuffix(body, "\n") {
					body += "\n"
				}
				body += "# " + LoopMark + "\n"
			}
			dirs, err := makeParents(r.Dir, filepath.Dir(filepath.FromSlash(it.Target)))
			if err != nil {
				return fail(err)
			}
			m.MadeDirs = append(m.MadeDirs, dirs...)
			if err := os.WriteFile(filepath.Join(r.Dir, filepath.FromSlash(it.Target)), []byte(body), 0o644); err != nil {
				return fail(err)
			}
			m.Added = append(m.Added, it.Target)
		case it.Kind == Skills || it.Kind == Subagents:
			if it.Action != Add {
				continue
			}
			dirs, err := copyEntry(r.Dir, it.Source, it.Target)
			if err != nil {
				return fail(err)
			}
			m.Added = append(m.Added, it.Target)
			m.MadeDirs = append(m.MadeDirs, dirs...)
		}
	}
	if !r.Full && len(r.Sessions) > 0 {
		if rel := library.ProjectInstrShown(r.Dir, r.To); rel != "" {
			if err := appendBlock(filepath.Join(r.Dir, filepath.FromSlash(rel)), r.From, handoffText(r.Sessions)); err != nil && !errors.Is(err, errAlreadyFerried) {
				return fail(err)
			}
		}
	}
	carried, tally, err := carrySessions(r, carry)
	if err != nil {
		return fail(err)
	}
	var carriedIDs []string
	for i := range carried {
		c := &carried[i]
		if c.OriginLinkID == "" {
			c.OriginLinkID = m.ID
		}
		if c.OriginSessionID == "" {
			c.OriginSessionID = c.Source
		}
		if c.WrittenBy == "" {
			c.WrittenBy = "agentferry"
		}
		if c.SourceAgent == "" {
			c.SourceAgent = r.From
		}
		if c.SourceProject == "" {
			c.SourceProject = r.Dir
		}
		if c.BatchID == "" {
			c.BatchID = m.ID
		}
		rec := relayRec{Agent: c.Agent, ID: c.ID, Path: c.Path, Command: c.Command, NativeRows: c.Native,
			OriginLinkID: c.OriginLinkID, OriginSessionID: c.OriginSessionID, WrittenBy: c.WrittenBy,
			SourceAgent: c.SourceAgent, SourceProject: c.SourceProject, BatchID: c.BatchID,
			Original: c.Original, Imported: c.Imported}
		m.Carried = append(m.Carried, rec)
		carriedIDs = append(carriedIDs, c.ID)
		if c.Source != "" {
			m.Batch = append(m.Batch, c.Source)
		}
	}
	if r.To == "claude-desktop" {
		m.DesktopFiles = sessions.DesktopFerryFiles(r.Dir, carriedIDs)
	}
	if len(m.Carried) > 0 {
		m.Relay = &m.Carried[0]
	}
	if err := tally.Balanced(); err != nil {
		return fail(err)
	}
	official, listNote, err := registerOfficial(r)
	if err != nil {
		return fail(err)
	}
	if r.Project && official == nil {
		why := listNote
		if why == "" {
			why = "the target agent's project list does not show this folder"
		}
		return fail(errors.New(why))
	}
	if official != nil {
		if r.To == "claude-desktop" {
			m.DesktopFiles = sessions.DesktopFerryFiles(r.Dir, carriedIDs)
			m.ListDir = r.Dir
			if id, file := sessions.DesktopSpaceOf(r.Dir); id != "" && id != desktopSpaceBefore {
				m.DesktopSpaceID, m.DesktopSpaceFile = id, file
				m.DesktopSpaceMade = desktopSpaceBefore == ""
			} else if id != "" && prevManifest != nil && prevManifest.DesktopSpaceMade && prevManifest.DesktopSpaceID == id {
				// An earlier ferry made this project before isStarred was
				// written; Desktop pins starred projects under Pinned.
				_, _ = sessions.StarDesktopSpace(file, id)
			}
		} else if p, ok := officialPath(r.Home, r.To); ok {
			m.ListFile, m.ListDir = p, r.Dir
		}
	}
	// Ask the target's own lists, through the sessions readers, about the
	// conversations this ferry wrote. This is separate from the read back
	// of the list file above.
	ids := make([]string, 0, len(carried))
	for _, c := range carried {
		if c.ID != "" {
			ids = append(ids, c.ID)
		}
	}
	read, err := nativeVisible(r.Home, r.To, r.Dir, ids)
	if err != nil {
		return fail(err)
	}
	nativeVerdictOf(official, read)
	m.Native = read.verdict
	if err := ensureFerryMark(r.Dir, r.From, r.To); err != nil {
		return fail(err)
	}
	m.Failed = tally.Failed
	if err := writeManifest(r.Dir, m); err != nil {
		return fail(err)
	}
	delivery := "L1+L2+L4"
	if r.Project {
		delivery = "project"
	} else if r.Full {
		delivery = "full"
	}
	out := Applied{
		Result: plan, Fork: ForkInfo{ID: m.ID, At: m.At, From: m.From, To: m.To},
		Sessions: carried, Tally: tally, Official: official, Delivery: delivery, Project: r.Project,
		Steps:   ferryStepsWithNative(listNote, official != nil, delivery, read),
		Restart: r.To == "claude-desktop" && (len(carried) > 0 || official != nil),
	}
	if m.Relay != nil {
		out.Session = &carried[0]
	}
	for i := range out.Steps {
		if out.Steps[i].Name != "sessions" {
			continue
		}
		if tally.Failed > 0 {
			out.Steps[i].Done = false
			out.Steps[i].Note = fmt.Sprintf("%d conversation(s) could not be written", tally.Failed)
		}
	}
	if r.Incremental || r.Bidirectional || r.Project || r.Full {
		_ = saveLink(r.Dir, Link{From: r.From, To: r.To, Bidirectional: r.Bidirectional, Source: sum, Target: other})
	}
	out.Reconcile = reconcileFerry(r, carried, tally)
	_ = saveSteps(r.Dir, out.Steps)
	return out, nil
}

// otherAgentsHere names a third agent that already has sessions in this
// folder. Share mode does not overwrite those sessions.
func otherAgentsHere(r Request) []Item {
	seen := map[string]bool{}
	var names []string
	note := func(agent string) {
		if agent == "" || agent == r.From || agent == r.To || seen[agent] {
			return
		}
		seen[agent] = true
		names = append(names, agent)
	}
	for _, s := range r.Sessions {
		note(s.Agent)
	}
	for _, s := range r.Other {
		note(s.Agent)
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return []Item{{Kind: Conversation, Action: Skip, Note: "another agent also has sessions in this folder (" + strings.Join(names, ", ") + "); those sessions are not overwritten"}}
}

func hasWork(items []Item) bool {
	for _, it := range items {
		if it.Action == Add || it.Action == Change {
			return true
		}
	}
	return false
}

// forgetFile drops a file from a switch's record, and the copy taken of it:
// nothing was written there after all.
func forgetFile(dir string, files []fileRec, rel string) []fileRec {
	out := files[:0]
	for _, f := range files {
		if f.Rel == rel {
			if f.Backup != "" {
				_ = os.Remove(filepath.Join(dir, filepath.FromSlash(f.Backup)))
			}
			continue
		}
		out = append(out, f)
	}
	return out
}

// appendBlock appends the source's instructions to the target file as a
// marked block, leaving everything already in the file as it is.
// ensureFerryMark writes the source where the target shows it: the
// instruction file it opens, or, when it has none, a project skill it
// lists. The shared folder is not renamed.
func ensureFerryMark(dir, from, to string) error {
	if err := ensureFerryNote(dir, from, to); err != nil {
		return err
	}
	return ensureFerrySkill(dir, from, to)
}

// ensureFerrySkill writes one project skill whose name and description say
// where the project came from. Agents that list a project skills folder
// show that skill. It is not an MCP server, and disable-model-invocation
// keeps the model from running it on its own. An agent with an instruction
// file already shows the sentence there.
func ensureFerrySkill(dir, from, to string) error {
	if library.ProjectInstrFile(to) != "" || library.ProjectSkillsDir(to) == "" {
		return nil
	}
	name := "ferried-from-" + from
	folder := filepath.Join(dir, filepath.FromSlash(library.ProjectSkillsDir(to)), name)
	path := filepath.Join(folder, "SKILL.md")
	note := sessions.FerryNote(from)
	if b, err := os.ReadFile(path); err == nil && strings.Contains(string(b), note) {
		return nil
	}
	body := "---\nname: " + name + "\ndescription: " + note + "\ndisable-model-invocation: true\n---\n\n" + note + "\n<!-- " + LoopMark + " -->\n"
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o644)
}

// ensureFerryNote writes the sentence the target shows in its own
// instruction file. Share mode keeps the folder name. An agent with no
// instruction file is left unmarked here: a project skill carries the
// sentence when that agent lists one, and a copied folder still carries
// from-<source> in its name.
func ensureFerryNote(dir, from, to string) error {
	rel := library.ProjectInstrShown(dir, to)
	if rel == "" {
		return nil
	}
	path := filepath.Join(dir, filepath.FromSlash(rel))
	note := sessions.FerryNote(from)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if strings.Contains(string(b), note) {
		return nil
	}
	var buf strings.Builder
	buf.Write(b)
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		buf.WriteByte('\n')
	}
	if len(b) > 0 {
		buf.WriteByte('\n')
	}
	buf.WriteString(note)
	buf.WriteByte('\n')
	if !Marked(buf.String()) {
		buf.WriteString(Stamp(""))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(buf.String()), 0o644)
}

func appendBlock(path, from, text string) error {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return nil
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var b strings.Builder
	b.Write(old)
	if len(old) > 0 && !strings.HasSuffix(string(old), "\n") {
		b.WriteString("\n")
	}
	if len(old) > 0 && !strings.HasSuffix(string(old), "\n\n") {
		b.WriteString("\n")
	}
	if Marked(string(old)) && strings.Contains(string(old), text) {
		return errAlreadyFerried
	}
	b.WriteString(blockBegin + from + " >>> -->\n")
	note := sessions.FerryNote(from)
	if !strings.Contains(string(old), note) && !strings.Contains(text, note) {
		b.WriteString(note)
		b.WriteString("\n\n")
	}
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(Stamp(""))
	b.WriteString(blockEnd)
	b.WriteString("\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func hasSwitchBlock(dir, rel string) bool {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil && strings.Contains(string(b), blockBegin)
}

// addServers merges one plan item's server into the target's file. It
// answers whether the file was changed.
func addServers(dir string, it Item, from, to string) (bool, error) {
	srcShape, dstShape := mcpShapes[from], mcpShapes[to]
	src, err := readMCP(filepath.Join(dir, filepath.FromSlash(it.Source)), srcShape)
	if err != nil {
		return false, err
	}
	s, ok := src[it.Name]
	if !ok {
		return false, nil
	}
	path := filepath.Join(dir, filepath.FromSlash(it.Target))
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	raw := b
	if len(b) == 0 {
		raw = []byte("{}")
	}
	if !json.Valid(raw) {
		raw = jsonc.ToJSON(raw)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return false, fmt.Errorf("%s isn't plain JSON, so agentferry won't rewrite it", it.Target)
	}
	key := "mcpServers"
	if dstShape == "opencode" {
		key = "mcp"
	}
	m, _ := root[key].(map[string]any)
	if m == nil {
		m = map[string]any{}
		root[key] = m
	}
	if _, exists := m[it.Name]; exists {
		return false, nil
	}
	m[it.Name] = writeServer(dstShape, s)
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, err
	}
	out = append(out, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// copyEntry copies a skill's or subagent's folder or file, and answers the
// folders it made on the way (relative to the project), deepest last.
func copyEntry(dir, srcRel, dstRel string) ([]string, error) {
	src := filepath.Join(dir, filepath.FromSlash(srcRel))
	dst := filepath.Join(dir, filepath.FromSlash(dstRel))
	made, err := makeParents(dir, filepath.Dir(dstRel))
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(src)
	if err != nil {
		return made, err
	}
	if fi.IsDir() {
		err = copyTree(src, dst)
	} else {
		err = copyFile(src, dst)
	}
	return made, err
}

// makeParents makes rel and its missing parents under dir, answering the
// ones made, outermost first.
func makeParents(dir, rel string) ([]string, error) {
	if rel == "." || rel == "" {
		return nil, nil
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	var made []string
	cur := ""
	for _, p := range parts {
		cur = pathJoin(cur, p)
		full := filepath.Join(dir, filepath.FromSlash(cur))
		if fi, err := os.Stat(full); err == nil {
			if !fi.IsDir() {
				return made, fmt.Errorf("%s is a file, not a folder", cur)
			}
			continue
		}
		if err := os.Mkdir(full, 0o755); err != nil {
			return made, err
		}
		made = append(made, cur)
	}
	return made, nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		return copyFile(p, to)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ---- undo -----------------------------------------------------------------

// UndoResult is what Undo put back.
type UndoResult struct {
	Fork    ForkInfo `json:"fork"`
	Files   []string `json:"files,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Session string   `json:"session,omitempty"`
}

// Undo puts back the switch id made in dir, or the folder's newest one when
// id is "". A file the switch changed is restored from its copy, a file or
// folder it made is taken away, and the conversation it carried is removed
// when it is a file of its own.
func Undo(dir, id string) (UndoResult, error) {
	if strings.TrimSpace(dir) == "" {
		return UndoResult{}, errors.New("no project folder")
	}
	m, err := find(dir, id)
	if err != nil {
		return UndoResult{}, err
	}
	res := UndoResult{Fork: ForkInfo{ID: m.ID, At: m.At, From: m.From, To: m.To}}
	for i := len(m.Files) - 1; i >= 0; i-- {
		f := m.Files[i]
		p := filepath.Join(dir, filepath.FromSlash(f.Rel))
		if f.Existed {
			if err := copyFile(filepath.Join(dir, filepath.FromSlash(f.Backup)), p); err != nil {
				return res, err
			}
		} else if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return res, err
		}
		res.Files = append(res.Files, f.Rel)
	}
	for i := len(m.Added) - 1; i >= 0; i-- {
		rel := m.Added[i]
		if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			return res, err
		}
		res.Removed = append(res.Removed, rel)
	}
	for i := len(m.MadeDirs) - 1; i >= 0; i-- {
		// only a folder this switch made is taken, and only once empty
		_ = os.Remove(filepath.Join(dir, filepath.FromSlash(m.MadeDirs[i])))
	}
	carried := m.Carried
	if len(carried) == 0 && m.Relay != nil {
		carried = []relayRec{*m.Relay}
	}
	for _, c := range carried {
		if p := c.Path; p != "" {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				if err := os.Remove(p); err != nil {
					return res, err
				}
				res.Session = c.ID
			}
			if c.Agent == "codex" {
				// the app's catalog lists a conversation whose rollout is
				// gone until the row is taken out with it
				_ = sessions.ForgetCodexCarryFile(p)
			}
		}
	}
	if err := dropFerryList(m); err != nil {
		return res, err
	}
	if err := dropFerryNative(m); err != nil {
		return res, err
	}
	if err := forgetBatch(dir, m.To, m.Batch); err != nil {
		return res, err
	}
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(forksDir), m.ID+".json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, err
	}
	_ = os.RemoveAll(filepath.Join(dir, filepath.FromSlash(backupDir), m.ID))
	_ = os.Remove(filepath.Join(dir, filepath.FromSlash(forksDir)))
	_ = os.Remove(filepath.Join(dir, filepath.FromSlash(backupDir)))
	_ = os.Remove(stepsPath(dir))
	_ = os.Remove(linkPath(dir))
	_ = os.Remove(filepath.Join(dir, metaDir))
	return res, nil
}

// dropFerryList removes the project-list entry this ferry wrote, or, for
// Claude Desktop, only the project and session records this ferry created.
func dropFerryList(m *manifest) error {
	if m.To == "claude-desktop" {
		if m.DesktopSpaceMade && m.DesktopSpaceID != "" && m.DesktopSpaceFile != "" {
			if err := sessions.RemoveDesktopSpace(m.DesktopSpaceFile, m.DesktopSpaceID); err != nil {
				return err
			}
		}
		if len(m.DesktopFiles) > 0 {
			for _, p := range m.DesktopFiles {
				if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
			return nil
		}
	}
	if m.ListFile != "" && m.ListDir != "" {
		if err := dropOfficial(m.To, m.ListFile, m.ListDir); err != nil {
			return err
		}
	}
	if m.To == "codex" && m.ListDir != "" {
		// The app's project store is separate from config.toml. Only a
		// project this ferry marked is removed; one the app made for the
		// same folder stays.
		if err := codexAppForget(m.ListDir); err != nil && !errors.Is(err, errCodexAppUnavailable) {
			return err
		}
	}
	return nil
}

// rollback puts back what a partly made switch wrote, best effort.
func rollback(dir string, m *manifest) error {
	for i := len(m.Files) - 1; i >= 0; i-- {
		f := m.Files[i]
		p := filepath.Join(dir, filepath.FromSlash(f.Rel))
		if f.Existed {
			_ = copyFile(filepath.Join(dir, filepath.FromSlash(f.Backup)), p)
		} else {
			_ = os.Remove(p)
		}
	}
	for i := len(m.Added) - 1; i >= 0; i-- {
		_ = os.RemoveAll(filepath.Join(dir, filepath.FromSlash(m.Added[i])))
	}
	for i := len(m.MadeDirs) - 1; i >= 0; i-- {
		_ = os.Remove(filepath.Join(dir, filepath.FromSlash(m.MadeDirs[i])))
	}
	carried := m.Carried
	if len(carried) == 0 && m.Relay != nil {
		carried = []relayRec{*m.Relay}
	}
	for _, c := range carried {
		if c.Path == "" {
			continue
		}
		if fi, err := os.Stat(c.Path); err == nil && !fi.IsDir() {
			_ = os.Remove(c.Path)
		}
		if c.Agent == "codex" {
			_ = sessions.ForgetCodexCarryFile(c.Path)
		}
	}
	_ = dropFerryList(m)
	_ = dropFerryNative(m)
	if len(m.Batch) > 0 {
		// the conversations this ferry wrote are gone, so the next ferry
		// to this target must carry them again
		_ = forgetBatch(dir, m.To, m.Batch)
	}
	_ = os.RemoveAll(filepath.Join(dir, filepath.FromSlash(backupDir), m.ID))
	return nil
}

// dropFerryNative takes a ferry's rows out of the target agent's own
// lists, leaving rows the app wrote for itself alone.
func dropFerryNative(m *manifest) error {
	var rows []sessions.CodexCatalogRow
	seen := map[string]bool{}
	for _, c := range m.Carried {
		for _, r := range c.NativeRows {
			k := r.DB + "\x00" + r.Host + "\x00" + r.Thread
			if seen[k] {
				continue
			}
			seen[k] = true
			rows = append(rows, r)
		}
	}
	return sessions.CodexDropFerryThread(rows)
}

// ---- manifests ------------------------------------------------------------

func nextID(dir string) string {
	base := time.Now().Format("20060102-150405")
	id := base
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(forksDir), id+".json")); errors.Is(err, fs.ErrNotExist) {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
}

func writeManifest(dir string, m *manifest) error {
	p := filepath.Join(dir, filepath.FromSlash(forksDir), m.ID+".json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// latest is the folder's newest recorded switch, nil when none.
func latest(dir string) (*ForkInfo, error) {
	m, err := find(dir, "")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return &ForkInfo{ID: m.ID, At: m.At, From: m.From, To: m.To, Native: m.Native, Sessions: len(m.Carried), Failed: m.Failed}, nil
}

// find reads the manifest of id, or the newest one.
// find reads the manifest of id, or the newest one. Newest is by the time
// the ferry ran, not by file name: a second ferry in the same second gets a
// -2 suffix, which sorts before the first by name.
func find(dir, id string) (*manifest, error) {
	root := filepath.Join(dir, filepath.FromSlash(forksDir))
	if id != "" {
		return readManifest(filepath.Join(root, id+".json"))
	}
	es, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var best *manifest
	for _, e := range es {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		m, err := readManifest(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		if best == nil || m.At.After(best.At) {
			best = m
		}
	}
	if best == nil {
		return nil, fs.ErrNotExist
	}
	return best, nil
}

func readManifest(p string) (*manifest, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Last is the folder's newest recorded switch, for a caller that offers
// Undo without planning another.
func Last(dir string) (*ForkInfo, error) { return latest(dir) }
