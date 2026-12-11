package sessions

// Readers for the agents whose files were listed but not shown: Droid's
// jsonl, Cline's messages.json, dsh's event log, and Alma's database.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func droidTranscript(path string, add func(bool, Part) bool) error {
	id := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if err := droidFile(path, "", add); err != nil {
		return err
	}
	// A subagent's file sits beside the session and names it. A fork is a
	// session of its own (its file starts with the lines it copied) and is
	// not folded in here.
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".jsonl") || name == filepath.Base(path) {
			continue
		}
		p := filepath.Join(dir, name)
		if !droidCalledBy(p, id) {
			continue
		}
		if err := droidFile(p, strings.TrimSuffix(name, ".jsonl"), add); err != nil {
			return err
		}
	}
	return nil
}

func droidCalledBy(path, id string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b, _ := bufio.NewReaderSize(f, 64<<10).ReadBytes('\n')
	var h struct {
		Calling string `json:"callingSessionId"`
	}
	return json.Unmarshal(bytes.TrimSpace(b), &h) == nil && h.Calling == id
}

func droidFile(path, sub string, add func(bool, Part) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	for sc.Scan() {
		b := bytes.TrimSpace(sc.Bytes())
		if len(b) == 0 || b[0] != '{' {
			continue
		}
		var line struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			Message   struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(b, &line) != nil || line.Type == "" {
			if !add(false, Part{Kind: "unknown", Extra: string(b)}) {
				return nil
			}
			continue
		}
		if line.Type != "message" {
			if line.Type == "session_start" {
				continue
			}
			if !add(false, Part{Kind: "unknown", Name: line.Type, Extra: string(b), At: line.Timestamp}) {
				return nil
			}
			continue
		}
		role := line.Message.Role
		if role == "" {
			role = "assistant"
		}
		parts := withAt(claudeParts(line.Message.Content, role), line.Timestamp)
		if len(parts) == 0 {
			parts = []Part{{Role: role, Kind: "unknown", Name: "message", Extra: string(b), At: line.Timestamp}}
		}
		input := role == "user"
		for _, p := range parts {
			if sub != "" && p.By == "" {
				p.By = "subagent"
				if p.Name == "" {
					p.Name = sub
				}
			}
			if !add(input, p) {
				return nil
			}
		}
	}
	return sc.Err()
}

func clineTranscript(path string, add func(bool, Part) bool) error {
	since := clineForkSince(path)
	if err := clineMessages(path, since, "", add); err != nil {
		return err
	}
	id := filepath.Base(filepath.Dir(path))
	if filepath.Base(path) != id+".messages.json" {
		return nil
	}
	sibs, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.messages.json"))
	for _, p := range sibs {
		if p == path {
			continue
		}
		sub := strings.TrimSuffix(filepath.Base(p), ".messages.json")
		if err := clineMessages(p, time.Time{}, sub, add); err != nil {
			return err
		}
	}
	return nil
}

func clineForkSince(path string) time.Time {
	id := filepath.Base(filepath.Dir(path))
	b, err := os.ReadFile(filepath.Join(filepath.Dir(path), id+".json"))
	if err != nil {
		return time.Time{}
	}
	var m clineManifest
	if json.Unmarshal(b, &m) != nil || m.Metadata.Fork == nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339Nano, m.Metadata.Fork.ForkedAt)
	return t
}

