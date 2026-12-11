package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeGitConfig(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGitRemoteIdentifiesAClone(t *testing.T) {
	root := t.TempDir()
	writeGitConfig(t, root, `[core]
	repositoryformatversion = 0
[remote "upstream"]
	url = https://example.com/other/repo.git
[remote "origin"]
	url = https://user:secret-token@GitHub.com/Owner/Repo.git
	fetch = +refs/heads/*:refs/remotes/origin/*
`)
	sub := filepath.Join(root, "pkg", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	got := gitRemote(sub)
	if got != "github.com/Owner/Repo" {
		t.Fatalf("gitRemote = %q", got)
	}
	if projectIdentity(sub) != "git:github.com/Owner/Repo/pkg/deep" {
		t.Fatalf("subdir key %q", projectIdentity(sub))
	}
	if projectIdentity(root) != "git:github.com/Owner/Repo" {
		t.Fatalf("root key %q", projectIdentity(root))
	}
	if strings.Contains(got, "secret") {
		t.Fatal("the remote kept credentials")
	}
}

func TestGitRemoteForms(t *testing.T) {
	for raw, want := range map[string]string{
		"git@github.com:owner/repo.git":           "github.com/owner/repo",
		"ssh://git@github.com:22/owner/repo.git":  "github.com/owner/repo",
		"https://github.com/owner/repo":           "github.com/owner/repo",
		"https://github.com/owner/repo/":          "github.com/owner/repo",
		"https://gitlab.example.com/a/b/c.git":    "gitlab.example.com/a/b/c",
		"http://user:pw@host.example.com/x/y.git": "host.example.com/x/y",
		"/local/path/repo.git":                    "",
		"file:///local/path/repo.git":             "",
		"":                                        "",
	} {
		if got := normalizeGitURL(raw); got != want {
			t.Errorf("normalizeGitURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestGitRemoteWorktree(t *testing.T) {
	root := t.TempDir()
	writeGitConfig(t, filepath.Join(root, "main"), `[remote "origin"]
	url = git@github.com:owner/repo.git
`)
	wt := filepath.Join(root, "worktree")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: ../main/.git\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := gitRemote(wt); got != "github.com/owner/repo" {
		t.Fatalf("worktree remote = %q", got)
	}
}

// A real linked worktree's git dir is .git/worktrees/<name>, which has
// no origin. The main git dir, named by commondir, does. A submodule's
// git dir is its own and keeps its own origin.
func TestGitRemoteWorktreeFollowsCommondirAndSubmoduleStays(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main")
	writeGitConfig(t, main, "[remote \"origin\"]\n\turl = git@github.com:owner/repo.git\n")
	wtGit := filepath.Join(main, ".git", "worktrees", "feature")
	if err := os.MkdirAll(wtGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtGit, "commondir"), []byte("../..\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, "feature")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+filepath.Join(main, ".git", "worktrees", "feature")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := gitRemote(wt); got != "github.com/owner/repo" {
		t.Fatalf("worktree remote = %q", got)
	}

	subGit := filepath.Join(main, ".git", "modules", "vendor")
	if err := os.MkdirAll(subGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subGit, "config"), []byte("[remote \"origin\"]\n\turl = https://github.com/other/lib.git\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(main, "vendor")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, ".git"), []byte("gitdir: "+subGit+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := gitRemote(sub); got != "github.com/other/lib" {
		t.Fatalf("submodule remote = %q, want its own origin", got)
	}
}

func TestGitRemoteWithoutARepository(t *testing.T) {
	if got := gitRemote(t.TempDir()); got != "" {
		t.Fatalf("a plain folder has remote %q", got)
	}
}
