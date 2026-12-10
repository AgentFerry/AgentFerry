package agent

import (
	"path/filepath"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/gateway"
	"github.com/agentferry/agentferry/engine/internal/provider"
)

// provider.ClaudeThroughAgentFerry, which keeps Claude Code's sign-in where the
// user put it while its requests go through the gateway (oreoft on
// Discord), is told by Claude Code's own settings.json: its
// ANTHROPIC_BASE_URL at the gateway, whether Claude Code sends agentferry's key
// or its claude.ai sign-in there; not at Anthropic's or with none.
func TestClaudeThroughAgentFerryReadsItsSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	path := filepath.Join(home, ".claude", "settings.json")

	if provider.ClaudeThroughAgentFerry() {
		t.Fatal("no settings.json, and Claude Code counted routed through agentferry")
	}
	for _, c := range []struct {
		settings string
		want     bool
	}{
		{`{"env": {"ANTHROPIC_BASE_URL": "` + gateway.URL() + `", "ANTHROPIC_AUTH_TOKEN": "` + gateway.Token + `"}}`, true},
		// its claude.ai sign-in kept: the connectors work, and the
		// requests still go through agentferry
		{`{"env": {"ANTHROPIC_BASE_URL": "` + gateway.URL() + `", "ANTHROPIC_AUTH_TOKEN": ""}}`, true},
		{`{"env": {"ANTHROPIC_BASE_URL": "https://api.anthropic.com"}}`, false},
		{`{"model": "opus"}`, false},
	} {
		writeFile(t, path, c.settings)
		if got := provider.ClaudeThroughAgentFerry(); got != c.want {
			t.Errorf("%s: routed through agentferry %v, want %v", c.settings, got, c.want)
		}
	}
}