func clineMessages(path string, since time.Time, sub string, add func(bool, Part) bool) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc struct {
		Messages []clineMessage `json:"messages"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	for _, m := range doc.Messages {
		at := ms(m.TS)
		if !since.IsZero() && at.Before(since) {
			continue
		}
		role := m.Role
		if role == "" {
			role = "assistant"
		}
		stamp := ""
		if !at.IsZero() {
			stamp = at.UTC().Format(time.RFC3339Nano)
		}
		parts := withAt(claudeParts(m.Content, role), stamp)
		if len(parts) == 0 && len(bytes.TrimSpace(m.Content)) > 0 {
			parts = []Part{{Role: role, Kind: "unknown", Extra: string(m.Content), At: stamp}}
		}
		model := ""
		if m.ModelInfo != nil {
			model = m.ModelInfo.ID
		}
		input := role == "user"
		for _, p := range parts {
			if model != "" && p.Role == "assistant" {
				p.Model = model
			}
			if sub != "" && p.By == "" {
				p.By = "subagent"
				if p.Name == "" {
					p.Name = sub
				}
			}
			if !add(input, p) {
				return nil
			}
		}
	}
	return nil
}

func dshTranscript(path string, add func(bool, Part) bool) error {
	if err := dshOne(path, false, add); err != nil {
		return err
	}
	h, ok := dshReadHead(path)
	if !ok || h.DelegationDepth > 0 || h.ID == "" {
		return nil
	}
	// Only a session in the folder dsh named for it. A file elsewhere is
	// this session alone, not a scan of whatever directory it sits in.
	if filepath.Base(filepath.Dir(path)) != dshSegment(h.ID) {
		return nil
	}
	project := filepath.Dir(filepath.Dir(path))
	entries, err := os.ReadDir(project)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		child := dshLatestFile(filepath.Join(project, e.Name()))
		if child == "" || child == path {
			continue
		}
		ch, ok := dshReadHead(child)
		if !ok || ch.ParentSession != h.ID || ch.DelegationDepth == 0 {
			continue
		}
		if err := dshOne(child, true, add); err != nil {
			return err
		}
	}
	return nil
}

func dshLatestFile(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	best, gen := "", -1
	var bestMod time.Time
	for _, e := range entries {
		m := dshName.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n := 0
		if m[1] != "" {
			n, _ = strconv.Atoi(m[1])
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if n < gen || n == gen && !info.ModTime().After(bestMod) {
			continue
		}
		best, gen, bestMod = filepath.Join(dir, e.Name()), n, info.ModTime()
	}
	return best
}

func dshOne(path string, sub bool, add func(bool, Part) bool) error {
	r, err := dshOpen(path)
	if err != nil {
		return err
	}
	defer r.Close()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	var head dshHead
	skipSeed := false
	for sc.Scan() {
		b := bytes.TrimSpace(sc.Bytes())
		if len(b) == 0 || b[0] != '{' {
			continue
		}
		var e dshEvent
		if json.Unmarshal(b, &e) != nil || e.Type == "" {
			// A packed row of a streamed reply has no type of its own.
			// Keep a text field when one is there; skip the rest rather
			// than showing every chunk as a message.
			if text := dshJSONString(b, "text"); text != "" {
				if !add(false, Part{Role: "assistant", Kind: "text", Text: text}) {
					return nil
				}
			}
			continue
		}
		if e.Type == "session" {
			_ = json.Unmarshal(b, &head)
			skipSeed = head.Version >= 2 && head.IsSeeded
			continue
		}
		if skipSeed {
			if e.Type == "session/end-seed" {
				skipSeed = false
			}
			continue
		}
		if head.Version > 0 && head.Version < 2 && e.Seq != nil && *e.Seq < head.SeedLength {
			continue
		}
		at := ""
		if t := ms(e.Time); !t.IsZero() {
			at = t.UTC().Format(time.RFC3339Nano)
		}
		by := ""
		if sub {
			by = "subagent"
		} else if e.Data.Source.Kind != "" && e.Data.Source.Kind != "user" {
			by = e.Data.Source.Kind
		}
		switch e.Type {
		case "user/message":
			parts := withSeq(withAt(claudeParts(e.Data.Content, "user"), at), dshSeq(e.Seq))
			if len(parts) == 0 && len(bytes.TrimSpace(e.Data.Content)) > 0 {
				parts = withSeq([]Part{{Role: "user", Kind: "unknown", Extra: string(e.Data.Content), At: at}}, dshSeq(e.Seq))
			}
			for _, p := range parts {
				if by != "" && p.By == "" {
					p.By = by
				}
				if !add(true, p) {
					return nil
				}
			}
		case "assistant/message":
			model := e.Data.Message.Source.Model
			raw := e.Data.Content
			if len(bytes.TrimSpace(raw)) == 0 || string(raw) == "null" {
				raw = e.Data.Message.Content
			}
			parts := withSeq(withAt(claudeParts(raw, "assistant"), at), dshSeq(e.Seq))
			if len(parts) == 0 {
				if text := dshStreamText(e.Data.Stream); text != "" {
					parts = withSeq([]Part{{Role: "assistant", Kind: "text", Model: model, Text: text, At: at}}, dshSeq(e.Seq))
				}
			}
			if len(parts) == 0 {
				parts = withSeq([]Part{{
					Role:  "assistant",
					Kind:  "unknown",
					Name:  "assistant/message",
					Model: model,
					Text:  "This event records the model and token use, not the reply text.",
					Extra: string(b),
					At:    at,
				}}, dshSeq(e.Seq))
			}
			for _, p := range parts {
				if model != "" && p.Model == "" {
					p.Model = model
				}
				if by != "" && p.By == "" {
					p.By = by
				}
				if !add(false, p) {
					return nil
				}
			}
		case "tool/call":
			p := Part{Role: "assistant", Kind: "tool_use", Name: e.Data.Name, Text: e.Data.Arguments, Args: e.Data.Arguments, At: at, Seq: dshSeq(e.Seq)}
			if by != "" {
				p.By = by
			}
			if !add(false, p) {
				return nil
			}
		case "tool/result":
			text := string(e.Data.Content)
			if text == "" || text == "null" {
				text = e.Data.Arguments
			}
			p := Part{Role: "tool", Kind: "tool_result", Name: e.Data.Name, Text: text, At: at, Seq: dshSeq(e.Seq)}
			if !add(false, p) {
				return nil
			}
		// Bookkeeping, not something said: a turn boundary, the session's
		// title, the end of a fork's seed, and the model call that only
		// names the session. The seed itself is skipped above.
		case "turn/start", "turn/end", "session/title", "session/end-seed", "session/title-llm-request":
		default:
			p := Part{Kind: "unknown", Name: e.Type, Extra: string(b), At: at, Seq: dshSeq(e.Seq)}
			if by != "" {
				p.By = by
			}
			if !add(false, p) {
				return nil
			}
		}
	}
	return sc.Err()
}

// dshStreamText is the reply a newer assistant/message stored as chunks
// when message.content is empty: text-chunks.texts, and a block-end's text.
func dshSeq(n *int64) int {
	if n == nil || *n <= 0 || *n > int64(^uint(0)>>1) {
		return 0
	}
	return int(*n)
}

func dshStreamText(raw json.RawMessage) string {
	var chunks []struct {
		Type  string   `json:"type"`
		Texts []string `json:"texts"`
		Chunk struct {
			Block struct {
				Text string `json:"text"`
			} `json:"block"`
		} `json:"chunk"`
	}
	if json.Unmarshal(raw, &chunks) != nil {
		return ""
	}
	var b strings.Builder
	for _, c := range chunks {
		for _, t := range c.Texts {
			b.WriteString(t)
		}
		if c.Type != "text-chunks" && c.Chunk.Block.Text != "" && b.Len() == 0 {
			b.WriteString(c.Chunk.Block.Text)
		}
	}
	return b.String()
}

func dshJSONString(b []byte, key string) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	raw, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}

func almaTranscript(s Session, add func(bool, Part) bool) error {
	path, id, ok := strings.Cut(s.Path, "#")
	if !ok || id == "" {
		return ErrNoTranscript
	}
	if u, err := url.QueryUnescape(id); err == nil {
		id = u
	}
	db := openDB(path)
	if db == nil {
		return ErrNoTranscript
	}
	rows, err := db.Query(`SELECT message, COALESCE(timestamp, ''), COALESCE(metadata, '{}'), COALESCE(parent_tool_call_id, ''), COALESCE(parent_id, '')
		FROM chat_messages WHERE thread_id = ? ORDER BY timestamp, rowid`, id)
	if err != nil {
		rows, err = db.Query(`SELECT message, COALESCE(timestamp, ''), COALESCE(metadata, '{}'), COALESCE(parent_tool_call_id, '')
			FROM chat_messages WHERE thread_id = ? ORDER BY timestamp, rowid`, id)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	wide := len(cols) >= 5
	for rows.Next() {
		var raw, at, meta, parent, msgParent string
		var scanErr error
		if wide {
			scanErr = rows.Scan(&raw, &at, &meta, &parent, &msgParent)
		} else {
			scanErr = rows.Scan(&raw, &at, &meta, &parent)
		}
		if scanErr != nil {
			continue
		}
		var md almaMeta
		_ = json.Unmarshal([]byte(meta), &md)
		if md.Indicator {
			continue
		}
		var m struct {
			Role  string `json:"role"`
			Parts []struct {
				Type     string          `json:"type"`
				Text     string          `json:"text"`
				ToolName string          `json:"toolName"`
				Input    json.RawMessage `json:"input"`
				Output   json.RawMessage `json:"output"`
			} `json:"parts"`
		}
		if json.Unmarshal([]byte(raw), &m) != nil {
			if !add(false, Part{Kind: "unknown", Extra: raw, At: at, Parent: msgParent}) {
				return nil
			}
			continue
		}
		role := m.Role
		if role == "" {
			role = "assistant"
		}
		by := ""
		if parent != "" {
			by = "subagent"
		}
		if len(m.Parts) == 0 {
			if !add(role == "user", Part{Role: role, Kind: "unknown", Extra: raw, At: at, By: by, Parent: msgParent}) {
				return nil
			}
			continue
		}
		for _, p := range m.Parts {
			for _, part := range almaOne(role, by, p.Type, p.Text, p.ToolName, p.Input, p.Output) {
				part.At = at
				if part.Parent == "" {
					part.Parent = msgParent
				}
				if !add(role == "user", part) {
					return nil
				}
			}
		}
	}
	return rows.Err()
}

func almaOne(role, by, kind, text, tool string, input, output json.RawMessage) []Part {
	switch {
	case kind == "text":
		return []Part{{Role: role, Kind: "text", Text: text, By: by}}
	case kind == "reasoning" || kind == "thinking":
		return []Part{{Role: role, Kind: "thinking", Text: text, By: by}}
	case kind == "file" || kind == "image":
		return []Part{{Role: role, Kind: "image", Text: "[image]", Placeholder: true, By: by}}
	case kind == "dynamic-tool" || strings.HasPrefix(kind, "tool-"):
		name := tool
		if n, ok := strings.CutPrefix(kind, "tool-"); ok && name == "" {
			name = n
		}
		out := []Part{{Role: "assistant", Kind: "tool_use", Name: name, Text: almaBody(input), Args: almaBody(input), By: by}}
		if body := almaBody(output); body != "" {
			out = append(out, Part{Role: "tool", Kind: "tool_result", Name: name, Text: body, By: by})
		}
		return out
	default:
		return []Part{{Role: role, Kind: "unknown", Name: kind, Text: text, By: by}}
	}
}

func almaBody(raw json.RawMessage) string {
	if len(bytes.TrimSpace(raw)) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
