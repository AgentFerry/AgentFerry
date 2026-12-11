package gui

// Git remotes as project identity: two folders that are clones of the same
// repository are one project, even on different computers and even when the
// repository lives at another path. Only the repository's origin URL is read,
// and credentials in it (https://user:token@… ) never leave this function.

import (
	"bufio"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/agentferry/agentferry/engine/internal/sessions"
)

// gitRemote is the repository directory is in (or the nearest one above it),
// as "host/owner/repo": the origin remote without its credentials, its port
// and a trailing ".git". "" when there is no repository, no origin, or an
// origin that is a local path (those clones are not one project elsewhere).
func gitRemote(dir string) string {
	remote, _ := gitRemoteRoot(dir)
	return remote
}

// gitRemoteRoot is the origin key and the working tree it belongs to.
// root is the folder that holds .git, so a subdirectory keeps its own
// place inside the repository.
func gitRemoteRoot(start string) (remote, root string) {
	dir := filepath.Clean(start)
	for {
		git := filepath.Join(dir, ".git")
		if fi, err := os.Stat(git); err == nil {
			config := git
			if !fi.IsDir() {
				// a worktree or submodule: .git is a file naming the real
				// git directory
				config = gitDirFile(dir, git)
				if config == "" {
					return "", ""
				}
			}
			// a linked worktree's git dir has no remotes; commondir names
			// the main git dir, which does. A submodule has no commondir,
			// so its own origin is the project, not the parent's.
			if b, err := os.ReadFile(filepath.Join(config, "commondir")); err == nil {
				common := strings.TrimSpace(string(b))
				if common != "" {
					if !filepath.IsAbs(common) {
						common = filepath.Join(config, common)
					}
					config = common
				}
			}
			return normalizeGitURL(originURL(filepath.Join(config, "config"))), dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ""
		}
		dir = parent
	}
}

// projectIdentity is the key two folders share when they are one project:
// the git origin plus the path inside that repository, or the canonical
// path when there is no origin.
func projectIdentity(dir string) string {
	if sessions.CanonicalStorePath(dir) == "" {
		return ""
	}
	remote, root := gitRemoteRoot(dir)
	if remote == "" {
		return sessions.ProjectPathKey(dir)
	}
	rel := ""
	if root != "" {
		r, err := filepath.Rel(root, filepath.Clean(dir))
		if err == nil && r != "." && !strings.HasPrefix(r, "..") {
			rel = filepath.ToSlash(r)
		}
	}
	if rel == "" {
		return "git:" + remote
	}
	return "git:" + remote + "/" + rel
}

// gitDirFile reads a .git file's "gitdir: …" and resolves it, relative to
// the folder holding the file.
func gitDirFile(dir, file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return ""
	}
	line := strings.TrimSpace(sc.Text())
	const prefix = "gitdir:"
	if !strings.HasPrefix(strings.ToLower(line), prefix) {
		return ""
	}
	p := strings.TrimSpace(line[len(prefix):])
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return p
}

// originURL is remote.origin.url from a git config file.
func originURL(config string) string {
	f, err := os.Open(config)
	if err != nil {
		return ""
	}
	defer f.Close()
	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section != `remote "origin"` {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "url") {
			continue
		}
		return strings.Trim(strings.TrimSpace(value), `"`)
	}
	return ""
}

// normalizeGitURL is a remote as "host/path": ssh's user@host:path and every
// URL form both, with credentials, ports, a leading slash and ".git" taken
// off. "" for a local path, which is no identity beyond its own computer.
func normalizeGitURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	host, path := "", ""
	if !strings.Contains(raw, "://") {
		// scp-like: git@github.com:owner/repo.git
		i := strings.Index(raw, ":")
		if i <= 0 || !strings.Contains(raw[:i], "@") {
			return ""
		}
		host = raw[:i]
		if j := strings.LastIndex(host, "@"); j >= 0 {
			host = host[j+1:]
		}
		path = raw[i+1:]
	} else {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return ""
		}
		host = u.Hostname()
		path = u.Path
	}
	host = strings.ToLower(strings.TrimSpace(host))
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.TrimSuffix(path, "/")
	if host == "" || path == "" {
		return ""
	}
	return host + "/" + path
}
