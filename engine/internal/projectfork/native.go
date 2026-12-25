package projectfork

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/sessions"
	_ "github.com/agentferry/agentferry/engine/internal/sqlitedb"
)

// A ferry's own writer and its own parser agreeing is not proof that the
// target agent lists what was written. nativeVisible reads the lists the
// target's UI draws from through the sessions package's readers, which
// were written against those agents' real stores, and through SQLite for
// Codex's catalog. Three of them are the ones a ferry between Claude
// Desktop, Claude Code and Codex needs most:
//
//   claude-desktop — the signed-in account's Projects (spaces.json) and the
//                    Code tab's local_*.json records;
//   claude         — the projects map of ~/.claude.json, and the jsonl the
//                    carried conversation lives in;
//   codex          — the app's local_thread_catalog and the app-server's
//                    threads table (not config.toml's [projects]);
//
// A failed read is unknown, not "not listed": the error goes back to the
// caller, and the ferry's step says so instead of claiming a success.

// nativeRead is what an independent reader found: which lists name the
// thread or folder, and the reasons one does not.
type nativeRead struct {
	verdict string
	notes   []string
}

// nativeVisible reads the target's own lists for a ferry of dir. ids are
// the conversations this ferry wrote, so Codex's app list can be checked
// for the threads themselves, not just the folder.
func nativeVisible(home, agent, dir string, ids []string) (nativeRead, error) {
	switch agent {
	case "claude-desktop":
		return desktopNative(dir, ids)
	case "claude":
		return claudeNative(home, dir, ids)
	case "codex":
		// CodexDirs reads $CODEX_HOME and the other homes itself; the
		// app's databases live beside the rollouts, not under Request.Home.
		return codexNative("", dir, ids)
	default:
		// Agents outside the three carry a list file of their own or a
		// file in the folder that readFolderProject read back. There is no
		// second, independent list to confirm here.
		return nativeRead{verdict: nativeConfirmed}, nil
	}
}

