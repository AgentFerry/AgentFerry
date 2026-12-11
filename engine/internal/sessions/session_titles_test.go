package sessions

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A session goes by the name its agent shows for it: Codex's thread name,
// the one a Claude Code session was renamed to, else the title the agent
// made, and the first prompt only when there is none (TJHHHH on Discord).
func TestSessionTitles(t *testing.T) {
	claude, codex := setup(t)
	index := `{"id":"01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd","thread_name":"Codex 起的名字","updated_at":"2026-09-23T00:27:30Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(codex, "session_index.jsonl"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	ss := List(0)
	cx, cc := ss[0], ss[1]
	if cx.Title != "Codex 起的名字" {
		t.Fatalf("codex: the thread name, not the first prompt: %q", cx.Title)
	}
	if cc.Title != "Fix login bug" {
		t.Fatalf("claude: the title Claude Code made, not the first prompt: %q", cc.Title)
	}

	path := filepath.Join(claude, "projects", "-work-app", "11111111-2222-3333-4444-555555555555.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"type":"custom-title","customTitle":"Login, renamed","sessionId":"11111111-2222-3333-4444-555555555555"}` + "\n")
	f.Close()
	if got := List(0)[1].Title; got != "Login, renamed" {
		t.Fatalf("claude: the name it was renamed to: %q", got)
	}
}

func TestDesktopTitleStaysInTheAccount(t *testing.T) {
	root := t.TempDir()
	old := callDesktopDirs
	callDesktopDirs = func() []string { return []string{root} }
	t.Cleanup(func() { callDesktopDirs = old })
	inside := filepath.Join(root, "account", "s.jsonl")
	outside := filepath.Join(t.TempDir(), "s.jsonl")
	if !WithinDesktopAccount(inside) || WithinDesktopAccount(outside) {
		t.Fatalf("inside %v outside %v", WithinDesktopAccount(inside), WithinDesktopAccount(outside))
	}
}

func TestClaudeSeqStaysTheFileLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	var b strings.Builder
	var off int
	for i, text := range []string{"one", "two", "three"} {
		line := fmt.Sprintf("{\"type\":\"user\",\"message\":{\"role\":\"user\",\"content\":%q},\"sessionId\":\"s\",\"uuid\":\"u%d\"}\n", text, i+1)
		if i == 2 {
			off = b.Len()
		}
		b.WriteString(line)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	var seqs []int
	err := claudeContentOf(Call{File: path, From: int64(off), To: 1 << 62}, nil, func(_ bool, p Part) bool {
		seqs = append(seqs, p.Seq)
		return true
	})
	if err != nil || len(seqs) != 1 || seqs[0] != 3 {
		t.Fatalf("seq %v %v", seqs, err)
	}
}

func TestAppendCustomTitleLeavesTheConversation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	body := []byte("{\"type\":\"user\",\"message\":{\"role\":\"user\",\"content\":\"hello\"},\"sessionId\":\"s-1\"}\n")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	before, wrote, err := AppendCustomTitle(path, "other-id", "Later")
	if err != nil || !wrote || before != int64(len(body)) {
		t.Fatal(err, wrote, before)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(got, body) || !bytes.Contains(got, []byte(`"customTitle":"Later"`)) || !bytes.Contains(got, []byte(`"sessionId":"s-1"`)) {
		t.Fatalf("%s %v", got, err)
	}
	if _, wrote, err := AppendCustomTitle(path, "s-1", "Later"); err != nil || wrote {
		t.Fatal(err, wrote)
	}
	again, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, again) {
		t.Fatal("the same title was appended again")
	}
}
