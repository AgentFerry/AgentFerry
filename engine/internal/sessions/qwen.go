package sessions

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/agentferry/agentferry/engine/internal/appdir"
)

// Qwen Code keeps one JSONL file per session at
// ~/.qwen/projects/<sanitized cwd>/chats/<session id>.jsonl
// (getProjectDir in packages/core/src/config/storage.ts, QwenLM/qwen-code).
// Each line is a ChatRecord: uuid, parentUuid, sessionId, timestamp, type
// (user, assistant, tool_result, system), cwd, and message.parts. A part is
// text, a functionCall, or a functionResponse. QWEN_HOME relocates the tree.
// The project list in projects.json is not where these chats live.

func qwenHome() string {
	if d := strings.TrimSpace(appdir.Getenv("QWEN_HOME")); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".qwen")
}

// qwenProjectID is sanitizeCwd: on Windows the path is lowercased, then
// every character that is not a letter or digit becomes "-".
func qwenProjectID(cwd string) string {
	if runtime.GOOS == "windows" {
		cwd = strings.ToLower(cwd)
	}
	var b strings.Builder
	for _, r := range cwd {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "project"
	}
	return b.String()
}

func qwenFiles() []file {
	if !Reads("qwen") {
		return nil
	}
	paths, _ := SessionGlob(filepath.Join(qwenHome(), "projects", "*", "chats", "*.jsonl"))
	var out []file
	for _, p := range paths {
		id := strings.TrimSuffix(filepath.Base(p), ".jsonl")
		f := file{agent: "qwen", key: "qwen:" + id, path: p, main: true}
		if stat(&f) {
			out = append(out, f)
		}
	}
	return out
}

type qwenPart struct {
	Text         string `json:"text"`
	FunctionCall *struct {
		ID   string          `json:"id"`
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"functionCall"`
	FunctionResponse *struct {
		ID       string          `json:"id"`
		Name     string          `json:"name"`
		Response json.RawMessage `json:"response"`
	} `json:"functionResponse"`
}

type qwenLine struct {
	SessionID  string    `json:"sessionId"`
	ParentUUID string    `json:"parentUuid"`
	Timestamp  time.Time `json:"timestamp"`
	Type       string    `json:"type"`
	Subtype    string    `json:"subtype"`
	Cwd        string    `json:"cwd"`
	Message    struct {
		Parts []qwenPart `json:"parts"`
	} `json:"message"`
	SystemPayload struct {
		CustomTitle string `json:"customTitle"`
	} `json:"systemPayload"`
}

func qwenEach(path string, add func(qwenLine)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		b := sc.Bytes()
		if len(b) == 0 || b[0] != '{' {
			continue
		}
		var line qwenLine
		if json.Unmarshal(b, &line) != nil || line.Type == "" {
			continue
		}
		add(line)
	}
	return sc.Err()
}

func parseQwen(f file) *state {
	s := &state{Size: f.size, Mod: f.mod.UnixNano()}
	id := strings.TrimSuffix(filepath.Base(f.path), ".jsonl")
	err := qwenEach(f.path, func(l qwenLine) {
		if l.SessionID != "" {
			id = l.SessionID
		}
		if !l.Timestamp.IsZero() {
			s.saw(l.Timestamp, true)
		}
		if s.Cwd == "" && l.Cwd != "" {
			s.Cwd = l.Cwd
		}
		switch l.Type {
		case "system":
			if l.Subtype == "custom_title" && strings.TrimSpace(l.SystemPayload.CustomTitle) != "" {
				s.own().Named = title(l.SystemPayload.CustomTitle)
			}
		case "user":
			text := qwenText(l)
			if strings.TrimSpace(text) == "" {
				return
			}
			s.day(dateOf(l.Timestamp)).Prompts++
			if s.Title == "" {
				s.Title = title(text)
			}
		case "assistant":
			s.day(dateOf(l.Timestamp)).Replies++
			for _, p := range l.Message.Parts {
				if p.FunctionCall != nil && p.FunctionCall.Name != "" {
					s.tool(l.Timestamp, p.FunctionCall.Name, "")
				}
			}
		}
	})
	if err != nil {
		return nil
	}
	s.ID = id
	return s
}

func qwenText(l qwenLine) string {
	var b strings.Builder
	for _, p := range l.Message.Parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func qwenTranscript(path string, add func(bool, Part) bool) error {
	found := false
	err := qwenEach(path, func(l qwenLine) {
		at := ""
		if !l.Timestamp.IsZero() {
			at = atTime(l.Timestamp)
		}
		role := "assistant"
		if l.Type == "user" || l.Type == "tool_result" {
			role = "user"
		}
		parent := strings.TrimSpace(l.ParentUUID)
		for _, p := range l.Message.Parts {
			switch {
			case p.FunctionCall != nil:
				found = true
				add(false, Part{Role: "assistant", Kind: "tool_use", Name: p.FunctionCall.Name, Text: geminiArgs(p.FunctionCall.Args), Args: string(p.FunctionCall.Args), CallID: p.FunctionCall.ID, At: at, Parent: parent})
			case p.FunctionResponse != nil:
				found = true
				add(false, Part{Role: "tool", Kind: "tool_result", Name: p.FunctionResponse.Name, Text: qwenResponse(p.FunctionResponse.Response), CallID: p.FunctionResponse.ID, At: at, Parent: parent})
			case strings.TrimSpace(p.Text) != "":
				found = true
				part := textPart(role, p.Text)
				part.At = at
				part.Parent = parent
				add(role == "user", part)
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

func qwenResponse(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var box struct {
		Output string `json:"output"`
	}
	if json.Unmarshal(raw, &box) == nil && box.Output != "" {
		return box.Output
	}
	return geminiArgs(raw)
}
