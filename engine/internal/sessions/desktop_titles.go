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

// desktopNoAccount is why a project ferry cannot land in Desktop: its Code
// tab only lists local_*.json under a signed-in <account>/<org>, and none
// of those folders is on this computer yet.
const desktopNoAccount = "Claude Desktop has no signed-in account folder yet"

// Desktop's stores, by the folders under its userData that hold their
// local_*.json records: claude-code-sessions is the Code tab's, from
// Desktop 1.1.4498 on; local-agent-mode-sessions is Cowork's, and the Code
// tab's too on older builds.
const (
	desktopCodeStore  = "claude-code-sessions"
	desktopOldStore   = "local-agent-mode-sessions"
	desktopDefaultOrg = "00000000-0000-4000-8000-000000000001"
)

// desktopSearchRoots are the data folders Desktop may keep a signed-in
// account in, on this system: the readers' list, or the platform default
// when that list is empty. Nothing here is created.
func desktopSearchRoots() []string {
	if dirs := DesktopDataDirs(); len(dirs) > 0 {
		return dirs
	}
	if d := desktopdir.Here().Data; d != "" {
		return []string{d}
	}
	return nil
}

// desktopAccountDir is the <account>/<org> Desktop's Code tab is using: the
// one Desktop's config.json names for its signed-in account, in the data
// folder it last wrote in — its Code tab makes that folder the first time it
// runs a session there, so it may not exist yet — or, with no config, a
// claude-code-sessions/<account>/<org> already holding local_*.json, or, on
// a build from before claude-code-sessions, the older
// local-agent-mode-sessions/<account>/<org> already holding records. When
// several exist, the one whose records were modified most recently. A
// folder named agentferry is not an account.
func desktopAccountDir() (string, error) {
	// The config names the account the running app reads, so it comes before
	// a Code record: agentferry's own wrong landing in another install's
	// store would otherwise keep choosing that store. A ferry writes here,
	// even when the folder is still empty; readers of what Desktop lists
	// use desktopReadAccountDirs instead.
	if dir, ok := signedInDesktopCodeDir(); ok {
		return dir, nil
	}
	if a, ok := newestDesktopAuth(desktopCodeStore); ok {
		return a.codeDir(), nil
	}
	if a, ok := newestDesktopAuth(desktopOldStore); ok {
		// A build from before claude-code-sessions kept its Code records
		// in the old store itself; that is the folder it lists from.
		return filepath.Join(a.Root, desktopOldStore, a.Account, a.Org), nil
	}
	return "", errors.New(desktopNoAccount)
}

// hasDesktopRecords says an account folder holds at least one local_*.json.
func hasDesktopRecords(dir string) bool {
	_, ok := newestLocalRecord(dir)
	return ok
}

// desktopAuth is Desktop's signed-in account, or the account folder its
// records belong to, with the data folder it lives in.
type desktopAuth struct {
	Root    string
	Account string
	Org     string
}

func (a desktopAuth) codeDir() string {
	return filepath.Join(a.Root, desktopCodeStore, a.Account, a.Org)
}

// newestDesktopAuth is the <root>/<kind>/<account>/<org> whose local_*.json
// was modified most recently.
func newestDesktopAuth(kind string) (desktopAuth, bool) {
	var best desktopAuth
	var bestAt time.Time
	found := false
	for _, root := range desktopSearchRoots() {
		base := filepath.Join(root, kind)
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
				dir := filepath.Join(base, acct.Name(), org.Name())
				at, ok := newestLocalRecord(dir)
				if !ok {
					continue
				}
				if !found || at.After(bestAt) {
					found = true
					bestAt = at
					best = desktopAuth{Root: root, Account: acct.Name(), Org: org.Name()}
				}
			}
		}
	}
	return best, found
}

