package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// chen on Discord (Windows, 0.1.6578): with DeepSeek Harness switched off
// in Agents, each start of agentferry put its provider "agentferry" back in dsh's
// config, over the user's own provider of that name (a agentferry in Docker),
// and the user had to rename theirs. agentferry told its route from the
// user's by the name alone, and went by whether it had set dsh up: a
// switch-off that stopped partway (a write that failed) or found agentferry's
// route already gone left that record, so the sync and the 30s round took
// the user's provider for agentferry's and wrote agentferry's over it.

// dshOwnAgentFerry is a provider the user added in dsh's Models page and named
// agentferry: a agentferry of their own, in Docker on another machine.
const dshOwnAgentFerry = "# Your patch layer for this dsh profile.\n" +
	"- id: llm-pi-ai\n  name: \"@deepseek-ai/dsh-llm-pi-ai\"\n  config:\n    providers:\n" +
	"      agentferry:\n        displayName: Docker\n        apiKeyEnv: AGENTFERRY_API_KEY\n        api: openai-completions\n" +
	"        baseURL: http://nas.lan:17625/v1\n        models:\n          - id: foo/bar\n            name: Bar\n" +
	"- id: agent-default-model\n  config:\n    provider: agentferry\n    model: foo/bar\n"

// dshOffLeavesOwnAgentFerry writes the user's own agentferry into dsh's profile,
// runs what agentferry does by itself at a start and while it runs (the
// catalog sync, the 30s round), and checks the file is as the user wrote
// it and the switch reads off.
func dshOffLeavesOwnAgentFerry(t *testing.T, home, web string) {
	t.Helper()
	if err := os.WriteFile(web, []byte(dshOwnAgentFerry), 0o644); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()
	if trouble := dshWiredOnce(); trouble != "" {
		t.Logf("round: %s", trouble)
	}
	if got, _ := os.ReadFile(web); string(got) != dshOwnAgentFerry {
		t.Errorf("dsh switched off: the user's own provider agentferry was written over:\n%s", got)
	}
	if a := dsh(home); a.Wired() {
		t.Error("dsh switched off reads as connected")
	}
}

// A switch-off whose writes failed partway: the user's say stands, and
// nothing agentferry does by itself takes a provider named agentferry for its own.
func TestDshOffAfterAFailedDisconnect(t *testing.T) {
	home, dir, web := dshHandHome(t)
	os.WriteFile(web, []byte(dshProfileTemplate), 0o644)
	a := dsh(home)
	if err := a.Pick("model", "agentferry/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	if !a.Wired() {
		t.Fatal("not connected")
	}
	// dsh's key store can't be written (held by the running app): the
	// switch-off fails after the user's say is kept
	creds := filepath.Join(dir, ".credentials.yaml")
	os.Remove(creds)
	if err := os.Mkdir(creds, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := dsh(home).Disconnect(); err == nil {
		t.Fatal("the switch-off didn't fail: the test makes nothing of it")
	}
	os.Remove(creds)
	if !dsh(home).Disconnected() {
		t.Fatal("the switch-off left no mark")
	}
	dshOffLeavesOwnAgentFerry(t, home, web)
	// and switching it off again finishes it
	if err := dsh(home).Disconnect(); err != nil {
		t.Fatal(err)
	}
	if !dsh(home).Disconnected() {
		t.Error("switching off again took the user's say out")
	}
	dshOffLeavesOwnAgentFerry(t, home, web)
}

// A switch-off after agentferry's route was taken out by hand in dsh: nothing
// of agentferry's is left to take out, and that agentferry had set it up goes too.
func TestDshOffWithItsRouteGone(t *testing.T) {
	home, _, web := dshHandHome(t)
	os.WriteFile(web, []byte(dshProfileTemplate), 0o644)
	a := dsh(home)
	if err := a.Pick("model", "agentferry/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(web, []byte(dshProfileTemplate), 0o644)
	if err := dsh(home).Disconnect(); err != nil {
		t.Fatal(err)
	}
	dshOffLeavesOwnAgentFerry(t, home, web)
}
