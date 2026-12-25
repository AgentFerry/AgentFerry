package sessions

import (
	"encoding/json"
	"sort"
	"strings"
)

// openCodeTranscript reads the conversation in message order from the same
// store the listing chose, including while a v1 to v2 migration is underway.
func openCodeTranscript(s Session, add func(bool, Part) bool) error {
	return openCodeTranscriptOf("opencode", s, add)
}

// openCodeTranscriptOf is openCodeTranscript for the agent named: OpenCode
// reads its own database, ZCode the OpenCode-shaped one it keeps beside it.
// The two share the store walk and the part decoder; only where the store
// comes from differs, and ZCode's messages are read from its own rows
// (transcript_zcode.go).
func openCodeTranscriptOf(agent string, s Session, add func(bool, Part) bool) error {
	storeMu.RLock()
	defer storeMu.RUnlock()
	if agent == "opencode" && s.WSL != "" {
		return wslOCTranscript(s, add)
	}
	// the store handles are shared with the reads that hold mu: they are
	// opened and given back under it, and read from without it
	mu.Lock()
	release := useDBs()
	var files []file
	if agent == "zcode" {
		// the listing's join counts every message of every session, and
		// took ~20s on a large database (zcode_titles.go): a transcript
		// needs the one session's rows
		f, ok := zcodeFileOf(s)
		if ok {
			files = []file{f}
		}
	} else {
		files = openCodeFiles()
	}
	mu.Unlock()
	defer func() {
		mu.Lock()
		release()
		mu.Unlock()
	}()
	for _, f := range files {
		if f.m().sid != s.ID {
			continue
		}
		if agent == "zcode" {
			if z, ok := f.m().oc.(zcDB); ok {
				return zcodeTranscriptRows(z, s.ID, add)
			}
			return ErrNoTranscript
		}
		return openCodeTranscriptRows(f.m().oc, s.ID, add)
	}
	return ErrNoTranscript
}

// openCodeTranscriptRows is the session sid of store, in message order.
func openCodeTranscriptRows(store ocStore, sid string, add func(bool, Part) bool) error {
	if v, ok := store.(ocV2DB); ok {
		rows, err := v.db.Query("SELECT type, data, time_created FROM session_message WHERE session_id=? AND type IN ('user','assistant') ORDER BY seq", sid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var role string
			var raw []byte
			var created int64
			if err := rows.Scan(&role, &raw, &created); err != nil {
				return err
			}
			var m struct {
				Text     string            `json:"text"`
				ParentID string            `json:"parentID"`
				Content  []json.RawMessage `json:"content"`
				Time     struct {
					Created int64 `json:"created"`
				} `json:"time"`
				Model struct {
					ID string `json:"id"`
				} `json:"model"`
			}
			if err := json.Unmarshal(raw, &m); err != nil {
				return err
			}
			at := atTime(ms(m.Time.Created))
			if at == "" {
				at = atTime(ms(created))
			}
			if role == "user" {
				if len(m.Content) > 0 {
					for _, p := range m.Content {
						if !openCodeTranscriptPart(role, "", at, m.ParentID, p, add) {
							return nil
						}
					}
					continue
				}
				if strings.TrimSpace(m.Text) == "" {
					continue
				}
				p := textPart(role, m.Text)
				p.At = at
				p.Parent = m.ParentID
				if !add(true, p) {
					return nil
				}
				continue
			}
			for _, p := range m.Content {
				if !openCodeTranscriptPart(role, m.Model.ID, at, m.ParentID, p, add) {
					return nil
				}
			}
		}
		return rows.Err()
	}
	var messages []ocMessage
	for _, b := range store.messages(sid) {
		var m ocMessage
		if json.Unmarshal(b, &m) == nil {
			messages = append(messages, m)
		}
	}
	sort.SliceStable(messages, func(i, j int) bool {
		if messages[i].Time.Created != messages[j].Time.Created {
			return messages[i].Time.Created < messages[j].Time.Created
		}
		return messages[i].ID < messages[j].ID
	})
	for _, m := range messages {
		at := atTime(ms(m.Time.Created))
		for _, p := range store.parts(m.ID) {
			if !openCodeTranscriptPart(m.Role, m.ModelID, at, m.ParentID, p, add) {
				return nil
			}
		}
	}
	return nil
}

// openCodeTranscriptPart tells add one part of a message; model is the
// message's own (an assistant's modelID, or model.id in OpenCode 2), said
// with each of its assistant parts (#2253).
func openCodeTranscriptPart(role, model, at, parent string, raw []byte, add func(bool, Part) bool) bool {
	say := add
	add = func(input bool, q Part) bool {
		if q.Role == "assistant" {
			q.Model = model
		}
		if q.At == "" {
			q.At = at
		}
		if q.Parent == "" {
			q.Parent = parent
		}
		return say(input, q)
	}
	var p struct {
		Type      string `json:"type"`
		Text      string `json:"text"`
		Name      string `json:"name"`
		Tool      string `json:"tool"`
		Synthetic bool   `json:"synthetic"`
		Ignored   bool   `json:"ignored"`
		State     struct {
			Input   json.RawMessage `json:"input"`
			Output  string          `json:"output"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"state"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return add(role == "user", Part{Role: role, Kind: "unknown", Extra: string(raw)})
	}
	if p.Synthetic || p.Ignored {
		return true
	}
	switch p.Type {
	case "text":
		return add(role == "user", textPart(role, p.Text))
	case "reasoning":
		return add(false, Part{Role: role, Kind: "thinking", Text: p.Text})
	case "tool":
		name := p.Name
		if name == "" {
			name = p.Tool
		}
		if !add(false, Part{Role: role, Kind: "tool_use", Name: name, Text: string(p.State.Input)}) {
			return false
		}
		if p.State.Output != "" && !add(false, Part{Role: "tool", Kind: "tool_result", Name: name, Text: p.State.Output}) {
			return false
		}
		for _, r := range p.State.Content {
			if r.Type == "text" && !add(false, Part{Role: "tool", Kind: "tool_result", Name: name, Text: r.Text}) {
				return false
			}
		}
		return true
	case "image", "file":
		return add(role == "user", Part{Role: role, Kind: "image", Text: "[image]", Placeholder: true})
	default:
		if p.Type == "" {
			return add(role == "user", Part{Role: role, Kind: "unknown", Extra: string(raw)})
		}
		return add(role == "user", Part{Role: role, Kind: "unknown", Name: p.Type, Text: p.Text, Extra: string(raw)})
	}
}
