// Package magpieimport brings a Magpie installation's own files into
// AgentFerry's, for someone who used Magpie before the fork and should not
// have to add every provider, key and memory again.
//
// It reads a Magpie config folder (usually ~/.config/magpie) and writes into
// AgentFerry's (settings.Dir()), never the other way. Three rules keep it
// safe:
//
//   - Nothing is overwritten unless --replace is asked for, and what is
//     overwritten is first copied into a backup folder beside the destination.
//   - Lists of things with an id (providers, gateway keys) are merged by that
//     id: Magpie's additions come in, AgentFerry's own entries stay as they
//     are.
//   - Derived files (caches, usage ledgers, per-install ids, the request
//     archive, downloaded plugins) are not configuration and are left alone.
//
// The source is read only. A symlink in it is skipped rather than followed.
package magpieimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/edit"
)

// Action is what happened to one path, or what a dry run would do.
type Action string

const (
	Added    Action = "added"    // the destination had none: copied
	Merged   Action = "merged"   // both had it: missing entries or keys added
	Kept     Action = "kept"     // both had it: the destination's kept
	Replaced Action = "replaced" // both had it: copied over, after a backup
	Skipped  Action = "skipped"  // not read (a symlink, or a plugin file without --plugins)
)

// Item is one file or folder entry the import considered.
type Item struct {
	Path   string // relative to the source, "/" separated
	Action Action
	Note   string // "3 providers added", "same in both", why it was skipped
}

// Report is what an import did, or would do in a dry run.
type Report struct {
	Source  string
	Dest    string
	DryRun  bool
	Items   []Item
	Backup  string // where the files that changed were copied, "" when none did
	Plugins bool
}

// Added, Merged, Kept, Replaced and Skipped count the report's items.
func (r Report) count(a Action) int {
	n := 0
	for _, it := range r.Items {
		if it.Action == a {
			n++
		}
	}
	return n
}

func (r Report) Added() int    { return r.count(Added) }
func (r Report) Merged() int   { return r.count(Merged) }
func (r Report) Kept() int     { return r.count(Kept) }
func (r Report) Replaced() int { return r.count(Replaced) }
func (r Report) Skipped() int  { return r.count(Skipped) }

// Options say how an import is made.
type Options struct {
	// DryRun reports what would happen and writes nothing.
	DryRun bool
	// Replace copies a file over the destination's where both have one,
	// after keeping the destination's in the backup folder.
	Replace bool
	// Plugins also imports the plugin list and its files. A plugin is code,
	// so it is opt-in.
	Plugins bool
}

// mergeMode says how a file that both sides have is combined.
type mergeMode int

const (
	keepOnly mergeMode = iota // the destination's wins
	mergeMissingKeys
	mergeByID
)

// files are the single files that carry configuration, with how a file both
// sides have is combined. Everything else in a config folder (caches, the
// usage ledger, per-install ids, backups, the request archive) is left alone.
var files = []struct {
	name string
	mode mergeMode
}{
	{"settings.json", mergeMissingKeys},
	{"providers.json", mergeByID},
	{"caller-keys.json", mergeByID},
	{"library.json", keepOnly},
	{"shared-library.json", keepOnly},
	{"shared-groups.json", keepOnly},
	{"mcp-hub-servers.json", keepOnly},
	{"mcp-signins.json", keepOnly},
	{"remote-agentferry.json", keepOnly},
	{"remote-self.json", keepOnly},
	{"sync.json", keepOnly},
	{"logins.json", keepOnly},
	{"passkeys.json", keepOnly},
	{"oidc-rules.json", keepOnly},
	{"autobackup.json", keepOnly},
}

// dirs are the folders that carry configuration, merged file by file: a file
// the destination has is kept, a file only Magpie has is added.
var dirs = []string{"library", "memory", "app-signins", "https", "mtls"}

// pluginsDirs and pluginsFiles are what --plugins adds. A plugin's downloaded
// code lives in plugins/, its list and sign-ins beside it.
var pluginsDirs = []string{"plugins"}
var pluginsFiles = []string{"plugins.json", "plugin-auth.json"}