// signedInDesktopAuth is the account Desktop's config.json keeps as its
// signed-in one, in the data folder Desktop last wrote in: its Code tab
// makes that folder the first time it runs a session there, so it may not
// exist yet.
func signedInDesktopAuth() (desktopAuth, bool) {
	var best desktopAuth
	var bestAt time.Time
	found := false
	for _, root := range desktopSearchRoots() {
		b, err := os.ReadFile(filepath.Join(root, "config.json"))
		if err != nil {
			continue
		}
		var cfg struct {
			Account string `json:"lastKnownAccountUuid"`
			Org     string `json:"lastActiveOrgUuid"`
		}
		if json.Unmarshal(b, &cfg) != nil || strings.TrimSpace(cfg.Account) == "" {
			continue
		}
		org := strings.TrimSpace(cfg.Org)
		if org == "" {
			org = desktopDefaultOrg
		}
		at := rootActivity(root)
		if !found || at.After(bestAt) {
			found = true
			bestAt = at
			best = desktopAuth{Root: root, Account: strings.TrimSpace(cfg.Account), Org: org}
		}
	}
	return best, found
}

// signedInDesktopCodeDir is <root>/claude-code-sessions/<account>/<org> for
// the account Desktop's config.json keeps as its signed-in one, in the data
// folder Desktop last wrote in. That is the folder its Code tab reads, made
// the first time the tab runs a session there; a folder with no records yet
// is still the right place for a ferry to leave one. A computer can keep the
// data folder of an older install beside the running one's, so the newest
// activity picks the app that is using it. Nothing is created here.
func signedInDesktopCodeDir() (string, bool) {
	if a, ok := signedInDesktopAuth(); ok {
		return a.codeDir(), true
	}
	return "", false
}

// rootActivity is when Desktop last wrote in a data folder: its config, or a
// Cowork session record. Cowork's store is Desktop's alone, while the Code
// store's mtimes can be agentferry's own writes, so those do not say which
// install is running. A folder an older install left behind is older than
// the one the running app writes.
func rootActivity(root string) time.Time {
	var newest time.Time
	if fi, err := os.Stat(filepath.Join(root, "config.json")); err == nil {
		newest = fi.ModTime()
	}
	if at, ok := newestStoreRecord(filepath.Join(root, desktopOldStore)); ok && at.After(newest) {
		newest = at
	}
	return newest
}

// newestStoreRecord is the newest local_*.json under <base>/<account>/<org>.
func newestStoreRecord(base string) (time.Time, bool) {
	accounts, err := os.ReadDir(base)
	if err != nil {
		return time.Time{}, false
	}
	var newest time.Time
	ok := false
	for _, acct := range accounts {
		if !acct.IsDir() {
			continue
		}
		orgs, err := os.ReadDir(filepath.Join(base, acct.Name()))
		if err != nil {
			continue
		}
		for _, org := range orgs {
			if !org.IsDir() {
				continue
			}
			if at, found := newestLocalRecord(filepath.Join(base, acct.Name(), org.Name())); found && (!ok || at.After(newest)) {
				newest, ok = at, true
			}
		}
	}
	return newest, ok
}

func newestLocalRecord(dir string) (time.Time, bool) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}, false
	}
	var best time.Time
	ok := false
	for _, e := range ents {
		if !localSessionFile(e.Name(), e.IsDir()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if !ok || info.ModTime().After(best) {
			ok = true
			best = info.ModTime()
		}
	}
	return best, ok
}

func localSessionFile(name string, dir bool) bool {
	return !dir && strings.HasPrefix(name, "local_") && strings.HasSuffix(name, ".json")
}

func desktopLocalName(dir string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(dir)))
	return "local_" + hex.EncodeToString(sum[:8]) + ".json"
}

// DesktopProjectFile is the local_*.json a project ferry writes for dir,
// inside the signed-in account folder Desktop already lists. Empty when
// that folder does not exist yet.
func DesktopProjectFile(dir string) string {
	account, err := desktopAccountDir()
	if err != nil {
		return ""
	}
	return filepath.Join(account, desktopLocalName(dir))
}

