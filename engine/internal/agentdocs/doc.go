// Package agentdocs is the versioned map of where each coding agent keeps
// its sessions. The scanner reads it: an agent in the session store list
// with no entry here fails a test, and a folder found only by a clue in
// this map is labeled inferred, not as a platform default.
package agentdocs

import (
	"embed"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed agents.yaml
var embedded embed.FS

// Agent is one product's session store, as the map describes it.
type Agent struct {
	ID          string   `yaml:"id" json:"id"`
	Format      string   `yaml:"format" json:"format"`
	NativeID    string   `yaml:"native_id" json:"native_id"`
	Attribution string   `yaml:"attribution" json:"attribution"`
	Vars        []string `yaml:"vars" json:"vars,omitempty"`
	NonSession  []string `yaml:"non_session" json:"non_session,omitempty"`
	// Inferred are folders to try only when the agent's own config and the
	// platform default are not there. A hit is a low-confidence source.
	Inferred []string `yaml:"inferred" json:"inferred,omitempty"`
}

type file struct {
	Agents []Agent `yaml:"agents"`
}

var (
	once sync.Once
	docs []Agent
	err  error
)

// Agents is the embedded map. A read that fails is an empty list: the
// caller treats "no map" as unknown, not as "no agents".
func Agents() ([]Agent, error) {
	once.Do(func() {
		b, e := embedded.ReadFile("agents.yaml")
		if e != nil {
			err = e
			return
		}
		var f file
		if e = yaml.Unmarshal(b, &f); e != nil {
			err = e
			return
		}
		docs = f.Agents
	})
	return docs, err
}

// ByID is the map entry for id, or the zero Agent and false.
func ByID(id string) (Agent, bool) {
	all, err := Agents()
	if err != nil {
		return Agent{}, false
	}
	for _, a := range all {
		if a.ID == id {
			return a, true
		}
	}
	return Agent{}, false
}

// ExistingInferred is id's inferred folders that exist on this computer,
// with ~ and environment variables expanded. A folder that cannot be
// stated is left out: a failed read is not "absent".
func ExistingInferred(id string) []string {
	a, ok := ByID(id)
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, p := range a.Inferred {
		p = clean(p)
		if p == "" || seen[p] {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func clean(p string) string {
	p = strings.TrimSpace(os.ExpandEnv(p))
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		p = filepath.Join(home, strings.TrimLeft(p[1:], `/\`))
	}
	if !filepath.IsAbs(p) {
		return ""
	}
	return filepath.Clean(p)
}
