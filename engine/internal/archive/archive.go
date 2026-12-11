// Package archive keeps the conversations computers push to this agentferry,
// for a server the user runs themselves: one folder for each user, one
// inside it for each agent, and one JSON file for each conversation.
//
//	<config>/agentferry/archive/<user>/<agent>/<session>.json
//
// A file holds the conversation as the pushing agentferry read it (its
// messages, the tools called), with the session's own metadata around it.
// The archive is the server's; a desktop's own agent files are never
// written, only read to make a push. See
// docs/subsystems/conversation-archive.md.
package archive

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/sessions"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// Version is the envelope's own version: a session pushed by an older
// agentferry is read as it was written.
const Version = 1

// The archive's API, as the server answers it (gateway) and a desktop's
// pushes and pulls use it (provider).
const (
	// Path is the archive as a whole: what it holds, by user.
	Path = "/v1/agentferry/archive"
	// PushPath takes one session: POST.
	PushPath = Path + "/session"
	// SessionsPath lists what is archived: GET, with agent and limit.
	SessionsPath = Path + "/sessions"
	// SessionPattern is one session: GET and DELETE.
	SessionPattern = Path + "/session/{agent}/{id}"
	// UsersPath is each user's folder and what it holds: GET.
	UsersPath = Path + "/users"
)

// SessionAt is the address of one session, its agent and id escaped for a
// path: what a desktop reads, and what a key's pull asks for.
func SessionAt(agent, id string) string {
	return Path + "/session/" + url.PathEscape(agent) + "/" + url.PathEscape(id)
}

// Session is one archived conversation.
type Session struct {
	Version int       `json:"version"`
	User    string    `json:"user"`
	Agent   string    `json:"agent"`
	ID      string    `json:"id"`
	Title   string    `json:"title,omitempty"`
	Cwd     string    `json:"cwd,omitempty"`
	Start   time.Time `json:"start,omitempty"`
	Last    time.Time `json:"last,omitempty"`
	// Turns is the user's messages in the whole conversation.
	Turns int  `json:"turns,omitempty"`
	Cut   bool `json:"cut,omitempty"` // the transcript was longer than one read
	// Parts is what was said, in order: the prompts, the replies, the tools
	// called and what they answered.
	Parts []sessions.Part `json:"parts"`
	// Source is the computer the push came from, its host name.
	Source string `json:"source,omitempty"`
	// Pushed is when this copy arrived.
	Pushed time.Time `json:"pushed,omitempty"`
	// Hash is the conversation's own SHA-256, as pushed: a push of what the
	// archive already holds writes nothing.
	Hash string `json:"hash,omitempty"`
	// Redacted says secrets were scrubbed before the push.
	Redacted bool `json:"redacted,omitempty"`
}

// Meta is one archived session without its conversation: what a listing
// shows, and what a push answers.
type Meta struct {
	User   string    `json:"user"`
	Agent  string    `json:"agent"`
	ID     string    `json:"id"`
	Title  string    `json:"title,omitempty"`
	Cwd    string    `json:"cwd,omitempty"`
	Start  time.Time `json:"start,omitempty"`
	Last   time.Time `json:"last,omitempty"`
	Turns  int       `json:"turns,omitempty"`
	Parts  int       `json:"parts"`
	Bytes  int64     `json:"bytes"`
	Source string    `json:"source,omitempty"`
	Pushed time.Time `json:"pushed,omitempty"`
	Hash   string    `json:"hash,omitempty"`
}

func metaOf(s Session, bytes int64) Meta {
	return Meta{User: s.User, Agent: s.Agent, ID: s.ID, Title: s.Title, Cwd: s.Cwd,
		Start: s.Start, Last: s.Last, Turns: s.Turns, Parts: len(s.Parts), Bytes: bytes,
		Source: s.Source, Pushed: s.Pushed, Hash: s.Hash}
}

// AgentInfo is one agent's shelf under a user: how many conversations it
// holds, and the newest.
type AgentInfo struct {
	Agent    string    `json:"agent"`
	Sessions int       `json:"sessions"`
	Parts    int       `json:"parts"`
	Bytes    int64     `json:"bytes"`
	Last     time.Time `json:"last,omitempty"`
}

// UserInfo is one user's folder: the agents inside it and what they hold.
type UserInfo struct {
	User     string      `json:"user"`
	Agents   []AgentInfo `json:"agents"`
	Sessions int         `json:"sessions"`
	Parts    int         `json:"parts"`
	Bytes    int64       `json:"bytes"`
	Last     time.Time   `json:"last,omitempty"`
}