// claudeJSONLExists says id is a Claude Code session file under
// ~/.claude/projects (or CLAUDE_CONFIG_DIR). A hash with no such file is
// not a cliSessionId.
func claudeJSONLExists(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, `/\:`) {
		return false
	}
	matches, err := filepath.Glob(filepath.Join(ClaudeDir(), "projects", "*", id+".jsonl"))
	return err == nil && len(matches) > 0
}

// desktopRecordName is the file Desktop lists for one carried conversation
// when cliID is that conversation's Claude Code jsonl, and otherwise the
// one folder record used when no conversation was written.
func desktopRecordName(dir, cliID string) string {
	if cliID != "" && claudeJSONLExists(cliID) {
		return "local_" + cliID + ".json"
	}
	return desktopLocalName(dir)
}

// DesktopLinkedIDs are the cliSessionIds in the signed-in account folder
// whose cwd is dir and whose Claude Code jsonl is still on disk.
func DesktopLinkedIDs(dir string) []string {
	account, err := desktopAccountDir()
	if err != nil {
		return nil
	}
	ents, err := os.ReadDir(account)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !localSessionFile(e.Name(), e.IsDir()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(account, e.Name()))
		if err != nil {
			continue
		}
		var rec struct {
			CLI    string `json:"cliSessionId"`
			Cwd    string `json:"cwd"`
			Origin string `json:"originCwd"`
		}
		if json.Unmarshal(b, &rec) != nil || rec.CLI == "" || !claudeJSONLExists(rec.CLI) {
			continue
		}
		folder := rec.Cwd
		if folder == "" {
			folder = rec.Origin
		}
		if desktopPathsEqual(folder, dir) {
			out = append(out, rec.CLI)
		}
	}
	return out
}

// DesktopFerryFiles are the Desktop records a ferry of dir should undo:
// one file per carried conversation id, or the single folder record when
// no conversation was written. Other records in the account folder are
// left out.
func DesktopFerryFiles(dir string, ids []string) []string {
	account, err := desktopAccountDir()
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if seen[p] {
			return
		}
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, id := range ids {
		if id == "" || strings.ContainsAny(id, `/\:`) {
			continue
		}
		add(filepath.Join(account, "local_"+id+".json"))
	}
	if len(out) == 0 {
		add(filepath.Join(account, desktopLocalName(dir)))
	}
	return out
}

// WriteDesktopProject writes a Code-tab session record into the signed-in
// account folder, then reads that same folder back. A carried conversation
// is its own file, named from the Claude Code jsonl id, and cliSessionId
// points at that jsonl. A ferry with no conversation writes one folder
// record and leaves cliSessionId unset. A record that already points at a
// jsonl is not overwritten by a folder record. The signed-in account's Code
// folder is made when Desktop has not run a session there yet; no other
// folder is invented.
func WriteDesktopProject(dir, title, cliID string) (string, error) {
	account, err := desktopAccountDir()
	if err != nil {
		return "", err
	}
	if !claudeJSONLExists(cliID) {
		cliID = ""
	}
	path := filepath.Join(account, desktopRecordName(dir, cliID))
	if cliID == "" {
		if b, err := os.ReadFile(path); err == nil {
			var existing struct {
				CLI string `json:"cliSessionId"`
			}
			if json.Unmarshal(b, &existing) == nil && existing.CLI != "" && claudeJSONLExists(existing.CLI) {
				return path, nil
			}
		}
	}
	id := strings.TrimSuffix(filepath.Base(path), ".json")
	if title == "" {
		title = filepath.Base(dir)
	}
	rec := codeRecord(newestCodeSample(account), id, cliID, dir, title, time.Now().UTC())
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(account, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		return "", err
	}
	if !desktopAccountLists(account, dir) {
		return "", errors.New("Claude Desktop's session record does not list this folder")
	}
	desktopTitles.Lock()
	desktopTitles.names = nil
	desktopTitles.Unlock()
	return path, nil
}

