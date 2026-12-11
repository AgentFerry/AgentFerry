package sessions

// MiniMax Code's sessions (#1605): each session is a folder
// v2/sessions/<yyyy>/<mm>/<dd>/<hh-mm-ss-ms>-session_<base64 id>/ whose
// messages.jsonl holds one canonical message a line, as @minimax-ai/code
// 0.8.8 writes them:
//
//	{"message_id":"msg-…","turn_id":"turn_…","message":{
//	 "role":"user","content":[{"type":"text","text":"…"}],"timestamp":1791717525043}}
//
// An assistant message carries the provider and model that answered, its
// usage, and its content parts: text, thinking, and toolCall (name and
// arguments). A toolResult is a line of its own. A call MiniMax Code made
// through agentferry's entry is the gateway's to count, as its calls are
// (calls_minimax.go); the session itself is still listed here.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// minimaxFiles lists each session's messages.jsonl. A session's older
// generations (messages*.jsonl beside it) are the calls' concern, not the
// listing's: the active generation is the one named exactly messages.jsonl.
func minimaxFiles() []file {
	if !Reads("minimax-code") {
		return nil
	}
	var out []file
	walkLinked(minimaxSessions(), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "messages.jsonl" {
			return nil
		}
		dir := filepath.Base(filepath.Dir(p))
		f := file{agent: "minimax-code", key: "minimax-code:" + minimaxSessionID(dir), path: p, main: true}
		if stat(&f) {
			out = append(out, f)
		}
		return nil
	})
	return out
}

// mcodeContentPart is one part of a message's content: words, a thought,
// or a tool call.
type mcodeContentPart struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// mcodeMessage is MiniMax Code's canonical message.
type mcodeMessage struct {
	Role      string             `json:"role"`
	Content   json.RawMessage    `json:"content"`
	Timestamp int64              `json:"timestamp"`
	Model     string             `json:"model"`
	Provider  string             `json:"provider"`
	Usage     *piUsage           `json:"usage"`
	ToolName  string             `json:"toolName"`
	Parts     []mcodeContentPart `json:"-"`
}

// mcodeRecord is one line of messages.jsonl.
type mcodeRecord struct {
	MessageID string        `json:"message_id"`
	Message   *mcodeMessage `json:"message"`
}

// mcodeParts is a message's content as parts: newer files write a list,
// a string is one text part.
func (m *mcodeMessage) parts() []mcodeContentPart {
	if m.Parts != nil {
		return m.Parts
	}
	if len(m.Content) == 0 {
		return nil
	}
	var list []mcodeContentPart
	if json.Unmarshal(m.Content, &list) == nil {
		m.Parts = list
		return list
	}
	var one string
	if json.Unmarshal(m.Content, &one) == nil {
		m.Parts = []mcodeContentPart{{Type: "text", Text: one}}
	}
	return m.Parts
}

// mcodeText is a message's words: its text parts, in order.
func (m *mcodeMessage) text() string {
	var b strings.Builder
	for _, p := range m.parts() {
		if p.Type == "" || p.Type == "text" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// minimaxEach reads a session's messages whole, in file order.
func minimaxEach(path string, add func(mcodeRecord)) error {
	r, err := os.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	br := bufio.NewReaderSize(r, scanBuffer(r, 0))
	decoded := 0
	for {
		b, err := br.ReadBytes('\n')
		b = bytes.TrimSpace(b)
		if len(b) > 0 && b[0] == '{' {
			var rec mcodeRecord
			if json.Unmarshal(b, &rec) == nil && rec.Message != nil {
				decoded++
				add(rec)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
	}
	if decoded == 0 {
		return errors.New("no MiniMax Code message in the file")
	}
	return nil
}

// parseMiniMax reads a session's messages into the listing's state.
func parseMiniMax(f file) *state {
	s := &state{Size: f.size, Mod: f.mod.UnixNano()}
	err := minimaxEach(f.path, func(rec mcodeRecord) {
		m := rec.Message
		at := ms(m.Timestamp)
		if !at.IsZero() {
			s.saw(at, f.main)
		}
		switch m.Role {
		case "user":
			text := m.text()
			if strings.TrimSpace(text) == "" {
				return
			}
			if !at.IsZero() {
				s.day(dateOf(at)).Prompts++
			}
			if s.Title == "" {
				s.Title = title(text)
			}
		case "assistant":
			if !at.IsZero() {
				s.day(dateOf(at)).Replies++
			}
			if m.Usage != nil {
				s.useAt(at, cmpOr(m.Model, "minimax-code"), m.Usage.tokens())
			}
			for _, p := range m.parts() {
				if p.Type == "toolCall" {
					s.tool(at, p.Name, "")
				}
			}
		case "toolResult":
			s.tool(at, m.ToolName, "")
		}
	})
	if err != nil {
		return nil
	}
	s.ID = strings.TrimPrefix(f.key, "minimax-code:")
	return s
}

// minimaxArgs is a tool call's arguments as words: the JSON itself.
func minimaxArgs(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// minimaxTranscript reads a session's conversation: prompts, replies'
// words and tool calls, and tool results.
func minimaxTranscript(path string, add func(bool, Part) bool) error {
	found := false
	err := minimaxEach(path, func(rec mcodeRecord) {
		m := rec.Message
		switch m.Role {
		case "user":
			text := m.text()
			if strings.TrimSpace(text) == "" {
				return
			}
			found = true
			p := textPart("user", text)
			p.At = atTime(ms(m.Timestamp))
			add(true, p)
		case "assistant":
			at := atTime(ms(m.Timestamp))
			for _, p := range m.parts() {
				switch p.Type {
				case "", "text":
					if strings.TrimSpace(p.Text) == "" {
						continue
					}
					found = true
					part := textPart("assistant", p.Text)
					part.Model = m.Model
					part.At = at
					add(false, part)
				case "thinking":
					if strings.TrimSpace(p.Thinking) != "" {
						add(false, Part{Role: "assistant", Kind: "thinking", Text: p.Thinking, At: at})
					}
				case "toolCall":
					add(false, Part{Role: "assistant", Kind: "tool_use", Name: p.Name, Text: minimaxArgs(p.Arguments), At: at})
				default:
					if p.Type != "" {
						add(false, Part{Role: "assistant", Kind: "unknown", Name: p.Type, Text: p.Text, At: at})
					}
				}
			}
		case "toolResult":
			text := m.text()
			if strings.TrimSpace(text) == "" {
				return
			}
			add(false, Part{Role: "tool", Kind: "tool_result", Name: m.ToolName, Text: text, At: atTime(ms(m.Timestamp))})
		}
	})
	if err != nil {
		return err
	}
	if !found {
		return ErrNoTranscript
	}
	return nil
}
