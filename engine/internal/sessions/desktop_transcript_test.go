package sessions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/desktopdir"
)

// Claude Desktop sessions are Claude Code jsonl under either store folder
// Desktop has used. Both are listed as claude-desktop and can be read.
func TestDesktopProjectRecordIsWhatDesktopLists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	code := `{"sessionId":"local_existing","cliSessionId":"existing","cwd":"/tmp/old","originCwd":"/tmp/old","createdAt":1700000000000,"lastActivityAt":1700000000000,"isArchived":false,"title":"Old"}`
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			desktopdir.OS = goos
			data := desktopData(t, home, goos)
			older := filepath.Join(data, "claude-code-sessions", "acct-old", "org-old")
			newer := filepath.Join(data, "claude-code-sessions", "acct-new", "org-new")
			writeAt(t, filepath.Join(older, "local_old.json"), code, time.Unix(1_700_000_000, 0))
			writeAt(t, filepath.Join(newer, "local_new.json"), code, time.Unix(1_700_000_100, 0))
			// a folder named agentferry is not an account, even with a newer file
			writeAt(t, filepath.Join(data, "claude-code-sessions", "agentferry", "org", "local_decoy.json"), code, time.Unix(1_800_000_000, 0))
			dir := filepath.Join(t.TempDir(), "Work")
			path, err := WriteDesktopProject(dir, "Work", "cli-1")
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Dir(path) != newer {
				t.Fatalf("wrote %s, want %s", path, newer)
			}
			if strings.Contains(filepath.ToSlash(path), "/agentferry/") {
				t.Fatal("wrote into agentferry")
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var rec map[string]any
			if json.Unmarshal(b, &rec) != nil {
				t.Fatal(string(b))
			}
			for _, key := range []string{"sessionId", "cwd", "originCwd", "createdAt", "lastActivityAt", "isArchived", "title"} {
				if _, ok := rec[key]; !ok {
					t.Fatalf("missing %s in %s", key, b)
				}
			}
			if _, ok := rec["cliSessionId"]; ok {
				t.Fatalf("cliSessionId without a jsonl: %s", b)
			}
			if _, ok := rec["userSelectedFolders"]; ok {
				t.Fatalf("cowork field on a code record: %s", b)
			}
			if rec["cwd"] != filepath.Clean(dir) || rec["title"] != "Work" || rec["isArchived"] != false {
				t.Fatalf("record %s", b)
			}
			if _, ok := rec["createdAt"].(float64); !ok {
				t.Fatalf("createdAt type %T", rec["createdAt"])
			}
			var found bool
			for _, p := range DesktopListedProjects() {
				if filepath.Clean(p) == filepath.Clean(dir) {
					found = true
				}
			}
			if !found {
				t.Fatalf("Desktop's account does not list %s: %v", dir, DesktopListedProjects())
			}
		})
	}
}

func TestDesktopProjectNeedsASignedInAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	desktopdir.OS = "linux"
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir := filepath.Join(t.TempDir(), "Work")
	if _, err := WriteDesktopProject(dir, "Work", ""); err == nil || !strings.Contains(err.Error(), "no signed-in account") {
		t.Fatal(err)
	}
	decoy := filepath.Join(home, ".config", "Claude", "claude-code-sessions", "agentferry")
	if _, err := os.Stat(decoy); !os.IsNotExist(err) {
		t.Fatal("an account folder was invented")
	}
}

