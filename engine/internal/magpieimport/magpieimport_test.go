package magpieimport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func run(t *testing.T, src, dst string, opts Options) Report {
	t.Helper()
	rep, err := Run(src, dst, opts)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestAddsWhatTheDestinationLacksAndMergesTheRest(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, src, "settings.json", `{"theme":"dark","language":"zh","reduceMotion":true}`)
	write(t, src, "providers.json", `[{"id":"a","name":"Magpie's A"},{"id":"b","name":"B"}]`)
	write(t, src, "caller-keys.json", `[{"id":"k1","name":"laptop"},{"id":"k0","name":"old"}]`)
	write(t, src, "library/skills/x/skill.md", "skill x")
	write(t, src, "memory/m1.md", "a memory from Magpie")
	write(t, src, "memory/m2.md", "another")

	write(t, dst, "settings.json", `{"theme":"light"}`)
	write(t, dst, "providers.json", `[{"id":"a","name":"Mine"},{"id":"c","name":"C"}]`)
	write(t, dst, "caller-keys.json", `[{"id":"k0","name":"mine"}]`)
	write(t, dst, "memory/m1.md", "mine, keep it")

	rep := run(t, src, dst, Options{})

	// settings: only the keys the destination lacks are added, and its own
	// values stay.
	settings := read(t, dst, "settings.json")
	for _, want := range []string{`"theme": "light"`, `"language": "zh"`, `"reduceMotion": true`} {
		if !strings.Contains(settings, want) {
			t.Fatalf("settings.json = %s, missing %s", settings, want)
		}
	}

	providers := read(t, dst, "providers.json")
	for _, want := range []string{`"name": "Mine"`, `"name": "B"`, `"name": "C"`} {
		if !strings.Contains(providers, want) {
			t.Fatalf("providers.json = %s, missing %s", providers, want)
		}
	}
	if strings.Contains(providers, "Magpie's A") {
		t.Fatal("the destination's provider was overwritten:", providers)
	}

	keys := read(t, dst, "caller-keys.json")
	if !strings.Contains(keys, `"laptop"`) || !strings.Contains(keys, `"mine"`) {
		t.Fatalf("caller-keys.json = %s", keys)
	}

	if got := read(t, dst, "library/skills/x/skill.md"); got != "skill x" {
		t.Fatalf("library file = %q", got)
	}
	if got := read(t, dst, "memory/m2.md"); got != "another" {
		t.Fatalf("memory added = %q", got)
	}
	if got := read(t, dst, "memory/m1.md"); got != "mine, keep it" {
		t.Fatalf("memory overwritten = %q", got)
	}

	if rep.Added() == 0 || rep.Merged() == 0 || rep.Kept() == 0 {
		t.Fatalf("report should say what happened: %+v", rep)
	}
	if rep.Backup == "" {
		t.Fatal("a merge kept the destination's files in a backup, none named")
	}
	if _, err := os.Stat(rep.Backup); err != nil {
		t.Fatalf("backup folder: %v", err)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, src, "settings.json", `{"theme":"dark"}`)
	write(t, src, "providers.json", `[{"id":"a"}]`)
	write(t, src, "memory/m.md", "x")

	rep := run(t, src, dst, Options{DryRun: true})
	if rep.Added() != 3 {
		t.Fatalf("dry run should plan three additions: %+v", rep.Items)
	}
	if _, err := os.Stat(filepath.Join(dst, "settings.json")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote settings.json")
	}
	if _, err := os.Stat(filepath.Join(dst, "providers.json")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote providers.json")
	}
	if _, err := os.Stat(filepath.Join(dst, "memory")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote memory")
	}
}

