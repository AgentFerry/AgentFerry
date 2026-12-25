package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A ferry to Claude Desktop registers the folder as a project (a Space) in
// the signed-in account's spaces.json, which is what Desktop's Projects
// sidebar draws from; a Code session record alone only shows the session.
// A second ferry reuses the project, and Undo takes back only what the
// ferry made.
func TestEnsureDesktopSpaceRegistersProject(t *testing.T) {
	setup(t)
	data := t.TempDir()
	old := callDesktopDirs
	callDesktopDirs = func() []string { return []string{data} }
	t.Cleanup(func() { callDesktopDirs = old; Reset() })
	const (
		acct = "f5f80ec7-5bb0-4211-b705-28309fe5bfe2"
		org  = "00000000-0000-4000-8000-000000000001"
	)
	writeDesktopTitle(t, filepath.Join(data, "config.json"),
		`{"lastKnownAccountUuid":"`+acct+`","lastActiveOrgUuid":"`+org+`"}`)
	store := filepath.Join(data, desktopOldStore, "f5f80ec7", "00000000")
	existing := `{"spaces":[{"id":"other","name":"Other","folders":[{"path":"/tmp/other","mac":"sig"}],"projects":[],"links":[],"origin":"user","createdAt":1,"updatedAt":1}],"note":"kept"}`
	writeDesktopTitle(t, filepath.Join(store, "spaces.json"), existing)

	dir := filepath.Join(t.TempDir(), "toolbox")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	id, created, err := EnsureDesktopSpace(dir, "toolbox")
	if err != nil || !created || id == "" {
		t.Fatalf("EnsureDesktopSpace = %q, %v, %v; want a new project", id, created, err)
	}
	id2, created2, err := EnsureDesktopSpace(dir, "toolbox")
	if err != nil || created2 || id2 != id {
		t.Fatalf("second EnsureDesktopSpace = %q, %v, %v; want the same project reused", id2, created2, err)
	}

	b, err := os.ReadFile(filepath.Join(store, "spaces.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Note   string `json:"note"`
		Spaces []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			CCDFolder string `json:"ccdFolderPath"`
			Origin    string `json:"origin"`
			IsStarred bool   `json:"isStarred"`
			CreatedAt any    `json:"createdAt"`
			UpdatedAt any    `json:"updatedAt"`
			Projects  []any  `json:"projects"`
			Links     []any  `json:"links"`
			Folders   []struct {
				Path string `json:"path"`
				MAC  string `json:"mac"`
			} `json:"folders"`
		} `json:"spaces"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("spaces.json %s: %v", b, err)
	}
	if doc.Note != "kept" {
		t.Fatalf("other top-level keys were dropped: %s", b)
	}
	if len(doc.Spaces) != 2 || doc.Spaces[0].ID != "other" || doc.Spaces[0].Name != "Other" {
		t.Fatalf("spaces = %+v; want the user's project kept beside the new one", doc.Spaces)
	}
	got := doc.Spaces[1]
	if got.ID != id || got.Name != "toolbox" || got.Origin != "user" {
		t.Fatalf("new space = %+v", got)
	}
	// Desktop's sidebar lists starred projects under Pinned; a project it
	// made itself is starred, so the ferry's must be too.
	if !got.IsStarred {
		t.Fatalf("new space is not starred: %s", b)
	}
	if filepath.Clean(got.CCDFolder) != filepath.Clean(dir) {
		t.Fatalf("ccdFolderPath = %q; want %q", got.CCDFolder, dir)
	}
	if len(got.Folders) != 1 || filepath.Clean(got.Folders[0].Path) != filepath.Clean(dir) {
		t.Fatalf("folders = %+v; want the project folder", got.Folders)
	}
	if got.Projects == nil || got.Links == nil {
		t.Fatalf("projects and links must be arrays: %s", b)
	}
	if _, ok := got.CreatedAt.(float64); !ok {
		t.Fatalf("createdAt = %v; want a millisecond number", got.CreatedAt)
	}

	if again := DesktopSpaceID(dir); again != id {
		t.Fatalf("DesktopSpaceID(%s) = %q; want %q", dir, again, id)
	}
	if _, file := DesktopSpaceOf(dir); filepath.Clean(file) != filepath.Clean(filepath.Join(store, "spaces.json")) {
		t.Fatalf("DesktopSpaceOf file = %q; want %q", file, filepath.Join(store, "spaces.json"))
	}
	listed := false
	for _, p := range DesktopListedProjects() {
		if filepath.Clean(p) == filepath.Clean(dir) {
			listed = true
		}
	}
	if !listed {
		t.Fatalf("DesktopListedProjects = %v; want the registered project", DesktopListedProjects())
	}
	if name := DesktopProjectNames()[filepath.Clean(dir)]; name != "toolbox" {
		t.Fatalf("project name = %q; want toolbox", name)
	}

	if err := RemoveDesktopSpace(filepath.Join(store, "spaces.json"), id); err != nil {
		t.Fatal(err)
	}
	if got := DesktopSpaceID(dir); got != "" {
		t.Fatalf("removed project is still listed as %q", got)
	}
	b, err = os.ReadFile(filepath.Join(store, "spaces.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"id": "other"`) || strings.Contains(string(b), id) {
		t.Fatalf("after removal: %s", b)
	}
}

