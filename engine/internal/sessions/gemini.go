package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Gemini CLI keeps its sessions as chats in ~/.gemini/tmp/<project>/chats/
// (traces_gemini.go reads the same files for usage): session-*.json is the
// whole conversation as a rewritten snapshot, session-*.jsonl its
// append-only form — a metadata line, message lines, and $set/$patch/
// $rewindTo records the trace reader understands. Each message has a type
// ("user", "gemini", "error"), a timestamp, its content and, for a reply,
// the model, its tokens and the tools it called.
//
// Until this listing Gemini was found and its usage counted, but its
// sessions never showed (the Sessions page's consent listed an agent with
// nothing behind it). The 8 hex characters a file's name ends in are the
// first of its sessionId; the sessionId itself is inside.

// geminiFiles are Gemini CLI's sessions: one file per conversation.
func geminiFiles() []file {
	var out []file
	for _, f := range geminiTraceFiles() {
		stem := strings.TrimSuffix(filepath.Base(f.path), filepath.Ext(f.path))
		f.key = "gemini:" + stem
		f.main = true
		out = append(out, f)
	}
	return out
}

// geminiHashDir is a project folder named by its cwd's SHA-256: Gemini
// names the folder after the path it started in, hashed, so the path
// itself is not recoverable; sessions there have no folder (Cwd).
func geminiHashDir(dir string) bool {
	if len(dir) != 64 {
		return false
	}
	for i := 0; i < len(dir); i++ {
		if c := dir[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

type geminiTokens struct {
	Input    int `json:"input"`
	Output   int `json:"output"`
	Cached   int `json:"cached"`
	Thoughts int `json:"thoughts"`
}

type geminiTool struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Args      json.RawMessage `json:"args"`
	Result    json.RawMessage `json:"result"`
	Status    string          `json:"status"`
	Timestamp time.Time       `json:"timestamp"`
}

type geminiMsg struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Model     string          `json:"model"`
	Timestamp time.Time       `json:"timestamp"`
	Content   json.RawMessage `json:"content"`
	Tokens    *geminiTokens   `json:"tokens"`
	ToolCalls []geminiTool    `json:"toolCalls"`
}

type geminiRecord struct {
	Kind      string      `json:"kind"`
	SessionID string      `json:"sessionId"`
	Start     time.Time   `json:"startTime"`
	Last      time.Time   `json:"lastUpdated"`
	Summary   string      `json:"summary"`
	Messages  []geminiMsg `json:"messages"`
	Set       *struct {
		SessionID string      `json:"sessionId"`
		Messages  []geminiMsg `json:"messages"`
	} `json:"$set"`
	Rewind string `json:"$rewindTo"`
	// a message line of a .jsonl session is a message itself
	geminiMsg
}

// geminiSummaryOf is the session name Gemini keeps beside the messages.
// The first user prompt names the session only when this is empty.
func geminiSummaryOf(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return ""
	}
	line := b
	if i := bytes.IndexByte(b, '\n'); i >= 0 && !bytes.Contains(b[:i], []byte(`"messages"`)) {
		line = b[:i]
	}
	var d struct {
		Summary string `json:"summary"`
	}
	if json.Unmarshal(line, &d) != nil {
		return ""
	}
	return strings.TrimSpace(d.Summary)
}

// geminiEach calls add for each of a file's messages in order, each id
// once: a snapshot is one record, an append-only file a line per record.
func geminiEach(path string, add func(geminiMsg)) (sessionID string, start, last time.Time, err error) {
	r, err := os.Open(path)
	if err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	defer r.Close()
	if !strings.HasSuffix(path, ".jsonl") {
		b, err := io.ReadAll(io.LimitReader(r, 64<<20))
		if err != nil {
			return "", time.Time{}, time.Time{}, err
		}
		var d geminiRecord
		if json.Unmarshal(b, &d) == nil && d.Messages != nil {
			// one snapshot
			sessionID, start, last = d.SessionID, d.Start, d.Last
			for _, m := range d.Messages {
				add(m)
			}
			return sessionID, start, last, nil
		}
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			return "", time.Time{}, time.Time{}, err
		}
	}
	seen := map[string]bool{}
	decoded := 0
	each := func(m geminiMsg) {
		if m.ID != "" {
			if seen[m.ID] {
				return
			}
			seen[m.ID] = true
		}
		add(m)
	}
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		b, err := br.ReadBytes('\n')
		b = bytes.TrimSpace(b)
		if len(b) > 0 && b[0] == '{' {
			var d geminiRecord
			if json.Unmarshal(b, &d) == nil {
				decoded++
				if d.SessionID != "" {
					sessionID = d.SessionID
				}
				if !d.Start.IsZero() {
					start = d.Start
				}
				if !d.Last.IsZero() {
					last = d.Last
				}
				for _, m := range d.Messages {
					each(m)
				}
				if d.Set != nil {
					if d.Set.SessionID != "" {
						sessionID = d.Set.SessionID
					}
					for _, m := range d.Set.Messages {
						each(m)
					}
				}
				if d.Type != "" { // a message line of the append-only form
					each(d.geminiMsg)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return sessionID, start, last, err
		}
	}
	if decoded == 0 {
		return sessionID, start, last, errors.New("no Gemini session record in the file")
	}
	return sessionID, start, last, nil
}

