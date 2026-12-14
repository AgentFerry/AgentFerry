// Package timeline merges the copies of one conversation that different
// computers of an account pushed. The server stores a copy per device; a
// conversation continued on two computers has two rows that share a history
// and then differ. Merge reads them as one timeline for display — it never
// writes the merge back, so no computer's copy is overwritten.
package timeline

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/agentferry/agentferry/server/internal/proto"
)

// Copy is one computer's stored session: what the server kept from its push,
// with the payload as the client read it.
type Copy struct {
	Device     string
	DeviceName string
	Title      string
	Hash       string
	Last       time.Time
	Pushed     time.Time
	Payload    json.RawMessage
}

// payload is the part of archive.Session Merge reads. The other fields are
// already in the row's metadata.
type payload struct {
	Title string            `json:"title"`
	Cut   bool              `json:"cut"`
	Parts []json.RawMessage `json:"parts"`
}

// Merge builds the timeline of one conversation from its copies. Copies are
// ordered by computer name so the answer is stable. The parts every copy
// holds in the same place are shown once; after the first difference each
// computer's remaining parts follow, labelled with the computer. Metadata
// (title) is the latest push's, and the newest copy supplies it.
func Merge(agent, key string, copies []Copy) proto.Timeline {
	out := proto.Timeline{
		Agent:  agent,
		Key:    key,
		Parts:  []proto.TimelinePart{},
		Copies: []proto.TimelineCopy{},
	}
	if len(copies) == 0 {
		return out
	}
	cs := append([]Copy(nil), copies...)
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].DeviceName != cs[j].DeviceName {
			return cs[i].DeviceName < cs[j].DeviceName
		}
		return cs[i].Device < cs[j].Device
	})

	docs := make([]payload, len(cs))
	complete := true
	for i, c := range cs {
		if len(c.Payload) > 0 {
			if err := json.Unmarshal(c.Payload, &docs[i]); err != nil {
				// A payload the server cannot read is a copy whose content it
				// does not know, not an empty conversation.
				complete = false
			}
		}
		if docs[i].Cut {
			complete = false
		}
	}

	// The longest run of parts every copy has at the same position, compared
	// by what they mean (JSON object order does not matter), not by bytes.
	shared := 0
	for i := 0; ; i++ {
		if i >= len(docs[0].Parts) {
			break
		}
		want := canon(docs[0].Parts[i])
		same := true
		for _, d := range docs[1:] {
			if i >= len(d.Parts) || canon(d.Parts[i]) != want {
				same = false
				break
			}
		}
		if !same {
			break
		}
		shared++
	}
	out.Shared = shared

	for _, raw := range docs[0].Parts[:shared] {
		out.Parts = append(out.Parts, parsePart(raw))
	}

	// After the shared prefix each copy may continue on its own. One copy
	// with nothing after the prefix adds no branch.
	labelled := len(cs) > 1
	for i, c := range cs {
		for _, raw := range docs[i].Parts[shared:] {
			p := parsePart(raw)
			if labelled {
				p.Device = c.Device
			}
			out.Parts = append(out.Parts, p)
		}
	}

	out.Diverged = diverged(docs)
	out.Complete = complete

	// The title is the latest push's, as the rest of the account's metadata
	// resolves: the newest copy that has one. Ties break on the later
	// conversation, then the computer's name.
	var titled *Copy
	for i := range cs {
		title := cs[i].Title
		if title == "" {
			title = docs[i].Title
		}
		if title == "" {
			continue
		}
		if titled == nil || newerCopy(cs[i], *titled) {
			c := cs[i]
			c.Title = title
			titled = &c
		}
	}
	if titled != nil {
		out.Title = titled.Title
	}

	for i, c := range cs {
		tc := proto.TimelineCopy{
			Device:     c.Device,
			DeviceName: c.DeviceName,
			Title:      c.Title,
			Hash:       c.Hash,
			Parts:      len(docs[i].Parts),
			Last:       c.Last,
			Pushed:     c.Pushed,
			Cut:        docs[i].Cut,
		}
		if tc.Title == "" {
			tc.Title = docs[i].Title
		}
		out.Copies = append(out.Copies, tc)
	}
	return out
}

func newerCopy(a, b Copy) bool {
	if !a.Pushed.Equal(b.Pushed) {
		return a.Pushed.After(b.Pushed)
	}
	if !a.Last.Equal(b.Last) {
		return a.Last.After(b.Last)
	}
	if a.DeviceName != b.DeviceName {
		return a.DeviceName < b.DeviceName
	}
	return a.Device < b.Device
}

// diverged reports whether the copies are not all the same conversation.
func diverged(docs []payload) bool {
	if len(docs) < 2 {
		return false
	}
	first := signature(docs[0])
	for _, d := range docs[1:] {
		if signature(d) != first {
			return true
		}
	}
	return false
}

func signature(d payload) string {
	b := make([]byte, 0, 64*len(d.Parts))
	for _, raw := range d.Parts {
		// A separator that cannot appear in canonical JSON keeps [a, b] from
		// reading as [ab, ""].
		b = append(b, canon(raw)...)
		b = append(b, 0)
	}
	return string(b)
}

// canon is a part's meaning as one byte string: the same JSON object with
// its keys in the same order whatever order the client wrote them in.
func canon(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(raw)
	}
	return string(b)
}

func parsePart(raw json.RawMessage) proto.TimelinePart {
	var p proto.TimelinePart
	if err := json.Unmarshal(raw, &p); err != nil {
		// Keep what the copy said rather than dropping the part: the display
		// can show it, and a missing part would misstate the conversation.
		p.Text = string(raw)
	}
	return p
}