func desktopNative(dir string, ids []string) (nativeRead, error) {
	projects := sessions.DesktopListedProjects()
	found := false
	for _, p := range projects {
		if sameProjectPath(p, dir) {
			found = true
			break
		}
	}
	if !found {
		return nativeRead{verdict: nativeNone, notes: []string{"Claude Desktop's signed-in account folder does not list this folder"}}, nil
	}
	// Desktop's Projects sidebar draws from the account's projects
	// (spaces.json); Code session records alone only show it in the Code
	// tab, never as a project in the app itself.
	if sessions.DesktopSpaceID(dir) == "" {
		return nativeRead{verdict: nativePartial, notes: []string{"Claude Desktop's Projects list has no project for this folder; only its Code tab sessions name it"}}, nil
	}
	linked := sessions.DesktopLinkedIDs(dir)
	if len(ids) == 0 {
		return nativeRead{verdict: nativeConfirmed}, nil
	}
	have := map[string]bool{}
	for _, id := range linked {
		have[id] = true
	}
	var missing []string
	for _, id := range ids {
		if !have[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return nativeRead{verdict: nativePartial, notes: []string{fmt.Sprintf("Claude Desktop's Code tab does not link %d carried conversation(s) to a Claude Code jsonl", len(missing))}}, nil
	}
	return nativeRead{verdict: nativeConfirmed}, nil
}

func claudeNative(home, dir string, ids []string) (nativeRead, error) {
	path, ok := officialPath(home, "claude")
	if !ok {
		return nativeRead{verdict: nativeNone, notes: []string{"Claude Code's config folder is not known"}}, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nativeRead{verdict: nativeNone, notes: []string{"Claude Code's .claude.json does not list this folder yet"}}, nil
		}
		return nativeRead{}, err
	}
	var m struct {
		Projects map[string]struct {
			Trusted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nativeRead{}, err
	}
	trusted := false
	for p, e := range m.Projects {
		if e.Trusted && sameProjectPath(p, dir) {
			trusted = true
			break
		}
	}
	if !trusted {
		return nativeRead{verdict: nativeNone, notes: []string{"Claude Code has not accepted this folder as a trusted project"}}, nil
	}
	if len(ids) == 0 {
		return nativeRead{verdict: nativeConfirmed}, nil
	}
	var missing []string
	for _, id := range ids {
		matches, err := filepath.Glob(filepath.Join(sessions.ClaudeDir(), "projects", "*", id+".jsonl"))
		if err != nil {
			return nativeRead{}, err
		}
		if len(matches) == 0 {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return nativeRead{verdict: nativePartial, notes: []string{fmt.Sprintf("Claude Code has no jsonl for %d carried conversation(s)", len(missing))}}, nil
	}
	return nativeRead{verdict: nativeConfirmed}, nil
}

func codexNative(home, dir string, ids []string) (nativeRead, error) {
	catalogs, states := sessions.CodexNativeLists()
	if len(catalogs) == 0 && len(states) == 0 {
		// A Codex CLI with no desktop app has no database to write. Its
		// own list is the [projects] table of config.toml and the rollout
		// files, both of which this ferry wrote and read back.
		return nativeRead{verdict: nativeConfirmed, notes: []string{"Codex CLI: no app catalog here; its config.toml project list was read back"}}, nil
	}
	if len(ids) == 0 {
		// A project ferry with no conversations still has to be in the
		// app's catalog under this cwd for its project list to show it.
		if len(catalogs) == 0 {
			return nativeRead{verdict: nativeNone, notes: []string{"this Codex has no app catalog to list a project in"}}, nil
		}
		found, err := codexCatalogCWD(catalogs[0], dir)
		if err != nil {
			return nativeRead{}, err
		}
		if !found {
			return nativeRead{verdict: nativePartial, notes: []string{"Codex's app catalog has no thread in this folder"}}, nil
		}
		return nativeRead{verdict: nativeConfirmed}, nil
	}
	var absent, half []string
	for _, id := range ids {
		catalog, state, err := sessions.CodexListsThread(home, id)
		if err != nil {
			return nativeRead{}, err
		}
		switch {
		case catalog && state:
		case !catalog && !state:
			absent = append(absent, id)
		default:
			half = append(half, id)
		}
	}
	switch {
	case len(absent) > 0:
		return nativeRead{verdict: nativePartial, notes: []string{fmt.Sprintf("%d carried thread(s) are in neither of Codex's own lists", len(absent))}}, nil
	case len(half) > 0:
		return nativeRead{verdict: nativePartial, notes: []string{fmt.Sprintf("%d carried thread(s) are in only one of Codex's own lists", len(half))}}, nil
	}
	return nativeRead{verdict: nativeConfirmed}, nil
}

// codexReadURL is a SQLite file: URL for a read only, with the drive-letter
// fix Windows needs. Modernc's libc takes its own copy of the environment,
// set once by the sqlitedb import above.
func codexReadURL(path string) string {
	p := filepath.ToSlash(path)
	if len(p) >= 2 && p[1] == ':' {
		p = "/" + p
	}
	return "file:" + p + "?mode=ro&_pragma=busy_timeout(2000)"
}

// codexCatalogCWD reads the app's catalog for a thread in dir. It runs on
// the same real table the app draws its project list from, and is separate
// from the ferry's config.toml writer.
func codexCatalogCWD(path, dir string) (bool, error) {
	db, err := sql.Open("sqlite", codexReadURL(path))
	if err != nil {
		return false, err
	}
	defer db.Close()
	rs, err := db.Query(`SELECT cwd FROM local_thread_catalog
		WHERE host_id IN (SELECT host_id FROM local_thread_catalog_hosts WHERE host_kind = 'local')`)
	if err != nil {
		return false, err
	}
	defer rs.Close()
	for rs.Next() {
		var cwd string
		if err := rs.Scan(&cwd); err != nil {
			return false, err
		}
		if cwd != "" && sameProjectPath(cwd, dir) {
			return true, nil
		}
	}
	return false, rs.Err()
}

// nativeVerdictOf attaches an independent read's answer to the Official
// the page shows, so a "listed" result can still say it was not confirmed
// by the agent's own lists.
func nativeVerdictOf(o *Official, read nativeRead) {
	if o == nil {
		return
	}
	o.Native = read.verdict
	for _, n := range read.notes {
		seen := false
		for _, had := range o.Notes {
			if had == n {
				seen = true
				break
			}
		}
		if !seen {
			o.Notes = append(o.Notes, n)
		}
	}
}

// nativeNotes is the sentence a step or a result shows when an independent
// read did not confirm the target's own lists.
func nativeNotes(o *Official) string {
	if o == nil || o.Native == nativeConfirmed || o.Native == "" {
		return ""
	}
	return strings.Join(o.Notes, "; ")
}
