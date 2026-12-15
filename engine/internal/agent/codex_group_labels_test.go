package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/catalog"
	"github.com/agentferry/agentferry/engine/internal/provider"
)

// #10092: in Codex CLI's /model, a group agentferry found (auto/<model>) and a
// group of the user's own (group/<id>) named the same read alike, so the
// picker couldn't say which one a pick asked for. The catalog agentferry writes
// for a Codex naming it its provider (agentferry-models.json) tells them apart,
// as the gateway's own list does (codexApart): each says the ref it is
// picked by, auto/sol and group/manual, in its display_name alone.
func TestCodexLocalCatalogTellsSameNamedGroupsApart(t *testing.T) {
	home := syncHome(t)
	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"sol":{"id":"sol","name":"Sol"}}}}`), 0o644)
	catalog.Reset()
	for _, id := range []string{"relay", "relay2"} {
		if err := provider.Save(provider.Provider{ID: id, Name: id, Catalog: "zai", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"sol"}}); err != nil {
			t.Fatal(err)
		}
	}
	// agentferry finds auto/sol for the model two providers serve; a group of
	// the user's own is named the same as it
	if err := provider.SaveGroup(provider.Group{ID: "manual", Name: "Sol", Members: []string{"relay/sol"}}); err != nil {
		t.Fatal(err)
	}
	codexCat := filepath.Join(home, ".codex", "agentferry-models.json")
	writeFile(t, filepath.Join(home, ".codex", "config.toml"), "model = \"auto/sol\"\nmodel_provider = \"agentferry\"\nmodel_catalog_json = \""+tomlString(codexCat)+"\"\n")
	writeFile(t, codexCat, `{"models":[]}`)
	SyncCatalog()
	var cx struct {
		Models []struct {
			Slug string `json:"slug"`
			Name string `json:"display_name"`
		} `json:"models"`
	}
	if err := json.Unmarshal([]byte(readFile(codexCat)), &cx); err != nil {
		t.Fatal(err)
	}
	shown := map[string]string{}
	for _, m := range cx.Models {
		shown[m.Slug] = m.Name
	}
	if shown["auto/sol"] == "" || shown["group/manual"] == "" {
		t.Fatalf("both groups are not in agentferry-models.json: %v", shown)
	}
	if shown["auto/sol"] == shown["group/manual"] {
		t.Errorf("auto/sol and group/manual read alike in Codex's picker: %q", shown["auto/sol"])
	}
}

// #10092's sibling: T3 Code's agentferry · Codex instance is handed a Codex
// catalog of its own (agentferry-codex-models.json), written by the same
// codexcat.CatalogAt, so two alike-named groups were one row in its picker
// too. It says each one's ref, as Codex's own list does.
func TestT3CodexCatalogTellsSameNamedGroupsApart(t *testing.T) {
	home := syncHome(t)
	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"sol":{"id":"sol","name":"Sol"}}}}`), 0o644)
	catalog.Reset()
	for _, id := range []string{"relay", "relay2"} {
		if err := provider.Save(provider.Provider{ID: id, Name: id, Catalog: "zai", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"sol"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SaveGroup(provider.Group{ID: "manual", Name: "Sol", Members: []string{"relay/sol"}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".t3", "userdata", "agentferry-codex-models.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := t3CodexCatalogPut(filepath.Join(home, ".t3", "userdata", "settings.json")); err != nil {
		t.Fatal(err)
	}
	var cx struct {
		Models []struct {
			Slug string `json:"slug"`
			Name string `json:"display_name"`
		} `json:"models"`
	}
	if err := json.Unmarshal([]byte(readFile(path)), &cx); err != nil {
		t.Fatal(err)
	}
	shown := map[string]string{}
	for _, m := range cx.Models {
		shown[m.Slug] = m.Name
	}
	if shown["auto/sol"] == "" || shown["group/manual"] == "" {
		t.Fatalf("both groups are not in T3 Code's catalog: %v", shown)
	}
	if shown["auto/sol"] == shown["group/manual"] {
		t.Errorf("auto/sol and group/manual read alike in T3 Code's picker: %q", shown["auto/sol"])
	}
}
