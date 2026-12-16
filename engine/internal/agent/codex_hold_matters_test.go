package agent

import (
	"testing"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// What the Codex app holds is read, Codex switched off in agentferry or not,
// while it decides where Codex sends (sherlock_23333 on X): Codex on
// agentferry's models beside its ChatGPT sign-in with the sign-in ChatGPT,
// agentferry at the limit, or agentferry its provider for the held account. Not
// for a Codex on the sign-in ChatGPT (it is never switched), on agentferry's
// API, or not on agentferry at all.
func TestCodexHoldMatters(t *testing.T) {
	home, _ := codexHome(t, `{"tokens":{"access_token":"x","id_token":"x.e30.x"}}`, "")
	t.Cleanup(func() { codexUsedUp = func() bool { return false } })
	cx := codex(home)
	if cx.HoldMatters() {
		t.Fatal("not on agentferry: HoldMatters")
	}
	if err := cx.Fields[0].Set("fake/m1"); err != nil {
		t.Fatal(err)
	}
	if cx.HoldMatters() {
		t.Fatal("beside the sign-in, ChatGPT: HoldMatters")
	}
	codexTakesOver(t, cx)
	if !cx.HoldMatters() {
		t.Fatal("beside the sign-in, agentferry at the limit: not HoldMatters")
	}
	codexUsedUp = func() bool { return true }
	if err := cx.Sync(); err != nil {
		t.Fatal(err)
	}
	if !cx.AppOut() || !cx.HoldMatters() {
		t.Fatalf("held, agentferry its provider: AppOut %v, HoldMatters %v", cx.AppOut(), cx.HoldMatters())
	}
	// the hook the provider package asks
	if provider.CodexHoldMatters == nil {
		t.Fatal("provider.CodexHoldMatters not set")
	}
	for _, v := range []string{"", "chatgpt", "api"} {
		if err := cx.Field("login").Set(v); err != nil {
			t.Fatal(err)
		}
		if cx.HoldMatters() {
			t.Fatalf("login %s: HoldMatters", v)
		}
	}
}
