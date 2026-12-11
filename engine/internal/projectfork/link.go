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

// SideItem is one session in a comparison summary. The next sync uses it
// to tell a new session from a fork, without merging either side.
type SideItem struct {
	ID    string    `json:"id"`
	Title string    `json:"title,omitempty"`
	At    time.Time `json:"at,omitzero"`
}

// Side is one project's sessions as a ferry compares them: how many, the
// newest id, and a hash of the ids, titles and times.
type Side struct {
	Count int        `json:"count"`
	Last  string     `json:"last,omitempty"`
	Hash  string     `json:"hash"`
	Items []SideItem `json:"items,omitempty"`
}

// SummaryOf is the comparison summary of sessions. The same sessions hash
// the same.
func SummaryOf(ss []FerrySession) Side {
	h := sha256.New()
	var last string
	var lastAt time.Time
	items := make([]SideItem, 0, len(ss))
	for _, s := range ss {
		fmt.Fprintf(h, "%s\n%s\n%s\n", s.ID, s.Title, s.At.UTC().Format("2006-01-02T15:04:05Z"))
		if last == "" || s.At.After(lastAt) {
			last, lastAt = s.ID, s.At
		}
		items = append(items, SideItem{ID: s.ID, Title: s.Title, At: s.At})
	}
	return Side{Count: len(ss), Last: last, Hash: hex.EncodeToString(h.Sum(nil)), Items: items}
}

func sessionsOf(items []SideItem) []FerrySession {
	out := make([]FerrySession, 0, len(items))
	for _, it := range items {
		out = append(out, FerrySession{ID: it.ID, Title: it.Title, At: it.At})
	}
	return out
}

func indexSessions(ss []FerrySession) map[string]FerrySession {
	m := map[string]FerrySession{}
	for _, s := range ss {
		if s.ID != "" {
			m[s.ID] = s
		}
	}
	return m
}

func sessionChanged(a, b FerrySession) bool {
	return a.Title != b.Title || !a.At.Equal(b.At)
}

// ClassifySessions names what two sides did since the last sync.
// "both-new" is two different sessions added; they are both kept.
// "fork" is one session continued on both sides; neither side is written.
// "delete-edit" is one side dropping a session the other changed.
// "" means there is no previous list to compare.
func ClassifySessions(beforeA, beforeB, nowA, nowB []FerrySession) string {
	a0, b0 := indexSessions(beforeA), indexSessions(beforeB)
	a1, b1 := indexSessions(nowA), indexSessions(nowB)
	if len(a0) == 0 && len(b0) == 0 {
		return ""
	}
	for id, now := range a1 {
		prev, had := a0[id]
		if !had {
			continue
		}
		other, inB := b1[id]
		oldB, hadB := b0[id]
		if inB && hadB && sessionChanged(prev, now) && sessionChanged(oldB, other) {
			return "fork"
		}
	}
	for id := range a0 {
		if _, still := a1[id]; still {
			continue
		}
		if other, inB := b1[id]; inB {
			if old, ok := b0[id]; !ok || sessionChanged(old, other) {
				return "delete-edit"
			}
		}
	}
	for id := range b0 {
		if _, still := b1[id]; still {
			continue
		}
		if now, inA := a1[id]; inA {
			if old, ok := a0[id]; !ok || sessionChanged(old, now) {
				return "delete-edit"
			}
		}
	}
	return "both-new"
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
