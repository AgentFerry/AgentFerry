package sessions

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Claude Desktop sessions are Claude Code jsonl under either store folder
// Desktop has used. Both are listed as claude-desktop and can be read.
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

func writeDesktopTalk(t *testing.T, root, id, cwd string) {
	t.Helper()
	line := func(typ, uuid, parent, content string) string {
		return `{"parentUuid":` + parent + `,"isSidechain":false,"type":"` + typ + `","message":{"role":"` + typ + `","content":"` + content + `"},"uuid":"` + uuid + `","timestamp":"2026-09-20T10:00:00.000Z","cwd":"` + cwd + `","sessionId":"` + id + `"}`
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