// A project the user already made for the folder is reused as it is: no
// second project, and the user's own entry (with its signed folder) is not
// rewritten.
func TestEnsureDesktopSpaceReusesUsersProject(t *testing.T) {
	setup(t)
	data := t.TempDir()
	old := callDesktopDirs
	callDesktopDirs = func() []string { return []string{data} }
	t.Cleanup(func() { callDesktopDirs = old; Reset() })
	writeDesktopTitle(t, filepath.Join(data, "config.json"), `{"lastKnownAccountUuid":"acct","lastActiveOrgUuid":"org"}`)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(data, desktopOldStore, "acct", "org")
	body := `{"spaces":[{"id":"mine","name":"My App","folders":[{"path":` + quoteJSON(dir) + `,"mac":"signed"}],"projects":[],"links":[],"createdAt":1,"updatedAt":1}]}`
	writeDesktopTitle(t, filepath.Join(store, "spaces.json"), body)
	id, created, err := EnsureDesktopSpace(dir, "app")
	if err != nil || created || id != "mine" {
		t.Fatalf("EnsureDesktopSpace = %q, %v, %v; want the user's project reused", id, created, err)
	}
	b, err := os.ReadFile(filepath.Join(store, "spaces.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != body {
		t.Fatalf("user's spaces.json changed:\n%s\nwant\n%s", b, body)
	}
	if err := RemoveDesktopSpace(filepath.Join(store, "spaces.json"), "ferry-made"); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(filepath.Join(store, "spaces.json"))
	if err != nil || string(b) != body {
		t.Fatalf("removing a project the user did not get removed the user's: %s %v", b, err)
	}
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// An unreadable spaces.json is reported, not overwritten: another program
// or a half-written file must not lose the user's projects.
func TestEnsureDesktopSpaceKeepsUnreadableList(t *testing.T) {
	setup(t)
	data := t.TempDir()
	old := callDesktopDirs
	callDesktopDirs = func() []string { return []string{data} }
	t.Cleanup(func() { callDesktopDirs = old; Reset() })
	writeDesktopTitle(t, filepath.Join(data, "config.json"), `{"lastKnownAccountUuid":"acct","lastActiveOrgUuid":"org"}`)
	store := filepath.Join(data, desktopOldStore, "acct", "org")
	writeDesktopTitle(t, filepath.Join(store, "spaces.json"), `{"spaces":[`)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := EnsureDesktopSpace(dir, "app"); err == nil {
		t.Fatal("an unreadable spaces.json was treated as written")
	}
	b, err := os.ReadFile(filepath.Join(store, "spaces.json"))
	if err != nil || string(b) != `{"spaces":[` {
		t.Fatalf("unreadable spaces.json changed: %q %v", b, err)
	}
}

// Without any Claude Desktop account folder there is nowhere to register a
// project, and the error says so.
func TestEnsureDesktopSpaceNeedsAccount(t *testing.T) {
	setup(t)
	data := t.TempDir()
	old := callDesktopDirs
	callDesktopDirs = func() []string { return []string{data} }
	t.Cleanup(func() { callDesktopDirs = old; Reset() })
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := EnsureDesktopSpace(dir, "app"); err == nil || !strings.Contains(err.Error(), "signed-in account") {
		t.Fatalf("EnsureDesktopSpace error = %v; want the no-account reason", err)
	}
}

// A project an earlier ferry made has no isStarred; StarDesktopSpace adds
// it so Desktop pins the project under Pinned in its sidebar, leaves the
// user's own projects and other keys alone, and writes only once.
func TestStarDesktopSpacePinsOnlyThatProject(t *testing.T) {
	setup(t)
	data := t.TempDir()
	old := callDesktopDirs
	callDesktopDirs = func() []string { return []string{data} }
	t.Cleanup(func() { callDesktopDirs = old; Reset() })
	writeDesktopTitle(t, filepath.Join(data, "config.json"), `{"lastKnownAccountUuid":"acct","lastActiveOrgUuid":"org"}`)
	store := filepath.Join(data, desktopOldStore, "acct", "org")
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(store, "spaces.json")
	body := `{"spaces":[` +
		`{"id":"mine","name":"My App","folders":[{"path":"/tmp/mine","mac":"signed"}],"projects":[],"links":[],"origin":"user","createdAt":1,"updatedAt":1},` +
		`{"id":"ferried","name":"app","folders":[{"path":` + quoteJSON(dir) + `}],"projects":[],"links":[],"ccdFolderPath":` + quoteJSON(dir) + `,"origin":"user","createdAt":2,"updatedAt":2}],` +
		`"note":"kept"}`
	writeDesktopTitle(t, file, body)

	changed, err := StarDesktopSpace(file, "ferried")
	if err != nil || !changed {
		t.Fatalf("StarDesktopSpace = %v, %v; want the project pinned", changed, err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Note   string `json:"note"`
		Spaces []struct {
			ID        string `json:"id"`
			IsStarred bool   `json:"isStarred"`
			Origin    string `json:"origin"`
			Folders   []struct {
				Path string `json:"path"`
			} `json:"folders"`
		} `json:"spaces"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("spaces.json %s: %v", b, err)
	}
	if doc.Note != "kept" || len(doc.Spaces) != 2 || doc.Spaces[0].IsStarred {
		t.Fatalf("spaces.json changed beyond the one project: %s", b)
	}
	if doc.Spaces[1].ID != "ferried" || !doc.Spaces[1].IsStarred || doc.Spaces[1].Origin != "user" {
		t.Fatalf("ferried project = %+v; want isStarred with the other fields kept", doc.Spaces[1])
	}
	if !strings.Contains(string(b), `"mac": "signed"`) && !strings.Contains(string(b), `"mac":"signed"`) {
		t.Fatalf("the user's folder signature was dropped: %s", b)
	}

	changed, err = StarDesktopSpace(file, "ferried")
	if err != nil || changed {
		t.Fatalf("second StarDesktopSpace = %v, %v; want no write", changed, err)
	}
	changed, err = StarDesktopSpace(file, "missing")
	if err != nil || changed {
		t.Fatalf("StarDesktopSpace(missing) = %v, %v; want no write", changed, err)
	}
}
