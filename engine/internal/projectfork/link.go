package projectfork

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Side is one project's sessions as a ferry compares them: how many, the
// newest id, and a hash of the ids, titles and times.
type Side struct {
	Count int    `json:"count"`
	Last  string `json:"last,omitempty"`
	Hash  string `json:"hash"`
}

// SummaryOf is the comparison summary of sessions. The same sessions hash
// the same.
func SummaryOf(ss []FerrySession) Side {
	h := sha256.New()
	var last string
	var lastAt time.Time
	for _, s := range ss {
		fmt.Fprintf(h, "%s\n%s\n%s\n", s.ID, s.Title, s.At.UTC().Format("2006-01-02T15:04:05Z"))
		if last == "" || s.At.After(lastAt) {
			last, lastAt = s.ID, s.At
		}
	}
	return Side{Count: len(ss), Last: last, Hash: hex.EncodeToString(h.Sum(nil))}
}

// Link is the last ferry between two folders. Leaving bidirectional
// clears Bidirectional and does not delete files.
type Link struct {
	From          string `json:"from"`
	To            string `json:"to"`
	Bidirectional bool   `json:"bidirectional,omitempty"`
	Source        Side   `json:"source"`
	Target        Side   `json:"target"`
}

func linkPath(dir string) string {
	return filepath.Join(dir, ".agentferry", "link.json")
}

func readLink(dir string) (Link, bool) {
	b, err := os.ReadFile(linkPath(dir))
	if err != nil {
		return Link{}, false
	}
	var l Link
	if json.Unmarshal(b, &l) != nil {
		return Link{}, false
	}
	return l, true
}

func saveLink(dir string, l Link) error {
	if err := os.MkdirAll(filepath.Dir(linkPath(dir)), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(linkPath(dir), append(b, '\n'), 0o644)
}

func leaveLink(dir string) error {
	l, ok := readLink(dir)
	if !ok {
		return errors.New("there is no sync to leave")
	}
	l.Bidirectional = false
	return saveLink(dir, l)
}
