// Package marks keeps a star and tags for a conversation on this computer.
// The agent's own files are not changed. The file is session-marks.json in
// agentferry's config directory, on every system.
package marks

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Mark is one conversation's star and tags.
type Mark struct {
	Agent string   `json:"agent"`
	ID    string   `json:"id"`
	Star  bool     `json:"star,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

// Load reads the marks at path. A missing file is an empty list.
func Load(path string) ([]Mark, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []Mark{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Mark
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Mark{}
	}
	return out, nil
}

// Save writes one mark. An empty star and no tags removes it. The same
// agent and id does not create a second row.
func Save(path string, m Mark) error {
	m.Agent = strings.TrimSpace(m.Agent)
	m.ID = strings.TrimSpace(m.ID)
	if m.Agent == "" || m.ID == "" {
		return errors.New("a mark needs an agent and a session id")
	}
	var tags []string
	seen := map[string]bool{}
	for _, t := range m.Tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] || len(t) > 40 {
			continue
		}
		seen[t] = true
		tags = append(tags, t)
		if len(tags) == 8 {
			break
		}
	}
	m.Tags = tags
	all, err := Load(path)
	if err != nil {
		return err
	}
	out := make([]Mark, 0, len(all)+1)
	for _, old := range all {
		if old.Agent == m.Agent && old.ID == m.ID {
			continue
		}
		out = append(out, old)
	}
	if m.Star || len(m.Tags) > 0 {
		out = append(out, m)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}