// newestCodeSample is the newest local_*.json in dir that is a Code record
// (it has cwd). A folder of only Cowork records still returns the newest
// file, so a timestamp can follow that file's type.
func newestCodeSample(dir string) map[string]json.RawMessage {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var best map[string]json.RawMessage
	var bestAt time.Time
	bestCode := false
	for _, e := range ents {
		if !localSessionFile(e.Name(), e.IsDir()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(b, &m) != nil || len(m) == 0 {
			continue
		}
		code := len(m["cwd"]) > 0 || len(m["originCwd"]) > 0
		if best == nil || (code && !bestCode) || (code == bestCode && info.ModTime().After(bestAt)) {
			best, bestAt, bestCode = m, info.ModTime(), code
		}
	}
	return best
}

// codeRecord is a Code-tab session: sessionId, cliSessionId when a jsonl
// exists, cwd, originCwd, createdAt, lastActivityAt, isArchived, title.
// Timestamps follow the type already used in this account folder. Cowork's
// userSelectedFolders is not written.
func codeRecord(sample map[string]json.RawMessage, sessionID, cliID, dir, title string, now time.Time) map[string]any {
	cwd := filepath.Clean(dir)
	if raw := sample["cwd"]; len(raw) > 0 {
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.Contains(s, `\`) && !strings.Contains(s, "/") {
			cwd = strings.ReplaceAll(cwd, "/", `\`)
		}
	}
	rec := map[string]any{
		// recordKind is what Desktop's own Code-tab writer puts on every
		// record it makes; a build that reads only its own kind then takes
		// this one too. A build that predates the field ignores it.
		"recordKind":     "ccd",
		"sessionId":      sessionID,
		"cwd":            cwd,
		"originCwd":      cwd,
		"createdAt":      stampLike(sample["createdAt"], now),
		"lastActivityAt": stampLike(sample["lastActivityAt"], now),
		// indexedAt and titleSetAtMs are the writer's too: the app marks a
		// title it should keep, and when the record was last indexed. A
		// build without them ignores the extra keys.
		"indexedAt":    stampLike(sample["indexedAt"], now),
		"titleSetAtMs": now.UnixMilli(),
		"isArchived":   false,
		"title":        title,
	}
	if cliID != "" {
		rec["cliSessionId"] = cliID
	}
	return rec
}

func stampLike(raw json.RawMessage, now time.Time) any {
	if len(raw) == 0 || string(raw) == "null" {
		return now.UnixMilli()
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return now.UTC().Format(time.RFC3339Nano)
	}
	return now.UnixMilli()
}

// DesktopListedProjects are the folders Claude Desktop's Code tab lists as
// projects: cwd (or originCwd) of a Code record, or a folder the user gave
// a Cowork session in userSelectedFolders. Its transcript's cwd is the
// session's sandbox under the store, not the folder the user picked; that
// one is in the record. Records in a folder named agentferry are not this
// list.
func DesktopListedProjects() []string {
	return desktopProjects().paths()
}

// DesktopProjectNames are the names Desktop shows each of those folders
// by (folderMountNames, else the folder's own name).
func DesktopProjectNames() map[string]string { return desktopProjects().names }

type desktopProjectList struct {
	paths_ []string
	names  map[string]string
}

func (l desktopProjectList) paths() []string { return l.paths_ }

func desktopProjects() desktopProjectList {
	out := desktopProjectList{names: map[string]string{}}
	seen := map[string]bool{}
	add := func(folder, name string) {
		if folder == "" || coworkSandbox(folder) {
			return
		}
		key := filepath.Clean(folder)
		if seen[key] {
			return
		}
		seen[key] = true
		out.paths_ = append(out.paths_, folder)
		if name == "" {
			name = filepath.Base(folder)
		}
		out.names[key] = name
	}
	for _, dir := range desktopReadAccountDirs() {
		list := desktopProjectsIn(dir)
		for _, p := range list.paths() {
			add(p, list.names[filepath.Clean(p)])
		}
	}
	// Desktop's Projects sidebar reads its spaces, not the session records:
	// a folder registered as a project is listed even with no session yet.
	for _, file := range desktopSpaceFiles() {
		_, spaces, err := readDesktopSpaces(file)
		if err != nil {
			continue
		}
		for _, raw := range spaces {
			e := desktopSpaceEntryOf(raw)
			if e.CCD != "" {
				add(e.CCD, e.Name)
			}
			for _, f := range e.Folders {
				add(f.Path, e.Name)
			}
		}
	}
	return out
}

// desktopReadAccountDirs are the account folders whose records Desktop's Code
// tab and Cowork list: the signed-in one first, then every store with a
// local_*.json record in the data folders on this computer. An older
// install's store can hold the records while config.json names the new
// one; a reader must not lose those projects.
func desktopReadAccountDirs() []string {
	var out []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" || seen[filepath.Clean(dir)] {
			return
		}
		seen[filepath.Clean(dir)] = true
		out = append(out, dir)
	}
	if dir, ok := signedInDesktopCodeDir(); ok && hasDesktopRecords(dir) {
		add(dir)
	}
	if account, err := desktopAccountDir(); err == nil && hasDesktopRecords(account) {
		add(account)
	}
	for _, root := range desktopSearchRoots() {
		for _, kind := range desktopSessionKinds {
			base := filepath.Join(root, kind)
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
					dir := filepath.Join(base, acct.Name(), org.Name())
					if _, ok := newestLocalRecord(dir); ok {
						add(dir)
					}
				}
			}
		}
	}
	return out
}

func projectsInAccount(dir string) []string {
	return desktopProjectsIn(dir).paths()
}

func desktopProjectsIn(dir string) desktopProjectList {
	out := desktopProjectList{names: map[string]string{}}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, e := range ents {
		if !localSessionFile(e.Name(), e.IsDir()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var rec struct {
			Cwd     string            `json:"cwd"`
			Origin  string            `json:"originCwd"`
			Folders []string          `json:"userSelectedFolders"`
			Mounts  map[string]string `json:"folderMountNames"`
		}
		if json.Unmarshal(b, &rec) != nil {
			continue
		}
		add := func(folder, name string) {
			if folder == "" || coworkSandbox(folder) || seen[filepath.Clean(folder)] {
				return
			}
			seen[filepath.Clean(folder)] = true
			out.paths_ = append(out.paths_, folder)
			if name == "" {
				name = rec.Mounts[folder]
			}
			if name == "" {
				name = filepath.Base(folder)
			}
			out.names[filepath.Clean(folder)] = name
		}
		folder := rec.Cwd
		if folder == "" {
			folder = rec.Origin
		}
		add(folder, rec.Mounts[folder])
		for _, f := range rec.Folders {
			add(f, rec.Mounts[f])
		}
	}
	return out
}

func desktopAccountLists(account, dir string) bool {
	for _, folder := range projectsInAccount(account) {
		if desktopPathsEqual(folder, dir) {
			return true
		}
	}
	return false
}

// desktopPathsEqual is one folder on the system Desktop is running on.
// Windows accepts either separator, and Windows and macOS keep case as the
// writer left it.
func desktopPathsEqual(a, b string) bool {
	if a == b || filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	if desktopdir.OS != "windows" && desktopdir.OS != "darwin" {
		return false
	}
	norm := func(p string) string {
		p = strings.ReplaceAll(p, `\`, "/")
		return strings.ToLower(filepath.Clean(p))
	}
	return norm(a) == norm(b)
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
		(strings.HasSuffix(p, "/host-cwd") || strings.Contains(p, "/host-cwd/") ||
			strings.HasSuffix(p, "/outputs") || strings.Contains(p, "/outputs/")) ||
		desktopEmptyCwd(p)
}

// desktopEmptyCwd is the placeholder cwd Desktop 2.7032's Cowork
// transcripts write when the sandbox remaps its working directory. It is
// not a folder the user works in: the folder they picked is in the record.
func desktopEmptyCwd(p string) bool {
	if desktopdir.OS == "windows" {
		return false
	}
	return filepath.Clean(strings.ReplaceAll(p, `\`, "/")) == "/private/var/empty" ||
		filepath.Clean(strings.ReplaceAll(p, `\`, "/")) == "/var/empty"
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
