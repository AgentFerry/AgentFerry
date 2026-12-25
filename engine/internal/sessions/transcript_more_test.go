package sessions

import (
	"strings"
	"testing"
	"time"
)

func joined(parts []Part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Role)
		b.WriteString("|")
		b.WriteString(p.Kind)
		b.WriteString("|")
		b.WriteString(p.Name)
		b.WriteString("|")
		b.WriteString(p.By)
		b.WriteString("|")
		b.WriteString(p.Text)
		b.WriteString("\n")
	}
	return b.String()
}

func TestUntimedSessionsSortAfterTimed(t *testing.T) {
	late := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	ss := []Session{{ID: "none"}, {ID: "start", Start: start}, {ID: "last", Last: late}}
	ss = append([]Session(nil), ss...)
	sortSessions(ss)
	if ss[0].ID != "last" || ss[1].ID != "start" || ss[2].ID != "none" {
		t.Fatalf("order %s %s %s", ss[0].ID, ss[1].ID, ss[2].ID)
	}
	if !RecordedAt(Session{}).IsZero() {
		t.Fatal("a session with no time has one")
	}
	only := Session{Start: start}
	if !RecordedAt(only).Equal(start) {
		t.Fatal("start should stand in when last was not recorded")
	}
}

func sortSessions(ss []Session) {
	for i := 1; i < len(ss); i++ {
		j := i
		for j > 0 && Newer(ss[j], ss[j-1]) {
			ss[j], ss[j-1] = ss[j-1], ss[j]
			j--
		}
	}
}