// Locate finds Magpie's config folder: from when it is given, and otherwise
// the first usual folder that holds Magpie's files (magpieHomes). A portable
// Magpie's data folder is only found with --from, since this program's own
// data folder has the same name.
func Locate(from string) (string, error) {
	if from != "" {
		from = expandHome(from)
		abs, err := filepath.Abs(from)
		if err != nil {
			return "", err
		}
		from = abs
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("could not find your home folder: pass --from <magpie config folder>")
		}
		var found string
		for _, dir := range magpieHomes(runtime.GOOS, home, os.Getenv("XDG_CONFIG_HOME"), os.Getenv("APPDATA")) {
			if fi, err := os.Stat(dir); err == nil && fi.IsDir() && LooksLikeMagpie(dir) {
				found = dir
				break
			}
		}
		if found == "" {
			tried := magpieHomes(runtime.GOOS, home, os.Getenv("XDG_CONFIG_HOME"), os.Getenv("APPDATA"))
			where := ""
			if len(tried) > 0 {
				where = tried[0]
			}
			return "", notFound{fmt.Sprintf("no Magpie folder at %s: pass --from <magpie config folder>", where)}
		}
		from = found
	}
	fi, err := os.Stat(from)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", notFound{fmt.Sprintf("no Magpie folder at %s: pass --from <magpie config folder>", from)}
		}
		return "", err
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", from)
	}
	return from, nil
}

// notFound says there is no Magpie folder, and is a fs.ErrNotExist for a
// caller that tells "none there" from a real error (the window does).
type notFound struct{ msg string }

func (e notFound) Error() string { return e.msg }
func (e notFound) Unwrap() error { return fs.ErrNotExist }

// magpieHomes are the folders Magpie keeps its config in. Linux uses
// $XDG_CONFIG_HOME/magpie or ~/.config/magpie. macOS also uses
// ~/Library/Application Support/magpie. Windows also uses %APPDATA%\magpie.
func magpieHomes(goos, home, xdg, appdata string) []string {
	var out []string
	if xdg != "" && filepath.IsAbs(xdg) {
		out = append(out, filepath.Join(xdg, "magpie"))
	}
	if home != "" {
		out = append(out, filepath.Join(home, ".config", "magpie"))
	}
	switch goos {
	case "darwin":
		if home != "" {
			out = append(out, filepath.Join(home, "Library", "Application Support", "magpie"))
		}
	case "windows":
		if appdata == "" || !filepath.IsAbs(appdata) {
			if home != "" {
				appdata = filepath.Join(home, "AppData", "Roaming")
			}
		}
		if appdata != "" {
			out = append(out, filepath.Join(appdata, "magpie"))
		}
	}
	return out
}

