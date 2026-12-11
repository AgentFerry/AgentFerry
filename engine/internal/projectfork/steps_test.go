package projectfork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetryListRewritesTheOfficialFile(t *testing.T) {
	home := emptyHome(t)
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(src, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := Request{Dir: dir, From: "opencode", To: "qwen", Home: home}
	if _, err := Apply(req, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(src)
	list, _ := officialPath(home, "qwen")
	if err := os.Remove(list); err != nil {
		t.Fatal(err)
	}
	req.Retry = "readback"
	if _, err := Apply(req, nil); err == nil {
		t.Fatal("readback succeeded after the list was removed")
	}
	req.Retry = "list"
	got, err := Apply(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	var listDone, readDone bool
	for _, s := range got.Steps {
		if s.Name == "list" && s.Done {
			listDone = true
		}
		if s.Name == "readback" && s.Done {
			readDone = true
		}
		if s.Name == "write" && !s.Done {
			t.Fatal("retrying list cleared the write step")
		}
	}
	if !listDone || !readDone {
		t.Fatalf("steps %+v", got.Steps)
	}
	listed, err := ReadOfficial(home, "qwen")
	if err != nil || !officialHas(listed, dir) {
		t.Fatalf("list %+v %v", listed, err)
	}
	after, _ := os.ReadFile(src)
	if string(after) != string(before) {
		t.Fatal("retrying the list step rewrote the source")
	}
	if !strings.Contains(string(after), "rules") {
		t.Fatal(string(after))
	}
}
