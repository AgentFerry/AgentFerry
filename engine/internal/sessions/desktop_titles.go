package sessions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/agentferry/agentferry/engine/internal/desktopdir"
	"github.com/agentferry/agentferry/engine/internal/filememo"
)

// desktopTitle is what a Desktop session record (local_<id>.json) says of
// its name and the CLI ids it ran under, in Desktop's own field names
// (Claude.app 2.7032's LocalSessionManager): its live handles are
// cliSessionId and unarchivedCliSessionId, its lineage preClearCliSessionId
// and priorCliSessionIds, and a record with no cliSessionId runs under its
// sessionId without "local_". A Cowork session also names the folders the
// user gave it (userSelectedFolders) and the name Desktop shows each by in
// the session (folderMountNames): its transcript's cwd is the session's own
// sandbox, not a folder the user works in.
type desktopTitle struct {
	Session    string            `json:"sessionId"`
	CLI        string            `json:"cliSessionId"`
	Unarchived string            `json:"unarchivedCliSessionId"`
	PreClear   string            `json:"preClearCliSessionId"`
	Prior      []string          `json:"priorCliSessionIds"`
	Title      string            `json:"title"`
	Folders    []string          `json:"userSelectedFolders"`
	Mounts     map[string]string `json:"folderMountNames"`
}

// DesktopProject is the folder a Desktop session was given, as the app shows
// it: the first folder the user picked for it, and the name Desktop gives
// that folder in the session (its mount name; the folder's own name when it
// has none).
type DesktopProject struct {
	Cwd  string
	Name string
}

var desktopTitles struct {
	sync.Mutex
	at      time.Time
	names   map[string]string         // CLI id → name; "" when its owners disagree
	folders map[string]DesktopProject // CLI id → its folder; absent when its owners disagree or it had none
	last    map[string]desktopTitle   // metadata file → its last parse that read
	scans   int                       // how many times the files were looked at, for tests
}

// desktopTitlesHeld is how long the names read stand before the files are
// looked at again: assemble asks once per Desktop session, and a list of a
// few hundred of them would otherwise stat every metadata file each time.
// A rename in Desktop shows within it. Tests set it to 0.
var desktopTitlesHeld = time.Second

// DesktopTitles reads Code and Cowork names from Desktop's local metadata,
// even when the CLI transcript is absent. Only IDs explicitly recorded there
// are named; prior CLI runs keep their own usage identity and share the name.
func DesktopTitles(ids []string) map[string]string {
	out := map[string]string{}
	if len(ids) == 0 {
		return out
	}
	desktopTitles.Lock()
	defer desktopTitles.Unlock()
	if desktopTitles.names == nil || time.Since(desktopTitles.at) >= desktopTitlesHeld {
		scanDesktopTitles()
	}
	for _, id := range ids {
		if name := desktopTitles.names[id]; name != "" {
			out[id] = name
		}
	}
	return out
}

// DesktopProjects reads, for the given CLI ids, the folder each Desktop
// session was given, as the app shows it. A session the user gave no folder
// is absent, as are its prior runs' ids that no record named a folder for.
func DesktopProjects(ids []string) map[string]DesktopProject {
	out := map[string]DesktopProject{}
	if len(ids) == 0 {
		return out
	}
	desktopTitles.Lock()
	defer desktopTitles.Unlock()
	if desktopTitles.names == nil || time.Since(desktopTitles.at) >= desktopTitlesHeld {
		scanDesktopTitles()
	}
	for _, id := range ids {
		if p, ok := desktopTitles.folders[id]; ok && p.Cwd != "" {
			out[id] = p
		}
	}
	return out
}

// desktopFerryRoot is the Desktop data folder a ferry record is written in:
// the first folder Desktop's readers walk, or the platform default when
// none has been created yet.
func desktopFerryRoot() string {
	if dirs := DesktopDataDirs(); len(dirs) > 0 && dirs[0] != "" {
		return dirs[0]
	}
	return desktopdir.Here().Data
}

// DesktopProjectFile is the local_*.json a project ferry writes for dir.
// Desktop lists the folder from userSelectedFolders in that record.
func DesktopProjectFile(dir string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(dir)))
	id := hex.EncodeToString(sum[:8])
	return filepath.Join(desktopFerryRoot(), "claude-code-sessions", "agentferry", "org", "local_"+id+".json")
}