// expandHome turns a folder typed as ~/… (or ~\… on Windows) into the
// user's own, as a shell would.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// LooksLikeMagpie says whether dir holds what a Magpie config folder holds.
func LooksLikeMagpie(dir string) bool {
	for _, name := range []string{"settings.json", "providers.json", "sync.json", "library.json", "library", "memory"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// Run imports src into dst. dst is normally settings.Dir(); tests pass their
// own. Nothing is written when opts.DryRun is set.
func Run(src, dst string, opts Options) (Report, error) {
	rep := Report{Source: src, Dest: dst, DryRun: opts.DryRun, Plugins: opts.Plugins}
	if err := usable(src, dst); err != nil {
		return rep, err
	}
	if !LooksLikeMagpie(src) {
		return rep, fmt.Errorf("%s doesn't look like a Magpie config folder (no settings.json, providers.json, library or memory)", src)
	}

	cfg := applier{src: src, dst: dst, opts: opts, rep: &rep}
	for _, f := range files {
		if err := cfg.file(f.name, f.mode); err != nil {
			return rep, err
		}
	}
	if opts.Plugins {
		for _, name := range pluginsFiles {
			if err := cfg.file(name, keepOnly); err != nil {
				return rep, err
			}
		}
	}
	for _, d := range dirs {
		if err := cfg.dir(d); err != nil {
			return rep, err
		}
	}
	if opts.Plugins {
		for _, d := range pluginsDirs {
			if err := cfg.dir(d); err != nil {
				return rep, err
			}
		}
	}
	sort.SliceStable(rep.Items, func(i, j int) bool { return rep.Items[i].Path < rep.Items[j].Path })
	if !opts.DryRun {
		if err := ReadBack(rep); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// ReadBack opens every file the import added, merged or replaced and
// checks it can be read. A missing file is a failed import.
func ReadBack(rep Report) error {
	var bad []string
	for _, it := range rep.Items {
		if it.Action != Added && it.Action != Merged && it.Action != Replaced {
			continue
		}
		p := filepath.Join(rep.Dest, filepath.FromSlash(it.Path))
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			if err == nil && st.IsDir() {
				continue
			}
			bad = append(bad, it.Path)
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			bad = append(bad, it.Path)
			continue
		}
		buf := make([]byte, 1)
		_, err = f.Read(buf)
		f.Close()
		if err != nil && !errors.Is(err, io.EOF) {
			bad = append(bad, it.Path)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("read back failed: %s", strings.Join(bad, ", "))
	}
	return nil
}

// usable refuses a source and destination that would read what they write.
func usable(src, dst string) error {
	if src == "" || dst == "" {
		return errors.New("import needs both a source and a destination folder")
	}
	s, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	d, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if s == d {
		return errors.New("the Magpie folder and the AgentFerry folder are the same: nothing to import")
	}
	if inside(d, s) || inside(s, d) {
		return fmt.Errorf("the Magpie folder (%s) and the AgentFerry folder (%s) are inside one another", s, d)
	}
	return nil
}

func inside(dir, parent string) bool {
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(dir))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

type applier struct {
	src  string
	dst  string
	opts Options
	rep  *Report
}

// file imports one top-level file.
func (a *applier) file(name string, mode mergeMode) error {
	src := filepath.Join(a.src, name)
	fi, err := os.Lstat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		a.rep.Items = append(a.rep.Items, Item{name, Skipped, "a symbolic link"})
		return nil
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	target := filepath.Join(a.dst, name)
	dfi, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		if err := a.writeNew(name, b); err != nil {
			return err
		}
		a.rep.Items = append(a.rep.Items, Item{name, Added, ""})
		return nil
	}
	if err != nil {
		return err
	}
	if !dfi.Mode().IsRegular() {
		a.rep.Items = append(a.rep.Items, Item{name, Skipped, "the destination's is not a regular file"})
		return nil
	}
	if a.opts.Replace {
		if !a.opts.DryRun {
			if err := a.backup(name, target); err != nil {
				return err
			}
			if err := writeFile(target, b); err != nil {
				return err
			}
		} else {
			a.planned()
		}
		a.rep.Items = append(a.rep.Items, Item{name, Replaced, ""})
		return nil
	}
	dst, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	switch mode {
	case mergeByID:
		merged, added, err := mergeIDLists(dst, b)
		if err != nil {
			// a file that can't be understood is the user's: keep it, and
			// say why, rather than guess at a merge
			a.rep.Items = append(a.rep.Items, Item{name, Kept, "not merged: " + err.Error()})
			return nil
		}
		if added == 0 {
			a.rep.Items = append(a.rep.Items, Item{name, Kept, "same entries in both"})
			return nil
		}
		if !a.opts.DryRun {
			if err := a.backup(name, target); err != nil {
				return err
			}
			if err := edit.WriteAtomic(target, merged); err != nil {
				return err
			}
		} else {
			a.planned()
		}
		a.rep.Items = append(a.rep.Items, Item{name, Merged, fmt.Sprintf("%d added, %d kept", added, countIDEntries(dst))})
		return nil
	case mergeMissingKeys:
		merged, added, err := mergeObjects(dst, b)
		if err != nil || added == 0 {
			note := "same keys in both"
			if err != nil {
				note = "not merged: " + err.Error()
			}
			a.rep.Items = append(a.rep.Items, Item{name, Kept, note})
			return nil
		}
		if !a.opts.DryRun {
			if err := a.backup(name, target); err != nil {
				return err
			}
			if err := edit.WriteAtomic(target, merged); err != nil {
				return err
			}
		} else {
			a.planned()
		}
		a.rep.Items = append(a.rep.Items, Item{name, Merged, fmt.Sprintf("%d settings added", added)})
		return nil
	default:
		a.rep.Items = append(a.rep.Items, Item{name, Kept, ""})
		return nil
	}
}

// dir merges one folder file by file.
func (a *applier) dir(name string) error {
	root := filepath.Join(a.src, name)
	fi, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		a.rep.Items = append(a.rep.Items, Item{name, Skipped, "a symbolic link"})
		return nil
	}
	if !fi.IsDir() {
		return nil
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(a.src, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if p == root {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			a.rep.Items = append(a.rep.Items, Item{rel, Skipped, "a symbolic link"})
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			a.rep.Items = append(a.rep.Items, Item{rel, Skipped, "not a regular file"})
			return nil
		}
		target := filepath.Join(a.dst, filepath.FromSlash(rel))
		dfi, statErr := os.Lstat(target)
		if errors.Is(statErr, fs.ErrNotExist) {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if err := a.writeNew(rel, b); err != nil {
				return err
			}
			a.rep.Items = append(a.rep.Items, Item{rel, Added, ""})
			return nil
		}
		if statErr != nil {
			return statErr
		}
		if a.opts.Replace && dfi.Mode().IsRegular() {
			if !a.opts.DryRun {
				b, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				if err := a.backup(rel, target); err != nil {
					return err
				}
				if err := writeFile(target, b); err != nil {
					return err
				}
			} else {
				a.planned()
			}
			a.rep.Items = append(a.rep.Items, Item{rel, Replaced, ""})
			return nil
		}
		a.rep.Items = append(a.rep.Items, Item{rel, Kept, ""})
		return nil
	})
}

// writeNew writes a file only if the destination still has none, 0600, its
// parents 0700.
func (a *applier) writeNew(rel string, b []byte) error {
	target := filepath.Join(a.dst, filepath.FromSlash(rel))
	if a.opts.DryRun {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// backup keeps the destination's copy of rel before it is changed, under
// import-backup-<time>/ in the destination.
func (a *applier) backup(rel, target string) error {
	if a.opts.DryRun {
		a.rep.Backup = filepath.Join(a.dst, "import-backup-"+time.Now().Format("20060102-150405"))
		return nil
	}
	r, err := os.Open(target)
	if err != nil {
		return err
	}
	defer r.Close()
	fi, err := r.Stat()
	if err != nil {
		return err
	}
	w, err := a.reserveBackup(filepath.FromSlash(rel))
	if err != nil {
		return err
	}
	if _, err := copyAll(w, r); err != nil {
		w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := os.Chmod(w.Name(), fi.Mode().Perm()); err != nil {
		return err
	}
	return nil
}

func (a *applier) reserveBackup(rel string) (*os.File, error) {
	if a.rep.Backup == "" {
		a.rep.Backup = filepath.Join(a.dst, "import-backup-"+time.Now().Format("20060102-150405"))
	}
	target := filepath.Join(a.rep.Backup, rel)
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

// planned names the backup folder a dry run would make, once something would
// actually be changed.
func (a *applier) planned() {
	if a.rep.Backup == "" {
		a.rep.Backup = filepath.Join(a.dst, "import-backup-"+time.Now().Format("20060102-150405"))
	}
}

func writeFile(target string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(target, b, 0o600); err != nil {
		return err
	}
	return os.Chmod(target, 0o600)
}

func copyAll(w io.Writer, r io.Reader) (int64, error) { return io.Copy(w, r) }

// mergeIDLists adds the entries of src whose id the destination doesn't have.
// Both must be JSON arrays of objects with a string "id".
func mergeIDLists(dst, src []byte) ([]byte, int, error) {
	var have []map[string]json.RawMessage
	if err := json.Unmarshal(dst, &have); err != nil {
		return nil, 0, fmt.Errorf("the destination isn't a list of entries")
	}
	var add []map[string]json.RawMessage
	if err := json.Unmarshal(src, &add); err != nil {
		return nil, 0, fmt.Errorf("the Magpie file isn't a list of entries")
	}
	ids := map[string]bool{}
	for _, e := range have {
		if id := idOf(e); id != "" {
			ids[id] = true
		}
	}
	n := 0
	for _, e := range add {
		id := idOf(e)
		if id == "" || ids[id] {
			continue
		}
		ids[id] = true
		have = append(have, e)
		n++
	}
	if n == 0 {
		return dst, 0, nil
	}
	b, err := json.MarshalIndent(have, "", "  ")
	if err != nil {
		return nil, 0, err
	}
	return append(b, '\n'), n, nil
}

func idOf(e map[string]json.RawMessage) string {
	var id string
	if raw, ok := e["id"]; ok {
		_ = json.Unmarshal(raw, &id)
	}
	return id
}

func countIDEntries(b []byte) int {
	var list []map[string]json.RawMessage
	if json.Unmarshal(b, &list) != nil {
		return 0
	}
	return len(list)
}

// mergeObjects adds the top-level keys of src that dst doesn't have. A key
// both have keeps the destination's value, whatever its shape.
func mergeObjects(dst, src []byte) ([]byte, int, error) {
	var have map[string]json.RawMessage
	if err := json.Unmarshal(dst, &have); err != nil {
		return nil, 0, fmt.Errorf("the destination isn't a settings object")
	}
	var add map[string]json.RawMessage
	if err := json.Unmarshal(src, &add); err != nil {
		return nil, 0, fmt.Errorf("the Magpie file isn't a settings object")
	}
	if have == nil {
		have = map[string]json.RawMessage{}
	}
	n := 0
	for k, v := range add {
		if _, ok := have[k]; ok {
			continue
		}
		have[k] = v
		n++
	}
	if n == 0 {
		return dst, 0, nil
	}
	b, err := json.MarshalIndent(have, "", "  ")
	if err != nil {
		return nil, 0, err
	}
	return append(b, '\n'), n, nil
}
