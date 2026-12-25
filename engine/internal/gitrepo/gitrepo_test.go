package gitrepo

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/gitrepo/repotest"
)

// home makes a folder of its own this test's home, with an ~/.ssh/config
// holding config.
func home(t *testing.T, config string) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	if config != "" {
		put(t, filepath.Join(h, ".ssh", "config"), config)
	}
	return h
}

func put(t *testing.T, p, s string)           { t.Helper(); repotest.Put(t, p, s) }
func clone(t *testing.T, dir, url string)     { t.Helper(); repotest.Clone(t, dir, url) }
func worktree(t *testing.T, main, dir string) { t.Helper(); repotest.Worktree(t, main, dir) }

// Every way of writing one repository's address is one key.
func TestKeyIsOneForARepository(t *testing.T) {
	home(t, "# accounts\nHost other\n  HostName example.org\n\nHost github-work gh-2\n  HostName=github.com\n  User git\nMatch all\n  HostName wrong.example\n")
	for _, u := range []string{
		"https://github.com/agentferry/agentferry/engine.git",
		"https://GitHub.com/yetone/agentferry/",
		"http://github.com:80/yetone/agentferry",
		"https://alice:ghp_secretsecret@github.com/agentferry/agentferry/engine.git",
		"https://ghp_secretsecret@github.com/agentferry/agentferry/engine",
		"git://github.com/agentferry/agentferry/engine.git",
		"git@github.com:yetone/agentferry.git",
		"git@github.com:/yetone/agentferry.git",
		"github.com:yetone/agentferry",
		"ssh://git@github.com/agentferry/agentferry/engine.git",
		"ssh://git@github.com:22/yetone/agentferry",
		"git+ssh://alice@github.com/agentferry/agentferry/engine",
		"ssh://git@ssh.github.com:443/yetone/agentferry.git",
		"git@github-work:yetone/agentferry.git",
		"ssh://git@gh-2/yetone/agentferry",
	} {
		if got := Key(u); got != "github.com/agentferry/agentferry/engine" {
			t.Errorf("Key(%q) = %q", u, got)
		}
	}
	for u, want := range map[string]string{
		"https://gitlab.example.com:8443/g/sub/r.git": "gitlab.example.com/g/sub/r",
		"git@git.sr.ht:~alice/notes":                  "git.sr.ht/~alice/notes",
		"git@gitee.com:公司/项目.git":                     "gitee.com/公司/项目",
		"git@github.com:home/assistant.git":           "github.com/home/assistant",
		"git@192.168.1.9:team/app.git":                "192.168.1.9/team/app",
		"git@nas:app.git":                             "nas/app",
	} {
		if got := Key(u); got != want {
			t.Errorf("Key(%q) = %q, want %q", u, got, want)
		}
	}
	if Name("gitlab.example.com/g/sub/r") != "r" {
		t.Error("the name is the last part")
	}
}

// Nothing but a host and a repository's path leaves: an address with a
// token, a user or a path on a computer where it can't be told apart from
// them has no key.
func TestKeyHoldsNothingPrivate(t *testing.T) {
	home(t, "")
	for _, u := range []string{
		"",
		"/Users/alice/repos/x.git",
		"/Users/alice/a:b/x.git",
		"../x.git",
		"~/repos/x.git",
		"file:///Users/alice/repos/x.git",
		"file:/Users/alice/repos/x.git",
		"FILE:///srv/x.git",
		`C:\Users\alice\x`,
		"C:/Users/alice/x",
		`\\server\share\x`,
		"//server/share/x",
		`\\?\C:\Users\alice\x`,
		`\\wsl$\Ubuntu\home\alice\x`,
		"file://server/share/x",
		"ext::sh -c /Users/alice/run",
		"https://github.com/a/b.git?token=secret",
		"https://github.com/a/b#secret",
		"https://github.com/a/secret@b",
		"https://sec/ret@github.com/a/b",
		"https://alice:se:c/ret@github.com/a/b",
		"https://github.com:secret/a/b",
		"https://github.com/a%2Fsecret/b",
		"https://github.com/../a",
		"https://github.com//a",
		"https://github.com/",
		"https://github.com",
		"git@github.com:",
		"http://localhost:3000/alice/x",
		"ssh://alice@127.0.0.1/x",
		"alice@host:/home/alice/x",
		"alice@host:~/x",
		"git@host:/Users/alice/x.git",
		"ssh://alice@host/~bob/x",
		"ssh://alice@host/root/x",
		"git@github.com-alice:a/b",
		"git@github-alice:a/b",
		"https://github.com/a/" + strings.Repeat("x", 300),
	} {
		if got := Key(u); got != "" {
			t.Errorf("Key(%q) = %q, want none", u, got)
		}
	}
}

// A clone, another clone and a worktree of one repository, and a folder
// deep in one, are one key; what isn't a repository, or has no remote
// that is another computer's, is none.
func TestLookIn(t *testing.T) {
	home(t, "")
	d := t.TempDir()
	at := func(p string) string { return filepath.Join(d, filepath.FromSlash(p)) }
	clone(t, at("agentferry"), "https://alice:tok@github.com/agentferry/agentferry/engine.git")
	clone(t, at("other/agentferry-2"), "git@github.com:yetone/agentferry.git")
	worktree(t, at("agentferry"), at("wt/fix"))
	clone(t, at("local"), "")
	clone(t, at("mirror"), at("agentferry"))
	for _, p := range []string{"wt/fix/internal/x", "plain/notes"} {
		if err := os.MkdirAll(at(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for p, want := range map[string]string{
		"agentferry":         "github.com/agentferry/agentferry/engine",
		"other/agentferry-2": "github.com/agentferry/agentferry/engine",
		"wt/fix":             "github.com/agentferry/agentferry/engine",
		"wt/fix/internal/x":  "github.com/agentferry/agentferry/engine",
		"local":              "",
		"mirror":             "",
		"plain/notes":        "",
	} {
		if a := lookIn(at(p), true); a != (Answer{Key: want, Known: true}) {
			t.Errorf("%s: %+v; want %q", p, a, want)
		}
	}
	// a folder that is gone says nothing, one of a repository above it
	// neither
	if a := lookIn(at("agentferry/gone"), true); a != (Answer{Gone: true}) {
		t.Errorf("a folder that is gone: %+v", a)
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	for _, p := range []string{"agentferry/.git", "other/agentferry-2/.git/config"} {
		os.Chmod(at(p), 0)
		defer os.Chmod(at(p), 0o755)
	}
	for _, p := range []string{"agentferry", "other/agentferry-2"} {
		if a := lookIn(at(p), true); a != (Answer{}) {
			t.Errorf("%s, unreadable: %+v", p, a)
		}
	}
}
