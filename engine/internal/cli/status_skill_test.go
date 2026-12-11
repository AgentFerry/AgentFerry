package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The agentferry-api skill (internal/gateway/testdata/agentferry-api, the
// gateway's TestAgentFerryAPISkillMatchesTheHandlers) tells an agent that
// agentferry wasn't wired into to find the gateway by `agentferry status --json`'s
// url: the field is the one that command writes.
func TestStatusJSONHasTheURLTheAPISkillReads(t *testing.T) {
	b, err := os.ReadFile("../gateway/testdata/agentferry-api/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "`agentferry status --json` prints its `url`") || !strings.Contains(statusUsage, "--json") {
		t.Fatal("the skill names another way to find the gateway")
	}
	out, err := json.Marshal(status{URL: "http://127.0.0.1:17625"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if json.Unmarshal(out, &m); m["url"] != "http://127.0.0.1:17625" {
		t.Fatalf("agentferry status --json writes %s", out)
	}
}