// WriteDesktopProject writes the session record Desktop already reads, then
// reads it back. cliID is the Claude Code session id when there is one.
func WriteDesktopProject(dir, title, cliID string) (string, error) {
	path := DesktopProjectFile(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	id := strings.TrimSuffix(filepath.Base(path), ".json")
	if cliID == "" {
		cliID = strings.TrimPrefix(id, "local_")
	}
	if title == "" {
		title = filepath.Base(dir)
	}
	rec := desktopTitle{
		Session: id, CLI: cliID, Title: title,
		Folders: []string{dir},
		Mounts:  map[string]string{dir: filepath.Base(dir)},
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		return "", err
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var back desktopTitle
	if json.Unmarshal(got, &back) != nil || !desktopFolderListed(back.Folders, dir) {
		return "", errors.New("Claude Desktop's session record does not list this folder")
	}
	desktopTitles.Lock()
	desktopTitles.names = nil
	desktopTitles.Unlock()
	return path, nil
}

func desktopFolderListed(folders []string, dir string) bool {
	for _, f := range folders {
		if f == dir || filepath.Clean(f) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

// DesktopListedProjects are the folders named in Desktop's own session
// records (userSelectedFolders), on every data folder it uses.
func DesktopListedProjects() []string {
	var out []string
	seen := map[string]bool{}
	for _, root := range DesktopDataDirs() {
		for _, kind := range desktopSessionKinds {
			for _, path := range coworkPaths(filepath.Join(root, kind), "local_*.json", 1, 5) {
				b, err := os.ReadFile(path)
				if err != nil {
					continue
				}
				var d desktopTitle
				if json.Unmarshal(b, &d) != nil {
					continue
				}
				for _, folder := range d.Folders {
					if folder == "" || seen[filepath.Clean(folder)] {
						continue
					}
					seen[filepath.Clean(folder)] = true
					out = append(out, folder)
				}
			}
		}
	}
	return out
}

// desktopSessionKinds are the folders under Desktop's userData that hold its
// Code and Cowork sessions: local-agent-mode-sessions up to Desktop
// 1.1.4498, claude-code-sessions from it on (the update moved the records
// without moving the old ones). Both are read; a build that writes one
// leaves the other's sessions to be listed as they were.
var desktopSessionKinds = []string{"claude-code-sessions", "local-agent-mode-sessions"}

// coworkSandbox is a path inside the per-session sandbox Desktop gives a
// Cowork conversation: its transcript records that as the cwd, with the
// folder the user picked mounted beside it.
func coworkSandbox(p string) bool {
	p = strings.ReplaceAll(p, `\`, "/")
	inStore := false
	for _, kind := range desktopSessionKinds {
		if strings.Contains(p, "/"+kind+"/") {
			inStore = true
			break
		}
	}
	return inStore &&
		(strings.HasSuffix(p, "/host-cwd") || strings.Contains(p, "/host-cwd/"))
}

// scanDesktopTitles rebuilds the names; the caller holds desktopTitles.
// A file that is there but can't be read or parsed (Desktop midway through
// writing it) is unknown, not unnamed: its last parse stands. A file gone
// takes its names with it.
func scanDesktopTitles() {
	desktopTitles.scans++
	names, ranks := map[string]string{}, map[string]int{}
	// A current ID takes precedence over a prior ID. Conflicting owners of
	// the same rank leave the name unknown instead of picking a profile.
	add := func(id, name string, rank int) {
		if id == "" || rank < ranks[id] {
			return
		}
		if rank > ranks[id] {
			ranks[id], names[id] = rank, name
		} else if names[id] != name {
			names[id] = ""
		}
	}
	folders, folderRanks := map[string]DesktopProject{}, map[string]int{}
	// The same precedence for the folder: two records of one rank that name
	// different folders leave it unknown, not one profile's folder. A record
	// that names none at a rank above the rest clears it.
	addFolder := func(id string, p DesktopProject, rank int) {
		if id == "" || rank < folderRanks[id] {
			return
		}
		if rank > folderRanks[id] {
			folderRanks[id] = rank
			if p.Cwd == "" {
				delete(folders, id)
			} else {
				folders[id] = p
			}
		} else if folders[id] != p {
			delete(folders, id)
		}
	}
	last := map[string]desktopTitle{}
	for _, dir := range DesktopDataDirs() {
		for _, kind := range desktopSessionKinds {
			paths := coworkPaths(filepath.Join(dir, kind), "local_*.json", 1, 5)
			for _, path := range paths {
				info, err := os.Stat(path)
				if err != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
					continue
				}
				d, err := filememo.Read("session desktop title", path, func(b []byte) (desktopTitle, error) {
					var d desktopTitle
					err := json.Unmarshal(b, &d)
					d.Title = title(d.Title)
					return d, err
				})
				if err != nil {
					old, ok := desktopTitles.last[path]
					if !ok || errors.Is(err, fs.ErrNotExist) {
						continue
					}
					d = old
				}
				last[path] = d
				var folder DesktopProject
				if len(d.Folders) > 0 {
					folder.Cwd = d.Folders[0]
					folder.Name = d.Mounts[folder.Cwd]
					if folder.Name == "" {
						folder.Name = filepath.Base(folder.Cwd)
					}
				}
				stem := strings.TrimPrefix(d.Session, "local_")
				if d.CLI == "" && stem != d.Session {
					add(stem, d.Title, 2)
					addFolder(stem, folder, 2)
				} else if stem != d.Session {
					add(stem, d.Title, 1)
					addFolder(stem, folder, 1)
				}
				add(d.CLI, d.Title, 2)
				addFolder(d.CLI, folder, 2)
				add(d.Unarchived, d.Title, 2)
				addFolder(d.Unarchived, folder, 2)
				add(d.PreClear, d.Title, 1)
				addFolder(d.PreClear, folder, 1)
				for _, id := range d.Prior {
					add(id, d.Title, 1)
					addFolder(id, folder, 1)
				}
			}
		}
	}
	desktopTitles.names, desktopTitles.folders, desktopTitles.last, desktopTitles.at = names, folders, last, time.Now()
}