// geminiSaid is a message's content as parts. A string is one text part.
// A list keeps text, thinking, a function response, and any other block.
func geminiSaid(role string, m geminiMsg) []Part {
	at := atTime(m.Timestamp)
	if len(m.Content) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		p := textPart(role, s)
		p.At = at
		return []Part{p}
	}
	var raws []json.RawMessage
	if json.Unmarshal(m.Content, &raws) != nil {
		return []Part{{Role: role, Kind: "unknown", Extra: string(m.Content), At: at}}
	}
	var parts []Part
	for _, raw := range raws {
		var b struct {
			Text             string `json:"text"`
			Thought          string `json:"thought"`
			FunctionResponse *struct {
				ID       string          `json:"id"`
				Name     string          `json:"name"`
				Response json.RawMessage `json:"response"`
			} `json:"functionResponse"`
		}
		if json.Unmarshal(raw, &b) != nil {
			parts = append(parts, Part{Role: role, Kind: "unknown", Extra: string(raw), At: at})
			continue
		}
		switch {
		case b.FunctionResponse != nil:
			parts = append(parts, Part{Role: "tool", Kind: "tool_result", Name: b.FunctionResponse.Name, Text: geminiArgs(b.FunctionResponse.Response), CallID: b.FunctionResponse.ID, At: at})
		case strings.TrimSpace(b.Thought) != "":
			parts = append(parts, Part{Role: role, Kind: "thinking", Text: b.Thought, At: at})
		case strings.TrimSpace(b.Text) != "":
			p := textPart(role, b.Text)
			p.At = at
			parts = append(parts, p)
		default:
			parts = append(parts, Part{Role: role, Kind: "unknown", Extra: string(raw), At: at})
		}
	}
	return parts
}

// geminiText is a message's content as words: a string in the versions
// this was written against, a list of parts in newer ones.
func geminiText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return ""
}

// geminiCwd is the folder a session ran in, from Gemini's projects.json,
// which names a folder only when the user ran it in a named one; a
// hashed folder's path isn't kept anywhere.
func geminiCwd(projectDir string) string {
	if geminiHashDir(projectDir) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(geminiTmpDir()), "projects.json"))
	if err != nil {
		return ""
	}
	var p struct {
		Projects map[string]string `json:"projects"`
	}
	if json.Unmarshal(b, &p) != nil {
		return ""
	}
	for path, name := range p.Projects {
		if strings.EqualFold(name, projectDir) {
			return path
		}
	}
	return ""
}

// parseGemini reads a Gemini session file into the listing's state.
func parseGemini(f file) *state {
	s := &state{Size: f.size, Mod: f.mod.UnixNano()}
	projectDir := filepath.Base(filepath.Dir(filepath.Dir(f.path)))
	if summary := geminiSummaryOf(f.path); summary != "" {
		s.Title = title(summary)
	}
	sessionID, start, last, err := geminiEach(f.path, func(m geminiMsg) {
		if m.Timestamp.IsZero() {
			return
		}
		s.saw(m.Timestamp, f.main)
		switch m.Type {
		case "user":
			text := geminiText(m.Content)
			if strings.TrimSpace(text) == "" {
				return
			}
			s.day(dateOf(m.Timestamp)).Prompts++
			if s.Title == "" {
				// the first prompt is sometimes Gemini's own context block,
				// tagged: the words without the tags name it
				if t := title(text); strings.HasPrefix(t, "<") {
					s.Title = untagged(text)
				} else {
					s.Title = t
				}
			}
		case "gemini":
			s.day(dateOf(m.Timestamp)).Replies++
			if m.Tokens != nil {
				s.useAt(m.Timestamp, cmpOr(m.Model, "gemini"), Tokens{
					Input:     max(0, m.Tokens.Input-m.Tokens.Cached),
					Output:    m.Tokens.Output + m.Tokens.Thoughts,
					CacheRead: m.Tokens.Cached,
				})
			}
			for _, t := range m.ToolCalls {
				s.tool(m.Timestamp, t.Name, "")
			}
		}
	})
	if err != nil {
		// not a Gemini session this reader knows, or one it could not read:
		// the scan health says so, and the listing leaves it out
		return nil
	}
	if sessionID == "" {
		sessionID = strings.TrimPrefix(f.key, "gemini:")
	}
	if s.ID == "" {
		s.ID = sessionID
	}
	if s.Start.IsZero() && !start.IsZero() {
		s.saw(start, f.main)
	}
	if !last.IsZero() && last.After(s.Last) {
		s.saw(last, f.main)
	}
	s.Cwd = geminiCwd(projectDir)
	if s.Cwd != "" {
		s.own().CwdFrom = "project-list"
	} else if geminiHashDir(projectDir) {
		s.own().CwdFrom = "hashed-dir"
	}
	return s
}

// cmpOr is cmp.Or for these two.
func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// geminiArgs is a tool call's arguments: a JSON string holding JSON in
// the versions this was written against, the JSON itself in newer ones.
func geminiArgs(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// geminiTranscript reads a session's conversation: each prompt, and each
// reply's words and tool calls.
func geminiTranscript(path string, add func(bool, Part) bool) error {
	found := false
	_, _, _, err := geminiEach(path, func(m geminiMsg) {
		switch m.Type {
		case "user":
			said := geminiSaid("user", m)
			if len(said) == 0 {
				return
			}
			found = true
			for _, p := range said {
				add(true, p)
			}
		case "gemini":
			said := geminiSaid("assistant", m)
			if len(said) > 0 || len(m.ToolCalls) > 0 {
				found = true
			}
			for _, p := range said {
				p.Model = m.Model
				add(false, p)
			}
			for _, t := range m.ToolCalls {
				call := Part{Role: "assistant", Kind: "tool_use", Name: t.Name, Text: geminiArgs(t.Args), Args: string(t.Args), CallID: t.ID, At: atTime(t.Timestamp)}
				if call.At == "" {
					call.At = atTime(m.Timestamp)
				}
				add(false, call)
				if body := geminiArgs(t.Result); strings.TrimSpace(body) != "" {
					add(false, Part{Role: "tool", Kind: "tool_result", Name: t.Name, Text: body, CallID: t.ID, At: atTime(t.Timestamp)})
				}
			}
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