// Store is the archive under Root: a folder for each user.
type Store struct{ Root string }

// Default is the archive in agentferry's config folder, the Docker image's
// /config volume.
func Default() Store { return Store{Root: filepath.Join(settings.Dir(), "archive")} }

// At is the archive under root.
func At(root string) Store { return Store{Root: root} }

// ErrNotFound is a session the archive doesn't hold.
var ErrNotFound = errors.New("no such archived session")

// Save writes s. It returns the session as kept, and whether the archive
// changed: a push of a conversation whose hash is the one the file holds
// writes nothing and says false. User, Agent and ID are required.
func (st Store) Save(s Session) (Meta, bool, error) {
	if s.User == "" || s.Agent == "" || s.ID == "" {
		return Meta{}, false, errors.New("an archived session needs a user, an agent and an id")
	}
	if len(s.Agent) > 100 || len(s.ID) > 300 {
		return Meta{}, false, errors.New("the agent or session id is too long")
	}
	for _, p := range s.Parts {
		if len(p.Text) > maxPart {
			return Meta{}, false, fmt.Errorf("one message is %d characters; the archive takes %d at most", len(p.Text), maxPart)
		}
	}
	s.Version = Version
	s.Hash = Sum(s)
	if s.Pushed.IsZero() {
		s.Pushed = time.Now().UTC()
	}
	dir, name, err := st.path(s.User, s.Agent, s.ID)
	if err != nil {
		return Meta{}, false, err
	}
	file := filepath.Join(dir, name)
	if old, err := readFile(file); err == nil && old.Hash != "" && old.Hash == s.Hash {
		return metaOf(old, sizeOf(file)), false, nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return Meta{}, false, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Meta{}, false, err
	}
	if err := edit.WriteAtomic(file, append(b, '\n')); err != nil {
		return Meta{}, false, err
	}
	if err := os.Chmod(file, 0o600); err != nil {
		return Meta{}, false, err
	}
	return metaOf(s, int64(len(b))+1), true, nil
}

// Get reads one session.
func (st Store) Get(user, agent, id string) (Session, error) {
	dir, name, err := st.path(user, agent, id)
	if err != nil {
		return Session{}, err
	}
	return readFile(filepath.Join(dir, name))
}

