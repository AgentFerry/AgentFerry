package cli

import (
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// A key+URL provider passes the agent's User-Agent on by default (#1851,
// nb5p on Discord): user-agent=agentferry sends agentferry's in its place,
// user-agent=agent goes back to the default, and a signed-in account, which
// goes as its own client, is refused agent.
func TestProviderUserAgentPair(t *testing.T) {
	p := provider.Provider{ID: "plan", Name: "Plan", Chat: "https://plan.example/v1", Key: "k"}
	if err := applyPairs(&p, []string{"user-agent=agentferry"}); err != nil || !p.AgentFerryUserAgent || p.PassesUserAgent() {
		t.Fatalf("agentferry: %v %v", p.AgentFerryUserAgent, err)
	}
	if err := applyPairs(&p, []string{"user-agent=agent"}); err != nil || p.AgentFerryUserAgent || !p.PassesUserAgent() {
		t.Fatalf("agent: %v %v", p.AgentFerryUserAgent, err)
	}
	if err := applyPairs(&p, []string{"user-agent=claude"}); err == nil || !strings.Contains(err.Error(), "agent|agentferry") {
		t.Fatalf("a made-up value: %v", err)
	}
	a := provider.Provider{ID: "zcode", Name: "ZCode", Account: &provider.Account{Agent: "zcode"}}
	if err := applyPairs(&a, []string{"user-agent=agent"}); err == nil || a.AgentFerryUserAgent {
		t.Fatalf("an account took it: %v", err)
	}
	if err := applyPairs(&a, []string{"user-agent=agentferry"}); err != nil || a.AgentFerryUserAgent {
		t.Fatalf("an account turning it off: %v %v", a.AgentFerryUserAgent, err)
	}
}

// compaction=native has a provider whose wire carries it be asked Codex's
// own compaction (#1099), compaction=agentferry goes back to agentferry's summary,
// and a provider without a Responses API is refused it.
func TestProviderCompactionPair(t *testing.T) {
	p := provider.Provider{ID: "relay", Name: "Relay", Responses: "https://relay.example/v1", Key: "k"}
	if err := applyPairs(&p, []string{"compaction=native"}); err != nil || !p.NativeCompaction {
		t.Fatalf("native: %v %v", p.NativeCompaction, err)
	}
	if err := applyPairs(&p, []string{"compaction=agentferry"}); err != nil || p.NativeCompaction {
		t.Fatalf("agentferry: %v %v", p.NativeCompaction, err)
	}
	if err := applyPairs(&p, []string{"compaction=sometimes"}); err == nil || !strings.Contains(err.Error(), "native|agentferry") {
		t.Fatalf("a made-up value: %v", err)
	}
	c := provider.Provider{ID: "chat", Name: "Chat", Chat: "https://chat.example/v1", Key: "k"}
	if err := applyPairs(&c, []string{"compaction=native"}); err == nil {
		t.Fatalf("a chat-only provider took it")
	}
	cp := provider.Provider{ID: "copilot", Name: "GitHub Copilot", Responses: "https://api.githubcopilot.com", Account: &provider.Account{Agent: "copilot"}}
	if err := applyPairs(&cp, []string{"compaction=native"}); err != nil || !cp.NativeCompaction {
		t.Fatalf("copilot: %v %v", cp.NativeCompaction, err)
	}
	goP := provider.Provider{ID: "opencode-go", Preset: "opencode-go", Name: "OpenCode Go", Responses: provider.OpenCodeGoChat, Key: "k"}
	if err := applyPairs(&goP, []string{"compaction=native"}); err == nil {
		t.Fatalf("OpenCode Go took compaction=native")
	}
	goStale := provider.Provider{ID: "opencode-go", Preset: "opencode-go", Name: "OpenCode Go", Responses: provider.OpenCodeGoChat, Key: "k", NativeCompaction: true}
	if err := applyPairs(&goStale, []string{"key=k2"}); err != nil || goStale.NativeCompaction || goStale.Key != "k2" {
		t.Fatalf("stale opencode-go key update: err=%v native=%v key=%q", err, goStale.NativeCompaction, goStale.Key)
	}
}
