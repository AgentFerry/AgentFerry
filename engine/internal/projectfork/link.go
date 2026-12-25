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
	Rev   string    `json:"rev,omitempty"`
	// Messages and LastID finish the (sessionId, messageCount,
	// lastMessageId) summary an incremental ferry exchanges (F-304).
	Messages int    `json:"messages,omitempty"`
	LastID   string `json:"lastId,omitempty"`
}

// MetaWin is a title last-write-wins kept beside the title it did not pick.
type MetaWin struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	At    time.Time `json:"at,omitzero"`
	Other string    `json:"other,omitempty"`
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
		fmt.Fprintf(h, "%s\n%s\n%s\n%s\n%d\n%s\n", s.ID, s.Title, s.At.UTC().Format("2006-01-02T15:04:05Z"), s.Rev, s.Messages, s.LastID)
		if last == "" || s.At.After(lastAt) {
			last, lastAt = s.ID, s.At
		}
		items = append(items, SideItem{ID: s.ID, Title: s.Title, At: s.At, Rev: s.Rev, Messages: s.Messages, LastID: s.LastID})
	}
	return Side{Count: len(ss), Last: last, Hash: hex.EncodeToString(h.Sum(nil)), Items: items}
}

func sessionsOf(items []SideItem) []FerrySession {
	out := make([]FerrySession, 0, len(items))
	for _, it := range items {
		out = append(out, FerrySession{ID: it.ID, Title: it.Title, At: it.At, Rev: it.Rev, Messages: it.Messages, LastID: it.LastID})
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

func contentChanged(a, b FerrySession) bool {
	if a.Rev != "" || b.Rev != "" {
		return a.Rev != b.Rev
	}
	return !a.At.Equal(b.At)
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
		if inB && hadB {
			if contentChanged(prev, now) && contentChanged(oldB, other) {
				return "fork"
			}
			if !contentChanged(prev, now) && !contentChanged(oldB, other) && prev.Title != now.Title && oldB.Title != other.Title {
				return "meta"
			}
		}
	}
	for id := range a0 {
		if _, still := a1[id]; still {
			continue
		}
		if other, inB := b1[id]; inB {
			if old, ok := b0[id]; !ok || contentChanged(old, other) || old.Title != other.Title {
				return "delete-edit"
			}
		}
	}
	for id := range b0 {
		if _, still := b1[id]; still {
			continue
		}
		if now, inA := a1[id]; inA {
			if old, ok := a0[id]; !ok || contentChanged(old, now) || old.Title != now.Title {
				return "delete-edit"
			}
		}
	}
	return "both-new"
}

// MetaWinners picks the later title when both sides renamed the same
// session and neither conversation body changed. The other title is kept.
func MetaWinners(beforeA, beforeB, nowA, nowB []FerrySession) []MetaWin {
	a0, b0 := indexSessions(beforeA), indexSessions(beforeB)
	a1, b1 := indexSessions(nowA), indexSessions(nowB)
	var out []MetaWin
	for id, now := range a1 {
		prev, had := a0[id]
		other, inB := b1[id]
		oldB, hadB := b0[id]
		if !had || !inB || !hadB {
			continue
		}
		if contentChanged(prev, now) || contentChanged(oldB, other) {
			continue
		}
		if prev.Title == now.Title || oldB.Title == other.Title {
			continue
		}
		win, loser := now, other
		if other.At.After(now.At) {
			win, loser = other, now
		}
		out = append(out, MetaWin{ID: id, Title: win.Title, At: win.At, Other: loser.Title})
	}
	return out
}

// Link is the last ferry between two folders. Leaving bidirectional
// clears Bidirectional and does not delete files.
type Link struct {
	From          string    `json:"from"`
	To            string    `json:"to"`
	Bidirectional bool      `json:"bidirectional,omitempty"`
	Source        Side      `json:"source"`
	Target        Side      `json:"target"`
	Meta          []MetaWin `json:"meta,omitempty"`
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

// LinkOf is the folder's last ferry record, when it has one.
func LinkOf(dir string) (Link, bool) { return readLink(dir) }

// DiffSide counts the source's conversations that are new or changed since
// the last ferry. New means an id the record did not have; changed means
// the content fingerprint (Rev), message count or last message id moved.
func DiffSide(old, now Side) (added, changed int) {
	was := map[string]SideItem{}
	for _, it := range old.Items {
		was[it.ID] = it
	}
	for _, it := range now.Items {
		prev, ok := was[it.ID]
		if !ok {
			added++
			continue
		}
		if prev.Rev != it.Rev || prev.Title != it.Title || prev.Messages != it.Messages || prev.LastID != it.LastID {
			changed++
		}
	}
	return added, changed
}
