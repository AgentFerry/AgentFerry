package archive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/sessions"
)

func part(role, text string) sessions.Part {
	return sessions.Part{Role: role, Kind: "text", Text: text}
}

func at(t *testing.T) Store {
	t.Helper()
	return At(t.TempDir())
}

// One session is kept where the archive says: a folder for its user, one
// for its agent, its file inside, and it reads back as it went.
func TestSaveKeepsTheFolders(t *testing.T) {
	st := at(t)
	s := Session{User: "xiaohong", Agent: "claude", ID: "abc-123", Title: "Fix the build",
		Start: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		Last:  time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Turns: 1,
		Parts: []sessions.Part{part("user", "hello"), part("assistant", "hi")}}
	meta, added, err := st.Save(s)
	if err != nil || !added {
		t.Fatalf("Save: %v added=%v", err, added)
	}
	if meta.Parts != 2 || meta.Turns != 1 || meta.Title != "Fix the build" {
		t.Errorf("meta: %+v", meta)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "xiaohong", "claude", "abc-123.json")); err != nil {
		t.Fatalf("the file isn't in its user's and agent's folder: %v", err)
	}
	got, err := st.Get("xiaohong", "claude", "abc-123")
	if err != nil {
		t.Fatal(err)
	}
	if got.Hash == "" || got.Hash != meta.Hash || got.Parts[0].Text != "hello" {
		t.Errorf("read back: %+v", got)
	}
	if got.User != "xiaohong" || got.Agent != "claude" || got.ID != "abc-123" || got.Version != Version {
		t.Errorf("read back: user=%q agent=%q id=%q version=%d", got.User, got.Agent, got.ID, got.Version)
	}
}

// A push of what the archive holds writes nothing; a changed conversation
// is written.
func TestSaveIsIdempotent(t *testing.T) {
	st := at(t)
	s := Session{User: "u", Agent: "codex", ID: "s", Parts: []sessions.Part{part("user", "one")}}
	if _, added, err := st.Save(s); err != nil || !added {
		t.Fatalf("first: %v %v", err, added)
	}
	if _, added, err := st.Save(s); err != nil || added {
		t.Fatalf("the same again: %v added=%v", err, added)
	}
	s.Parts = append(s.Parts, part("assistant", "two"))
	if _, added, err := st.Save(s); err != nil || !added {
		t.Fatalf("changed: %v added=%v", err, added)
	}
	got, _ := st.Get("u", "codex", "s")
	if len(got.Parts) != 2 {
		t.Errorf("the changed conversation wasn't kept: %d parts", len(got.Parts))
	}
}

func TestListUsersFindDelete(t *testing.T) {
	st := at(t)
	newer := Session{User: "bob", Agent: "codex", ID: "new", Title: "newer",
		Last: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), Parts: []sessions.Part{part("user", "x")}}
	older := Session{User: "alice", Agent: "claude", ID: "old", Title: "older",
		Last: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), Parts: []sessions.Part{part("user", "y")}}
	for _, s := range []Session{newer, older} {
		if _, _, err := st.Save(s); err != nil {
			t.Fatal(err)
		}
	}
	list, err := st.List("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "new" || list[1].ID != "old" {
		t.Errorf("the newest last activity isn't first: %+v", list)
	}
	if only, _ := st.List("alice", ""); len(only) != 1 || only[0].User != "alice" {
		t.Errorf("alice's: %+v", only)
	}
	if only, _ := st.List("", "codex"); len(only) != 1 || only[0].ID != "new" {
		t.Errorf("codex's: %+v", only)
	}

	users, err := st.Users()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].User != "alice" || users[1].User != "bob" {
		t.Fatalf("users: %+v", users)
	}
	if users[1].Sessions != 1 || users[1].Agents[0].Agent != "codex" || users[1].Bytes == 0 {
		t.Errorf("bob's folder: %+v", users[1])
	}

	found, err := st.Find("codex", "new")
	if err != nil || len(found) != 1 || found[0].User != "bob" {
		t.Errorf("Find: %+v %v", found, err)
	}

	if err := st.Delete("bob", "codex", "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get("bob", "codex", "new"); err != ErrNotFound {
		t.Errorf("after Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "bob")); !os.IsNotExist(err) {
		t.Errorf("bob's empty folder was left: %v", err)
	}
	if _, err := st.Find("codex", "new"); err != nil {
		t.Errorf("Find after Delete: %v", err)
	}
}

// Nothing a push names can leave the archive: a user, agent or id with a
// separator in it is kept as one name inside the root.
func TestNamesCannotLeaveTheRoot(t *testing.T) {
	st := at(t)
	s := Session{User: "../../etc", Agent: "../claude", ID: "a/b\\c:d", Parts: []sessions.Part{part("user", "x")}}
	if _, _, err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	users, err := st.Users()
	if err != nil || len(users) != 1 {
		t.Fatalf("Users: %+v %v", users, err)
	}
	if users[0].User != s.User {
		t.Errorf("the user name was not kept as given: %q", users[0].User)
	}
	root, _ := filepath.Abs(st.Root)
	err = filepath.Walk(st.Root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		abs, _ := filepath.Abs(path)
		if abs != root && !strings.HasPrefix(abs, root+string(os.PathSeparator)) {
			t.Errorf("a file outside the root: %s", abs)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get(s.User, s.Agent, s.ID); err != nil {
		t.Errorf("the file with the made-safe name isn't found again: %v", err)
	}
	for _, bad := range []string{"..", "", "   "} {
		if _, err := RelPath(bad, "claude", "id"); err == nil {
			t.Errorf("RelPath(%q) was accepted", bad)
		}
	}
}

func TestSaveRefusesWithoutIDs(t *testing.T) {
	st := at(t)
	if _, _, err := st.Save(Session{User: "u", Agent: "a"}); err == nil {
		t.Error("a session without an id was kept")
	}
	if _, _, err := st.Save(Session{Agent: "a", ID: "i"}); err == nil {
		t.Error("a session without a user was kept")
	}
}
