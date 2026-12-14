package agent

import (
	"testing"

	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/gateway"
	"github.com/agentferry/agentferry/engine/internal/provider"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// #4574 (ggbdpq): two agentferrys wrote stash.json at once, and the one that
// read it first wrote it back without the other's claude.model_budgets.
// The modelSettings rows agentferry had written for Claude Desktop's ids then
// had no record, read as the user's own, and were never written again: a
// 1M model under Full window stayed at 272000. stash.json is now held
// across processes (TestStashKeepsWhatAnotherAgentFerryWroteMeanwhile); a row
// already left so, under an id only agentferry makes and at a window agentferry
// writes, is agentferry's again. A row of another value there is the user's.
func TestClaudeUnrecordedBudgetsReclaimed(t *testing.T) {
	home, path := desktopWindowSandbox(t)
	ids := map[string]string{}
	for _, e := range provider.Catalog() {
		ids[e.ID] = gateway.DesktopID(e)
	}
	glm := ids["v/glm"]
	if !gateway.AgentFerryAlias(glm) {
		t.Fatalf("v/glm is listed to Desktop as %q, not an id of agentferry's", glm)
	}
	const theirs = "mythos-agentferry-2113000650"
	if !gateway.AgentFerryAlias(theirs) {
		t.Fatalf("%s is not an id of agentferry's", theirs)
	}
	if err := settings.Save(settings.Settings{FullContext: true}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, `{"theme":"dark","modelSettings":{"`+glm+`":{"autoCompactWindow":272000},"`+theirs+`":{"autoCompactWindow":150000},"mine":{"autoCompactWindow":272000}}}`)
	forget("claude.model_budgets")
	if err := claudeDesktop(home).Field("provider").Set("agentferry"); err != nil {
		t.Fatal(err)
	}
	if err := claude(home).Sync(); err != nil {
		t.Fatal(err)
	}
	if v, _ := edit.GetJSON(path, budgetPath(glm)); v == "272000" {
		t.Fatalf("the 1M GLM is still held to 272000 under Full window: %s", readFile(path))
	}
	for k, want := range map[string]string{theirs: "150000", "mine": "272000"} {
		if v, _ := edit.GetJSON(path, budgetPath(k)); v != want {
			t.Errorf("the user's %s: %q; want %q: %s", k, v, want, readFile(path))
		}
	}
}