func TestReplaceKeepsTheOldFileInABackup(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, src, "providers.json", `[{"id":"a","name":"new"}]`)
	write(t, dst, "providers.json", `[{"id":"a","name":"old"}]`)

	rep := run(t, src, dst, Options{Replace: true})
	if rep.Replaced() != 1 || rep.Backup == "" {
		t.Fatalf("report = %+v", rep)
	}
	if got := read(t, dst, "providers.json"); !strings.Contains(got, `"new"`) {
		t.Fatalf("replaced file = %s", got)
	}
	if got := read(t, rep.Backup, "providers.json"); !strings.Contains(got, `"old"`) {
		t.Fatalf("backup = %s", got)
	}
}

func TestFolderUntouchedWithoutReplace(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, src, "library/a.md", "magpie's")
	write(t, dst, "library/a.md", "mine")
	run(t, src, dst, Options{})
	if got := read(t, dst, "library/a.md"); got != "mine" {
		t.Fatalf("library/a.md = %q", got)
	}
}

func TestRefusesTheSameOrNestedFolders(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "settings.json", `{}`)
	if _, err := Run(dir, dir, Options{}); err == nil {
		t.Fatal("the same folder was accepted")
	}
	if _, err := Run(dir, filepath.Join(dir, "inside"), Options{}); err == nil {
		t.Fatal("a destination inside the source was accepted")
	}
	if _, err := Run(filepath.Join(dir, "inner"), dir, Options{}); err == nil {
		t.Fatal("a source inside the destination was accepted")
	}
}

func TestRefusesAFolderThatIsNotMagpies(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, src, "something.txt", "hello")
	if _, err := Run(src, dst, Options{}); err == nil {
		t.Fatal("a folder with nothing of Magpie's was accepted")
	}
}

func TestPluginsAreOptIn(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, src, "settings.json", `{}`)
	write(t, src, "plugins.json", `[{"id":"p"}]`)
	write(t, src, "plugins/p/main.js", "console.log(1)")

	run(t, src, dst, Options{})
	if _, err := os.Stat(filepath.Join(dst, "plugins.json")); !os.IsNotExist(err) {
		t.Fatal("plugins.json was imported without --plugins")
	}
	run(t, src, dst, Options{Plugins: true})
	if got := read(t, dst, "plugins/p/main.js"); got != "console.log(1)" {
		t.Fatalf("plugin file = %q", got)
	}
}

func TestSymlinkIsSkipped(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, src, "settings.json", `{}`)
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(src, "providers.json")); err != nil {
		t.Skip("symlinks aren't available here:", err)
	}
	rep := run(t, src, dst, Options{})
	if _, err := os.Stat(filepath.Join(dst, "providers.json")); !os.IsNotExist(err) {
		t.Fatal("a symlink was followed")
	}
	if rep.Skipped() != 1 {
		t.Fatalf("report = %+v", rep.Items)
	}
}

func TestMagpieHomesFollowTheSystem(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "Users", "me")
	linux := magpieHomes("linux", home, "", "")
	if len(linux) != 1 || linux[0] != filepath.Join(home, ".config", "magpie") {
		t.Fatalf("linux: %v", linux)
	}
	xdg := filepath.Join(string(filepath.Separator), "xdg")
	withXDG := magpieHomes("linux", home, xdg, "")
	if withXDG[0] != filepath.Join(xdg, "magpie") {
		t.Fatalf("xdg: %v", withXDG)
	}
	mac := magpieHomes("darwin", home, "", "")
	if mac[len(mac)-1] != filepath.Join(home, "Library", "Application Support", "magpie") {
		t.Fatalf("mac: %v", mac)
	}
	appdata := filepath.Join(string(filepath.Separator), "AppData", "Roaming")
	win := magpieHomes("windows", home, "", appdata)
	if win[len(win)-1] != filepath.Join(appdata, "magpie") {
		t.Fatalf("windows: %v", win)
	}
}

func TestLocateNeedsAnExistingFolder(t *testing.T) {
	dir := t.TempDir()
	if got, err := Locate(dir); err != nil || got != dir {
		t.Fatalf("Locate(%q) = %q, %v", dir, got, err)
	}
	if _, err := Locate(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing folder was accepted")
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Locate(file); err == nil {
		t.Fatal("a file was taken for a folder")
	}
}