// Find reads every archived session of agent id, across the users this
// archive holds: a request from the server itself, with no key, doesn't
// know whose it is.
func (st Store) Find(agent, id string) ([]Session, error) {
	users, err := st.Users()
	if err != nil {
		return nil, err
	}
	var out []Session
	for _, u := range users {
		if s, err := st.Get(u.User, agent, id); err == nil {
			out = append(out, s)
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	return out, nil
}

// List is the archive's sessions, the newest last activity first. A user
// or agent that is "" is every one of them.
func (st Store) List(user, agent string) ([]Meta, error) {
	var out []Meta
	err := st.walk(func(path string, s Session, bytes int64) error {
		if user != "" && s.User != user || agent != "" && s.Agent != agent {
			return nil
		}
		out = append(out, metaOf(s, bytes))
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b Meta) int {
		if c := b.Last.Compare(a.Last); c != 0 {
			return c
		}
		if c := strings.Compare(b.Agent, a.Agent); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}

// Users is what each user's folder holds, by user name.
func (st Store) Users() ([]UserInfo, error) {
	byUser := map[string]*UserInfo{}
	byAgent := map[string]map[string]*AgentInfo{}
	err := st.walk(func(path string, s Session, bytes int64) error {
		u := byUser[s.User]
		if u == nil {
			u = &UserInfo{User: s.User}
			byUser[s.User] = u
			byAgent[s.User] = map[string]*AgentInfo{}
		}
		a := byAgent[s.User][s.Agent]
		if a == nil {
			a = &AgentInfo{Agent: s.Agent}
			byAgent[s.User][s.Agent] = a
		}
		a.Sessions++
		a.Parts += len(s.Parts)
		a.Bytes += bytes
		if s.Last.After(a.Last) {
			a.Last = s.Last
		}
		u.Sessions++
		u.Parts += len(s.Parts)
		u.Bytes += bytes
		if s.Last.After(u.Last) {
			u.Last = s.Last
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]UserInfo, 0, len(byUser))
	for _, u := range byUser {
		for _, a := range byAgent[u.User] {
			u.Agents = append(u.Agents, *a)
		}
		slices.SortFunc(u.Agents, func(a, b AgentInfo) int { return strings.Compare(a.Agent, b.Agent) })
		out = append(out, *u)
	}
	slices.SortFunc(out, func(a, b UserInfo) int { return strings.Compare(a.User, b.User) })
	return out, nil
}

// Delete removes one session from the archive, and the folders it leaves
// empty.
func (st Store) Delete(user, agent, id string) error {
	dir, name, err := st.path(user, agent, id)
	if err != nil {
		return err
	}
	file := filepath.Join(dir, name)
	if err := os.Remove(file); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ErrNotFound
		}
		return err
	}
	// the agent's folder, then the user's, when they are empty; the root stays
	os.Remove(dir)
	os.Remove(filepath.Dir(dir))
	return nil
}

// walk calls f for every session file under the archive. A file that isn't
// a session (one being written, a hand's) is left out.
func (st Store) walk(f func(path string, s Session, bytes int64) error) error {
	users, err := os.ReadDir(st.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, u := range users {
		if !u.IsDir() {
			continue
		}
		agents, err := os.ReadDir(filepath.Join(st.Root, u.Name()))
		if err != nil {
			continue
		}
		for _, a := range agents {
			if !a.IsDir() {
				continue
			}
			files, err := os.ReadDir(filepath.Join(st.Root, u.Name(), a.Name()))
			if err != nil {
				continue
			}
			for _, f2 := range files {
				if f2.IsDir() || !strings.HasSuffix(f2.Name(), ".json") {
					continue
				}
				path := filepath.Join(st.Root, u.Name(), a.Name(), f2.Name())
				s, err := readFile(path)
				if err != nil {
					continue
				}
				if err := f(path, s, sizeOf(path)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// path is the folder and file name of a session, under this archive's root.
func (st Store) path(user, agent, id string) (dir, name string, err error) {
	rel, err := RelPath(user, agent, id)
	if err != nil {
		return "", "", err
	}
	return filepath.Dir(filepath.Join(st.Root, rel)), filepath.Base(rel), nil
}

// RelPath is where a session's file sits under an archive's root:
// <user>/<agent>/<id>.json, every part made safe for a file system.
func RelPath(user, agent, id string) (string, error) {
	u, a, i := safeName(user), safeName(agent), safeName(id)
	if u == "" || a == "" || i == "" {
		return "", errors.New("the user, agent and session id must have letters or digits")
	}
	return filepath.Join(u, a, i+".json"), nil
}

// maxPart is the most of one message the archive takes: larger than a
// transcript's own part (8000), so a whole read fits.
const maxPart = 1 << 20

// Sum is the SHA-256 of what s says: the same conversation pushed twice,
// from the same user, has the same sum.
func Sum(s Session) string {
	c := struct {
		User  string          `json:"user"`
		Agent string          `json:"agent"`
		ID    string          `json:"id"`
		Title string          `json:"title,omitempty"`
		Start time.Time       `json:"start,omitempty"`
		Last  time.Time       `json:"last,omitempty"`
		Turns int             `json:"turns,omitempty"`
		Cut   bool            `json:"cut,omitempty"`
		Parts []sessions.Part `json:"parts"`
	}{
		User: s.User, Agent: s.Agent, ID: s.ID, Title: s.Title,
		Start: s.Start, Last: s.Last, Turns: s.Turns, Cut: s.Cut, Parts: s.Parts,
	}
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// readFile is the session a file holds.
func readFile(path string) (Session, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil {
		return Session{}, fmt.Errorf("%s: %w", path, err)
	}
	if s.Agent == "" || s.ID == "" {
		return Session{}, fmt.Errorf("%s: not an archived session", path)
	}
	return s, nil
}

func sizeOf(path string) int64 {
	if fi, err := os.Stat(path); err == nil {
		return fi.Size()
	}
	return 0
}

// safeName is s as a folder or file name: the characters Windows and Unix
// don't take in one made "_", the leading and trailing dots and spaces a
// file system would drop dropped, and ".." never. A name that had to
// change keeps a short hash of itself, so two ids that would become one
// name are still two files.
func safeName(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 0x20 || r == 0x7f:
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), ". ")
	if out == "" || out == "." || out == ".." {
		return ""
	}
	if reservedName(out) {
		out = "_" + out
	}
	if r := []rune(out); len(r) > 120 {
		out = string(r[:120])
	}
	if out != s {
		sum := sha256.Sum256([]byte(s))
		out += "-" + hex.EncodeToString(sum[:4])
	}
	return out
}

// reservedName: Windows doesn't take a file or folder named for a device.
func reservedName(s string) bool {
	base := strings.ToUpper(s)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}
