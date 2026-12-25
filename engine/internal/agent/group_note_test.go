package agent

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/catalog"
	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/provider"
)

// asterwyx on X: the note the user writes on a routing group (its editor's
// 备注) is the group's description in an agent's own list, Claude Code's
// /model here, beside its label ("Noted · routing group"), and a group
// without one is described as before. Writing a note changes the row at the next
// write, and agentferry's own picker keeps its words (Option.Note).
func TestGroupNoteDescribesItInClaudePicker(t *testing.T) {
	home := syncHome(t)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6"}}); err != nil {
		t.Fatal(err)
	}
	for _, g := range []provider.Group{
		{ID: "noted", Name: "Noted", Note: "fast, cheap", Members: []string{"relay/glm-4.6"}},
		{ID: "plain", Name: "Plain", Members: []string{"relay/glm-4.6"}},
	} {
		if err := provider.SaveGroup(g); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(home, ".claude", "settings.json")
	writeFile(t, path, `{}`)
	if err := claude(home).Apply("model", "relay/glm-4.6"); err != nil {
		t.Fatal(err)
	}
	catalog.Changed = SyncCatalog
	t.Cleanup(func() { catalog.Changed = nil })
	rows := func() map[string]string {
		t.Helper()
		var p struct {
			Options []struct{ Model, Label, Description string }
		}
		raw, _ := edit.GetJSON(path, "modelPicker")
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatalf("modelPicker: %v\n%s", err, readFile(path))
		}
		out := map[string]string{}
		for _, o := range p.Options {
			out[o.Model] = o.Description
		}
		return out
	}
	got := rows()
	if got["group/noted"] != "fast, cheap · via agentferry" || got["group/plain"] != "via agentferry" {
		t.Fatalf("the groups' rows: %q", got)
	}
	for _, o := range viaAgentFerry("claude", "") {
		if o.Ref == "group/noted" && o.Note != "routing group · via agentferry" {
			t.Errorf("agentferry's picker notes the group %q", o.Note)
		}
	}
	if err := provider.SaveGroup(provider.Group{ID: "plain", Name: "Plain", Note: "long context", Members: []string{"relay/glm-4.6"}}); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()
	if got := rows()["group/plain"]; got != "long context · via agentferry" {
		t.Errorf("a note written later: %q", got)
	}
}
