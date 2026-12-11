package plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestAgentFerryManifestIsReadAndMagpieWins(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "page"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "page", "index.html"), []byte("<p>hi</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hooks.js"), []byte("export {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mw.js"), []byte("export {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := `{
		"name":"demo","main":"index.js",
		"agentferry":{
			"name":"Demo","icon":"https://example.com/i.png",
			"options":{"controlPort":3580},
			"page":{"title":"Demo","file":"page/index.html"},
			"hooks":"hooks.js","middleware":"mw.js"
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	w, _ := Window(dir)
	if w == nil || w.Page == nil || w.Page.Title != "Demo" {
		t.Fatalf("page %+v", w)
	}
	mw, _ := Middleware(dir)
	if Gateway(dir) == "" || mw == "" {
		t.Fatal("hooks or middleware were not read")
	}
	if got := OptionsExample(dir)["controlPort"]; got != float64(3580) {
		t.Fatalf("controlPort = %#v", got)
	}
	if engineAgentFerry([]byte(`{"agentferry":">=1.2.3"}`)) != ">=1.2.3" {
		t.Fatal("engines.agentferry was not read")
	}
	if engineAgentFerry([]byte(`{"magpie":">=9.9.9","agentferry":">=1.2.3"}`)) != ">=9.9.9" {
		t.Fatal("engines.magpie did not win")
	}

	both := filepath.Join(t.TempDir(), "package.json")
	if err := os.MkdirAll(filepath.Dir(both), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"magpie":{"name":"From magpie","options":{"controlPort":3580}},"agentferry":{"name":"From agentferry","options":{"controlPort":1}}}`
	if err := os.WriteFile(both, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	// OptionsExample reads the directory that holds package.json.
	opt := OptionsExample(filepath.Dir(both))
	if opt["controlPort"] != float64(3580) {
		t.Fatalf("both keys: controlPort %#v", opt["controlPort"])
	}
	var doc struct {
		Magpie struct {
			Name string `json:"name"`
		} `json:"magpie"`
	}
	if json.Unmarshal(withMagpieKey([]byte(raw)), &doc) != nil || doc.Magpie.Name != "From magpie" {
		t.Fatalf("magpie block %+v", doc.Magpie)
	}
}

func TestMarketAsksTheSiteThenTheCommunity(t *testing.T) {
	t.Setenv("AGENTFERRY_PLUGIN_MARKET", "")
	got := marketSources()
	if len(got) != 2 || got[0] != siteMarketURL || got[1] != MarketURL {
		t.Fatalf("sources %v", got)
	}

	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	forgetMarketRead(t)
	var siteHits, communityHits atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		siteHits.Add(1)
		http.NotFound(w, r)
	}))
	defer site.Close()
	community := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		communityHits.Add(1)
		w.Write([]byte(`{"version":1,"plugins":[{"package":"opencode-fallback-auth","name":"Fallback","community":true}]}`))
	}))
	defer community.Close()
	old := marketSources
	marketSources = func() []string { return []string{site.URL, community.URL} }
	t.Cleanup(func() { marketSources = old })
	RefreshMarket()
	l := Market(context.Background())
	if len(l) != 1 || l[0].Name != "Fallback" || siteHits.Load() == 0 || communityHits.Load() == 0 {
		t.Fatalf("list %+v site %d community %d", l, siteHits.Load(), communityHits.Load())
	}
}
