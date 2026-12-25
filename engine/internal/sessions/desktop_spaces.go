package sessions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Claude Desktop's Projects sidebar (and the project a Code folder is
// opened under) reads the account's projects from spaces.json under
// <userData>/local-agent-mode-sessions/<account8>/<org8>/. Its Code tab's
// claude-code-sessions records only list a session; a folder whose sessions
// were ferried there without a space does not show up as a project in
// Desktop itself. A ferry to Desktop therefore registers one space for the
// folder, reusing a space the user already made.
const desktopSpacesName = "spaces.json"

// shortDesktopID is Desktop's shard for local-agent-mode-sessions: the
// first eight hex digits of a UUID, lower case; any other name stays as it
// is (Desktop's qS).
func shortDesktopID(id string) string {
	id = strings.TrimSpace(id)
	if isDesktopUUID(id) {
		return strings.ToLower(id[:8])
	}
	return id
}

func isDesktopUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}

// spacesDir is the local-agent-mode-sessions folder Desktop keeps the
// signed-in account's Cowork records and Projects (spaces.json) in. An
// install that already has a full-id folder keeps using it; a fresh one
// uses the short shard Desktop makes by default.
func (a desktopAuth) spacesDir() string {
	base := filepath.Join(a.Root, desktopOldStore)
	short := filepath.Join(base, shortDesktopID(a.Account), shortDesktopID(a.Org))
	full := filepath.Join(base, a.Account, a.Org)
	for _, p := range []string{short, full} {
		if fi, err := os.Stat(filepath.Join(p, desktopSpacesName)); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	for _, p := range []string{short, full} {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return short
}

// desktopAccountForSpaces is the signed-in Desktop account, or, without a
// config naming one, the account folder whose records Desktop already has.
func desktopAccountForSpaces() (desktopAuth, error) {
	if a, ok := signedInDesktopAuth(); ok {
		return a, nil
	}
	if a, ok := newestDesktopAuth(desktopCodeStore); ok {
		return a, nil
	}
	if a, ok := newestDesktopAuth(desktopOldStore); ok {
		return a, nil
	}
	return desktopAuth{}, errors.New(desktopNoAccount)
}

// desktopSpaceFiles are the spaces.json lists on this computer: the
// signed-in one first, then every local-agent-mode-sessions account
// folder that has one.
func desktopSpaceFiles() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = filepath.Clean(p)
		if seen[p] {
			return
		}
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			seen[p] = true
			out = append(out, p)
		}
	}
	if a, ok := signedInDesktopAuth(); ok {
		add(filepath.Join(a.spacesDir(), desktopSpacesName))
	}
	for _, root := range desktopSearchRoots() {
		base := filepath.Join(root, desktopOldStore)
		accounts, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, acct := range accounts {
			if !acct.IsDir() || acct.Name() == "agentferry" || strings.HasPrefix(acct.Name(), ".") {
				continue
			}
			orgs, err := os.ReadDir(filepath.Join(base, acct.Name()))
			if err != nil {
				continue
			}
			for _, org := range orgs {
				if !org.IsDir() || strings.HasPrefix(org.Name(), ".") {
					continue
				}
				add(filepath.Join(base, acct.Name(), org.Name(), desktopSpacesName))
			}
		}
	}
	return out
}

// desktopSpaceEntry is the part of a space this package reads: its id, its
// name, its code folder and the folders the user gave it. Desktop's own
// fields (instructions, links, projects, migration, ...) are left in the
// file untouched.
type desktopSpaceEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	CCD     string `json:"ccdFolderPath"`
	Folders []struct {
		Path string `json:"path"`
	} `json:"folders"`
}

func readDesktopSpaces(file string) (map[string]json.RawMessage, []map[string]json.RawMessage, error) {
	root := map[string]json.RawMessage{}
	b, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return root, nil, nil
		}
		return nil, nil, err
	}
	if len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &root); err != nil {
			return nil, nil, err
		}
	}
	var spaces []map[string]json.RawMessage
	if raw, ok := root["spaces"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &spaces); err != nil {
			return nil, nil, err
		}
	}
	return root, spaces, nil
}

func writeDesktopSpaces(file string, root map[string]json.RawMessage, spaces []map[string]json.RawMessage) error {
	list := make([]any, len(spaces))
	for i := range spaces {
		list[i] = spaces[i]
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	root["spaces"] = raw
	b, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := file + ".agentferry.tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func desktopSpaceEntryOf(raw map[string]json.RawMessage) desktopSpaceEntry {
	var e desktopSpaceEntry
	b, err := json.Marshal(raw)
	if err != nil {
		return e
	}
	if json.Unmarshal(b, &e) != nil {
		return desktopSpaceEntry{}
	}
	return e
}

func spaceHoldsDir(e desktopSpaceEntry, dir string) bool {
	if e.CCD != "" && desktopPathsEqual(e.CCD, dir) {
		return true
	}
	for _, f := range e.Folders {
		if f.Path != "" && desktopPathsEqual(f.Path, dir) {
			return true
		}
	}
	return false
}

// DesktopSpaceOf returns the id of the Claude Desktop project (a Space)
// whose folder or code folder is dir, and the spaces.json list holding it.
// Empty when Desktop has no project for the folder.
func DesktopSpaceOf(dir string) (id, file string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", ""
	}
	for _, f := range desktopSpaceFiles() {
		_, spaces, err := readDesktopSpaces(f)
		if err != nil {
			continue
		}
		for _, raw := range spaces {
			e := desktopSpaceEntryOf(raw)
			if e.ID != "" && spaceHoldsDir(e, dir) {
				return e.ID, f
			}
		}
	}
	return "", ""
}

