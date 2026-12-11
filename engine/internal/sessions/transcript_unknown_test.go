package sessions

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPiPartsKeepsAnUnknownBlock(t *testing.T) {
	raw := []byte(`[{"type":"text","text":"hi"},{"type":"widget","weather":"rain"}]`)
	e := piEntry{Type: "message"}
	e.Message = &struct {
		Role     string          `json:"role"`
		ToolName string          `json:"toolName"`
		Model    string          `json:"model"`
		Content  json.RawMessage `json:"content"`
	}{Role: "assistant", Content: raw}
	parts := piParts(e)
	if len(parts) != 2 || parts[0].Kind != "text" || parts[0].Text != "hi" {
		t.Fatalf("text part: %+v", parts)
	}
	if parts[1].Kind != "unknown" || parts[1].Name != "widget" || !strings.Contains(parts[1].Extra, `"weather"`) {
		t.Fatalf("unknown block dropped: %+v", parts[1])
	}
}

func TestKeepNamesWhoCutTheText(t *testing.T) {
	p, ok := keep(Part{Role: "assistant", Kind: "text", Text: strings.Repeat("a", partMax+10)})
	if !ok || p.Cut != 10 || p.CutBy != "agentferry" || len([]rune(p.Text)) != partMax {
		t.Fatalf("cut: ok=%v cut=%d by=%q len=%d", ok, p.Cut, p.CutBy, len([]rune(p.Text)))
	}
}