func TestDesktopProjectUsesTheClaudeJSONL(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	desktopdir.OS = "linux"
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	data := filepath.Join(home, ".config", "Claude")
	account := filepath.Join(data, "local-agent-mode-sessions", "acct", "org")
	writeAt(t, filepath.Join(account, "local_old.json"), `{"sessionId":"local_old","cwd":"/old","originCwd":"/old","createdAt":"2026-01-01T00:00:00Z","lastActivityAt":"2026-01-01T00:00:00Z","isArchived":false,"title":"Old"}`, time.Unix(1_700_000_000, 0))
	id := "11111111-2222-4333-8444-555555555555"
	jsonl := filepath.Join(home, ".claude", "projects", "-work", id+".jsonl")
	writeAt(t, jsonl, "{}\n", time.Now())
	dir := filepath.Join(home, "work")
	path, err := WriteDesktopProject(dir, "Work", id)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != account {
		t.Fatalf("wrote %s", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if json.Unmarshal(b, &rec) != nil || rec["cliSessionId"] != id {
		t.Fatalf("record %s", b)
	}
	if _, ok := rec["createdAt"].(string); !ok {
		t.Fatalf("createdAt should follow the existing string timestamp: %T", rec["createdAt"])
	}
}

func TestDesktopProjectPrefersTheNewerWindowsFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	roaming := filepath.Join(home, "AppData", "Roaming")
	local := filepath.Join(home, "AppData", "Local")
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", local)
	old := desktopdir.OS
	t.Cleanup(func() { desktopdir.OS = old })
	desktopdir.OS = "windows"
	code := `{"sessionId":"local_x","cwd":"D:\\old","originCwd":"D:\\old","createdAt":1,"lastActivityAt":1,"isArchived":false,"title":"x"}`
	app := filepath.Join(roaming, "Claude", "claude-code-sessions", "acct", "org")
	pkg := filepath.Join(local, "Packages", "Claude_pzs8sxrjxfjjc", "LocalCache", "Roaming", "Claude", "claude-code-sessions", "acct", "org")
	writeAt(t, filepath.Join(app, "local_a.json"), code, time.Unix(1_700_000_000, 0))
	writeAt(t, filepath.Join(pkg, "local_b.json"), code, time.Unix(1_700_000_500, 0))
	writeAt(t, filepath.Join(pkg, "..", "..", "Local State"), `{}`, time.Now())
	dir := filepath.Join(home, "Work")
	path, err := WriteDesktopProject(dir, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != pkg {
		t.Fatalf("wrote %s, want the MSIX account %s", path, pkg)
	}
}

// The Code tab does not read the Cowork store: when only Cowork's
// local-agent-mode-sessions is there, a record written into it is invisible.
// Desktop's config.json names the signed-in account, and the Code tab's own
// store is claude-code-sessions under that account — a folder Desktop has
// not made yet until it runs a session there, which the ferry must make.
func TestDesktopProjectWritesTheCodeStoreTheSignedInAccountReads(t *testing.T) {
	const account = "58dcf0bf-3bfc-4d0c-b033-6c027046632a"
	const org = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	for _, tc := range []struct {
		name   string
		config string
		want   string
	}{
		{"the account's default organization", `{"lastKnownAccountUuid":"` + account + `"}`, desktopDefaultOrg},
		{"its last active organization", `{"lastKnownAccountUuid":"` + account + `","lastActiveOrgUuid":"` + org + `"}`, org},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
			old := desktopdir.OS
			t.Cleanup(func() { desktopdir.OS = old })
			desktopdir.OS = "linux"
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			data := filepath.Join(home, ".config", "Claude")
			cowork := filepath.Join(data, "local-agent-mode-sessions", "acct", "org")
			writeAt(t, filepath.Join(cowork, "local_old.json"), `{"sessionId":"local_old","cwd":"/old","originCwd":"/old","createdAt":1,"lastActivityAt":1,"isArchived":false,"title":"Old"}`, time.Unix(1_700_000_000, 0))
			writeAt(t, filepath.Join(data, "config.json"), tc.config, time.Now())
			id := "11111111-2222-4333-8444-555555555555"
			writeAt(t, filepath.Join(home, ".claude", "projects", "-work", id+".jsonl"), "{}\n", time.Now())
			dir := filepath.Join(home, "work")
			path, err := WriteDesktopProject(dir, "Work", id)
			if err != nil {
				t.Fatal(err)
			}
			wantDir := filepath.Join(data, "claude-code-sessions", account, tc.want)
			if filepath.Dir(path) != wantDir {
				t.Fatalf("wrote %s, want the Code tab's store %s", path, wantDir)
			}
			if _, err := os.Stat(filepath.Join(cowork, "local_"+id+".json")); !os.IsNotExist(err) {
				t.Fatal("wrote a Code record into the Cowork store")
			}
			if rec := readDesktopRecord(t, path); rec["cliSessionId"] != id || rec["title"] != "Work" {
				t.Fatalf("record %v", rec)
			}
			var listed bool
			for _, p := range DesktopListedProjects() {
				if filepath.Clean(p) == filepath.Clean(dir) {
					listed = true
				}
			}
			if !listed {
				t.Fatalf("Desktop's code store does not list %s: %v", dir, DesktopListedProjects())
			}
		})
	}
}

