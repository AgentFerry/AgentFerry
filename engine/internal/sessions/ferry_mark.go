package sessions

import "strings"

// ferrySourceNames are the names an agent shows for itself. A carried
// project or conversation uses these so the target can say where it came from.
var ferrySourceNames = map[string]string{
	"claude":         "Claude Code",
	"claude-desktop": "Claude Desktop",
	"codex":          "Codex",
	"opencode":       "OpenCode",
	"grok":           "Grok Build",
	"pi":             "Pi",
	"omp":            "oh-my-pi",
	"gemini":         "Gemini CLI",
	"qwen":           "Qwen Code",
	"droid":          "Droid",
	"cline":          "Cline",
	"cursor":         "Cursor",
	"kimi":           "Kimi Code",
	"agy":            "Antigravity CLI",
	"antigravity":    "Antigravity",
	"qoder":          "Qoder",
	"qoder-cn":       "Qoder CN",
	"codebuddy":      "CodeBuddy",
	"workbuddy":      "WorkBuddy",
	"workbuddy-ai":   "WorkBuddy AI",
	"raft":           "Raft",
	"cindy":          "Cindy",
	"trae-cn":        "TRAE CN",
	"zcode":          "ZCode",
	"dsh":            "DeepSeek Harness",
}

// FerrySourceName is the name shown for agent id.
func FerrySourceName(id string) string {
	if n, ok := ferrySourceNames[id]; ok {
		return n
	}
	if strings.TrimSpace(id) == "" {
		return "another agent"
	}
	return id
}

// FerryNote is the sentence a target project file shows. It does not
// contain the hidden loop mark.
func FerryNote(from string) string {
	return "Ferried from " + FerrySourceName(from) + "."
}

// FerryTitle adds the source in front of a title the target agent shows.
// A title that already starts with that prefix is left as it is.
func FerryTitle(from, title string) string {
	prefix := "From " + FerrySourceName(from) + ": "
	title = strings.TrimSpace(title)
	if strings.HasPrefix(title, prefix) {
		return title
	}
	if title == "" {
		return strings.TrimSuffix(prefix, ": ")
	}
	return prefix + title
}
