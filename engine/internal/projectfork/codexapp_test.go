package projectfork

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeCodexApp answers the app-server project methods from memory, so tests
// never start the real Codex app.
type fakeCodexApp struct {
	projects   []codexAppProject
	created    []map[string]any
	keys       []string
	deleted    []string
	failCreate string
}

func (f *fakeCodexApp) run(req codexAppRequest) (json.RawMessage, error) {
	switch req.Method {
	case "project/list":
		raw, err := json.Marshal(map[string]any{"data": f.projects})
		return raw, err
	case "project/create":
		if f.failCreate != "" {
			msg := f.failCreate
			f.failCreate = ""
			return nil, fmt.Errorf("codex app-server: %s", msg)
		}
		params, _ := req.Params.(map[string]any)
		roots, _ := params["roots"].([]codexAppRoot)
		meta, _ := params["metadata"].(map[string]string)
		name, _ := params["name"].(string)
		key, _ := params["idempotencyKey"].(string)
		p := codexAppProject{
			ID:       fmt.Sprintf("project-%d", len(f.projects)+1),
			Name:     name,
			Roots:    roots,
			Metadata: meta,
		}
		f.projects = append(f.projects, p)
		f.created = append(f.created, params)
		f.keys = append(f.keys, key)
		raw, err := json.Marshal(map[string]any{"project": p})
		return raw, err
	case "project/delete":
		params, _ := req.Params.(map[string]any)
		id, _ := params["projectId"].(string)
		f.deleted = append(f.deleted, id)
		for i, p := range f.projects {
			if p.ID == id {
				f.projects = append(f.projects[:i], f.projects[i+1:]...)
				break
			}
		}
		return json.RawMessage(`{}`), nil
	}
	return nil, fmt.Errorf("unexpected method %s", req.Method)
}

func useFakeCodexApp(t *testing.T) *fakeCodexApp {
	t.Helper()
	f := &fakeCodexApp{}
	old := codexAppRun
	codexAppRun = f.run
	t.Cleanup(func() { codexAppRun = old })
	return f
}

func TestCodexAppEnsureAddsTheFolderOnce(t *testing.T) {
	f := useFakeCodexApp(t)
	dir := filepath.Join(t.TempDir(), "我爱去水印")

	id, created, err := codexAppEnsure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !created || id == "" {
		t.Fatalf("created=%v id=%q", created, id)
	}
	if len(f.created) != 1 {
		t.Fatalf("create calls %d", len(f.created))
	}
	params := f.created[0]
	if params["name"] != "我爱去水印" {
		t.Fatalf("name %v", params["name"])
	}
	if params["metadata"].(map[string]string)[codexAppFerryMark] != "ferried" {
		t.Fatalf("metadata %v", params["metadata"])
	}
	if want := codexAppKey(dir); f.keys[0] != want {
		t.Fatalf("idempotency key %q want %q", f.keys[0], want)
	}
	if codexAppKey(dir) != codexAppKey(strings.ToUpper(dir)) {
		t.Fatal("the key changes with case")
	}

	id2, created2, err := codexAppEnsure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if created2 || id2 != id {
		t.Fatalf("second ensure created=%v id=%q want id %q", created2, id2, id)
	}
	if len(f.created) != 1 {
		t.Fatalf("a second create was sent: %d", len(f.created))
	}
}

func TestCodexAppEnsureFindsTheFolderWithItsPathFlavor(t *testing.T) {
	f := useFakeCodexApp(t)
	dir := filepath.Join(t.TempDir(), "app")
	f.projects = []codexAppProject{{
		ID: "existing", Roots: []codexAppRoot{{Path: `\\?\` + dir}},
	}}
	id, created, err := codexAppEnsure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if created || id != "existing" {
		t.Fatalf("created=%v id=%q", created, id)
	}
	if len(f.created) != 0 {
		t.Fatal("a project with the same root was created again")
	}
}

func TestCodexAppEnsureRetriesADeletedIdempotencyKey(t *testing.T) {
	f := useFakeCodexApp(t)
	dir := filepath.Join(t.TempDir(), "app")
	f.failCreate = "idempotency key refers to deleted project: abc"
	if _, created, err := codexAppEnsure(dir); err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if len(f.keys) != 1 {
		t.Fatalf("keys %v", f.keys)
	}
	if f.keys[0] == codexAppKey(dir) {
		t.Fatal("the deleted idempotency key was sent again")
	}
	if !strings.HasPrefix(f.keys[0], codexAppKey(dir)+"-") {
		t.Fatalf("retried key %q", f.keys[0])
	}
}

func TestCodexAppForgetLeavesTheAppsOwnProject(t *testing.T) {
	f := useFakeCodexApp(t)
	dir := filepath.Join(t.TempDir(), "app")
	f.projects = []codexAppProject{
		{ID: "ferried", Roots: []codexAppRoot{{Path: dir}}, Metadata: map[string]string{codexAppFerryMark: "ferried"}},
		{ID: "app-made", Roots: []codexAppRoot{{Path: dir}}},
	}
	if err := codexAppForget(dir); err != nil {
		t.Fatal(err)
	}
	if len(f.deleted) != 1 || f.deleted[0] != "ferried" {
		t.Fatalf("deleted %v", f.deleted)
	}
	if len(f.projects) != 1 || f.projects[0].ID != "app-made" {
		t.Fatalf("projects left %+v", f.projects)
	}
}

func TestCodexFerryRegistersTheAppProject(t *testing.T) {
	f := useFakeCodexApp(t)
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 3, 2, 4, 5, 6, 0, time.UTC)
	req := Request{
		Dir: dir, From: "claude", To: "codex", Home: home, Project: true,
		Sessions: []FerrySession{{Agent: "claude", ID: "s-1", Title: "One", At: when}},
	}
	got, err := Apply(req, func(rel Relay) (Session, error) {
		return Session{Agent: "codex", ID: "new-" + rel.ID, Original: rel.Last}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Official == nil || got.Fork.ID == "" {
		t.Fatalf("official %+v fork %+v", got.Official, got.Fork)
	}
	if len(f.created) != 1 {
		t.Fatalf("the app project was not created: %v", f.created)
	}
	if roots := f.created[0]["roots"].([]codexAppRoot); len(roots) != 1 || !sameProjectPath(roots[0].Path, dir) {
		t.Fatalf("roots %+v", roots)
	}

	if _, err := Undo(dir, got.Fork.ID); err != nil {
		t.Fatal(err)
	}
	if len(f.deleted) != 1 || f.deleted[0] != "project-1" {
		t.Fatalf("undo did not remove the app project: deleted %v", f.deleted)
	}
	listed, err := ReadOfficial(home, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if officialHas(listed, dir) {
		t.Fatal("undo left the folder in config.toml")
	}
}