// A computer keeps the data folder of an older Desktop install beside the
// running one's; the record goes where that app last wrote, not to the first
// folder found.
func TestDesktopStoreFollowsTheInstallLastUsed(t *testing.T) {
	const account = "58dcf0bf-3bfc-4d0c-b033-6c027046632a"
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	old := callDesktopDirs
	stale := filepath.Join(home, "old install", "Claude-3p")
	live := filepath.Join(home, "Packages", "Claude_x", "LocalCache", "Local", "Claude-3p")
	callDesktopDirs = func() []string { return []string{stale, live} }
	t.Cleanup(func() { callDesktopDirs = old; Reset() })
	record := `{"sessionId":"local_old","cwd":"/old","originCwd":"/old","createdAt":1,"lastActivityAt":1,"isArchived":false,"title":"Old"}`
	oldAt := time.Unix(1_700_000_000, 0)
	for _, root := range []string{stale, live} {
		at := oldAt
		if root == live {
			at = time.Now()
		}
		writeAt(t, filepath.Join(root, "config.json"), `{"lastKnownAccountUuid":"`+account+`"}`, at)
		writeAt(t, filepath.Join(root, "local-agent-mode-sessions", "acct", "org", "local_old.json"), record, at)
	}
	// a Code record the older install did not write (agentferry's own wrong
	// landing once) is newer than everything and must not pick its folder
	writeAt(t, filepath.Join(stale, desktopCodeStore, account, desktopDefaultOrg, "local_agentferry.json"), record, time.Now().Add(time.Hour))
	id := "11111111-2222-4333-8444-555555555555"
	writeAt(t, filepath.Join(home, ".claude", "projects", "-work", id+".jsonl"), "{}\n", time.Now())
	dir := filepath.Join(home, "work")
	path, err := WriteDesktopProject(dir, "Work", id)
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(live, desktopCodeStore, account, desktopDefaultOrg)
	if filepath.Dir(path) != wantDir {
		t.Fatalf("wrote %s, want the running app's store %s", path, wantDir)
	}
	if _, err := os.Stat(filepath.Join(stale, desktopCodeStore, account, desktopDefaultOrg, "local_"+id+".json")); !os.IsNotExist(err) {
		t.Fatal("wrote the carried conversation into the older install's store")
	}
}

func readDesktopRecord(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return rec
}

func desktopData(t *testing.T, home, goos string) string {
	t.Helper()
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude")
	case "windows":
		t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
		t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
		return filepath.Join(home, "AppData", "Roaming", "Claude")
	default:
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		return filepath.Join(home, ".config", "Claude")
	}
}