// DesktopSpaceID is the id of the Desktop project holding dir, or "" when
// Desktop's Projects list has no project for it.
func DesktopSpaceID(dir string) string {
	id, _ := DesktopSpaceOf(dir)
	return id
}

// EnsureDesktopSpace registers dir as a project in Claude Desktop's
// Projects list, with the folder and its Code folder set to dir. The
// project is written starred, as Desktop's own Projects page makes one, so
// Desktop pins it under Pinned in the sidebar; Desktop reads it on start.
// A project already holding the folder is reused and left as the user made
// it. It returns the space id, whether this call created it, and the
// spaces.json written; the list is read back before it succeeds.
func EnsureDesktopSpace(dir, name string) (id string, created bool, err error) {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if strings.TrimSpace(dir) == "" || dir == "." {
		return "", false, errors.New("no project folder to add to Claude Desktop")
	}
	a, err := desktopAccountForSpaces()
	if err != nil {
		return "", false, err
	}
	file := filepath.Join(a.spacesDir(), desktopSpacesName)
	root, spaces, err := readDesktopSpaces(file)
	if err != nil {
		return "", false, fmt.Errorf("Claude Desktop's project list could not be read: %w", err)
	}
	for _, raw := range spaces {
		e := desktopSpaceEntryOf(raw)
		if e.ID != "" && spaceHoldsDir(e, dir) {
			return e.ID, false, nil
		}
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(dir)
	}
	now := time.Now().UnixMilli()
	id = uuid.NewString()
	entry := map[string]any{
		"id":            id,
		"name":          name,
		"folders":       []any{map[string]any{"path": dir}},
		"projects":      []any{},
		"links":         []any{},
		"ccdFolderPath": dir,
		"origin":        "user",
		// Desktop pins a project in the sidebar by its isStarred flag:
		// a project made in Desktop's own Projects page is starred there,
		// and one written here without it lands only in the Projects page,
		// not under Pinned where the user looks for their projects.
		"isStarred": true,
		"createdAt": now,
		"updatedAt": now,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return "", false, err
	}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &raw); err != nil {
		return "", false, err
	}
	spaces = append(spaces, raw)
	if err := writeDesktopSpaces(file, root, spaces); err != nil {
		return "", false, err
	}
	_, check, err := readDesktopSpaces(file)
	if err != nil {
		return "", false, err
	}
	for _, r := range check {
		if e := desktopSpaceEntryOf(r); e.ID == id && spaceHoldsDir(e, dir) {
			return id, true, nil
		}
	}
	return "", false, errors.New("Claude Desktop's project list does not show the project just added")
}

// StarDesktopSpace marks one Desktop project as starred in spaces.json, so
// Desktop lists it under Pinned in the sidebar as well as in Projects.
// Desktop reads isStarred when it loads spaces.json, and syncs it into its
// own starred list, so the pin shows on the next start. A project that is
// already starred, or an id that is not in the file, is left alone and
// changed is false.
func StarDesktopSpace(file, id string) (changed bool, err error) {
	if file == "" || id == "" {
		return false, nil
	}
	root, spaces, err := readDesktopSpaces(file)
	if err != nil {
		return false, err
	}
	found := false
	for _, raw := range spaces {
		if desktopSpaceEntryOf(raw).ID != id {
			continue
		}
		found = true
		var starred bool
		if b, ok := raw["isStarred"]; ok && json.Unmarshal(b, &starred) == nil && starred {
			return false, nil
		}
		raw["isStarred"] = json.RawMessage("true")
		break
	}
	if !found {
		return false, nil
	}
	if err := writeDesktopSpaces(file, root, spaces); err != nil {
		return false, err
	}
	_, check, err := readDesktopSpaces(file)
	if err != nil {
		return false, err
	}
	for _, raw := range check {
		if desktopSpaceEntryOf(raw).ID != id {
			continue
		}
		var starred bool
		return raw["isStarred"] != nil && json.Unmarshal(raw["isStarred"], &starred) == nil && starred, nil
	}
	return false, nil
}

// RemoveDesktopSpace takes one project back out of a Desktop project
// list. Only the space with this id is removed; other projects, other
// keys and the file itself (when no project is left) are left as they are.
func RemoveDesktopSpace(file, id string) error {
	if file == "" || id == "" {
		return nil
	}
	root, spaces, err := readDesktopSpaces(file)
	if err != nil {
		return err
	}
	keep := make([]map[string]json.RawMessage, 0, len(spaces))
	removed := false
	for _, s := range spaces {
		if e := desktopSpaceEntryOf(s); e.ID == id {
			removed = true
			continue
		}
		keep = append(keep, s)
	}
	if !removed {
		return nil
	}
	return writeDesktopSpaces(file, root, keep)
}
