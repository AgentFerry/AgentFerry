package agentdocs

import (
	"os"
	"testing"
)

func TestDocsCopyMatchesTheEmbeddedMap(t *testing.T) {
	embedded, err := os.ReadFile("agents.yaml")
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile("../../../docs/agents/agents.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if string(embedded) != string(copied) {
		t.Fatal("docs/agents/agents.yaml is not the embedded map")
	}
	all, err := Agents()
	if err != nil || len(all) < 20 {
		t.Fatalf("map: %v %d", err, len(all))
	}
}