func writeAt(t *testing.T, path, body string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopProjectTranscript(t *testing.T) {
	setup(t)
	data := t.TempDir()
	old, held := callDesktopDirs, desktopTitlesHeld
	callDesktopDirs, desktopTitlesHeld = func() []string { return []string{data} }, 0
	t.Cleanup(func() { callDesktopDirs, desktopTitlesHeld = old, held; Reset() })
	const (
		cowork = "aaaaaaaa-0000-4000-8000-0000000000d1"
		code   = "bbbbbbbb-0000-4000-8000-0000000000d2"
	)
	writeDesktopTalk(t, filepath.Join(data, "local-agent-mode-sessions", "account", "org", "local_"+cowork), cowork, "/work/app")
	writeDesktopTalk(t, filepath.Join(data, "claude-code-sessions", "account", "org", "local_"+code), code, "/work/app")
	Reset()
	for _, id := range []string{cowork, code} {
		s, ok := Get("claude-desktop:" + id)
		if !ok || s.Agent != "claude-desktop" || !s.Transcript {
			t.Fatalf("%s: %+v found %v", id, s, ok)
		}
		tr, err := TranscriptOf(s)
		if err != nil {
			t.Fatal(err)
		}
		var text []string
		for _, p := range tr.Parts {
			text = append(text, p.Text)
		}
		got := strings.Join(text, "\n")
		if !strings.Contains(got, "hello desktop") || !strings.Contains(got, "desktop reply") {
			t.Fatalf("%s transcript %q", id, got)
		}
	}
}

// Each system keeps Claude Desktop in its own place. The transcript reader
// is the same once the folder is found: %APPDATA%\Claude and the MSIX
// package on Windows, ~/Library/Application Support/Claude on macOS, and
// ~/.config/Claude on Linux. The test places one session in each and does
// not stub the folder list.
func TestDesktopTranscriptOnEachPlatform(t *testing.T) {
	setup(t)
	home := os.Getenv("HOME")
	if home == "" || !filepath.IsAbs(home) {
		t.Fatalf("HOME %q", home)
	}
	oldOS := desktopdir.OS
	oldDirs, held := callDesktopDirs, desktopTitlesHeld
	callDesktopDirs = desktopDataDirs
	desktopTitlesHeld = 0
	t.Cleanup(func() {
		desktopdir.OS = oldOS
		callDesktopDirs, desktopTitlesHeld = oldDirs, held
		Reset()
	})
	roaming := filepath.Join(home, "AppData", "Roaming")
	local := filepath.Join(home, "AppData", "Local")
	pkg := filepath.Join(local, "Packages", "Claude_pzs8sxrjxfjjc", "LocalCache", "Roaming", "Claude")
	win := map[string]string{"APPDATA": roaming, "LOCALAPPDATA": local}
	places := []struct {
		name, goos, data string
		env              map[string]string
	}{
		{"linux", "linux", filepath.Join(home, ".config", "Claude"), map[string]string{"XDG_CONFIG_HOME": ""}},
		{"darwin", "darwin", filepath.Join(home, "Library", "Application Support", "Claude"), nil},
		{"windows", "windows", filepath.Join(roaming, "Claude"), win},
		{"windows-msix", "windows", pkg, win},
	}
	for i, p := range places {
		t.Run(p.name, func(t *testing.T) {
			desktopdir.OS = p.goos
			for k, v := range p.env {
				t.Setenv(k, v)
			}
			if p.name == "windows-msix" {
				writeDesktopTitle(t, filepath.Join(p.data, "Local State"), `{}`)
			}
			id := fmt.Sprintf("cccccccc-0000-4000-8000-%012d", i+1)
			writeDesktopTalk(t, filepath.Join(p.data, "claude-code-sessions", "acct", "org", "local_"+id), id, filepath.Join(home, "work"))
			Reset()
			if dirs := desktopDataDirs(); !slices.Contains(dirs, p.data) {
				t.Fatalf("folder not used: %s\n dirs %v", p.data, dirs)
			}
			s, ok := Get("claude-desktop:" + id)
			if !ok || s.Agent != "claude-desktop" || !s.Transcript {
				t.Fatalf("session %+v found %v", s, ok)
			}
			if s.Start.IsZero() || s.Last.IsZero() {
				t.Fatalf("session time missing: start %s last %s", s.Start, s.Last)
			}
			tr, err := TranscriptOf(s)
			if err != nil {
				t.Fatal(err)
			}
			var text, parents []string
			var at string
			for _, part := range tr.Parts {
				text = append(text, part.Text)
				if part.At != "" {
					at = part.At
				}
				if part.Parent != "" {
					parents = append(parents, part.Parent)
				}
			}
			got := strings.Join(text, "\n")
			if !strings.Contains(got, "hello desktop") || !strings.Contains(got, "desktop reply") {
				t.Fatalf("transcript %q", got)
			}
			if !strings.Contains(at, "2026-09-20") {
				t.Fatalf("message time %q", at)
			}
			if !slices.Contains(parents, "u") {
				t.Fatalf("parent ids %v", parents)
			}
		})
	}
}

func writeDesktopTalk(t *testing.T, root, id, cwd string) {
	t.Helper()
	line := func(typ, uuid, parent, content string) string {
		return `{"parentUuid":` + parent + `,"isSidechain":false,"type":"` + typ + `","message":{"role":"` + typ + `","content":"` + content + `"},"uuid":"` + uuid + `","timestamp":"2026-09-20T10:00:00.000Z","cwd":` + strconv.Quote(cwd) + `,"sessionId":"` + id + `"}`
	}
	body := line("user", "u", "null", "hello desktop") + "\n" + line("assistant", "a", `"u"`, "desktop reply") + "\n"
	writeDesktopTitle(t, filepath.Join(root, ".claude", "projects", "-work-app", id+".jsonl"), body)
	writeDesktopTitle(t, root+".json", `{"sessionId":"local_`+id+`","cliSessionId":"`+id+`","title":"Desktop project"}`)
}

// Agents the Projects and Sessions pages can show are the ones Found adds.
// The Session.Agent comment does not name claude-desktop, so the listed-agent
// test never required its transcript.
func TestShownAgentsHaveTranscripts(t *testing.T) {
	src, err := os.ReadFile("access.go")
	if err != nil {
		t.Fatal(err)
	}
	ids := regexp.MustCompile(`add\("([^"]+)"`).FindAllSubmatch(src, -1)
	if len(ids) < 10 {
		t.Fatal("Found's add() calls were not found")
	}
	for _, m := range ids {
		agent := string(m[1])
		if !HasTranscript(agent) {
			t.Errorf("%s is shown on the pages but its conversation is not read", agent)
		}
	}
}
