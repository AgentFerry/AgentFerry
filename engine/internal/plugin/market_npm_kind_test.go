package plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// kindManifests is a package.json's agentferry part for each kind
// manifestKind gives, by package name; "" is one npm doesn't give.
var kindManifests = map[string]string{
	"agentferry-kind-middleware": `"agentferry":{"middleware":"mw.js"}`,
	"agentferry-kind-hooks":      `"agentferry":{"hooks":"hooks.js"}`,
	"agentferry-kind-agent":      `"main":"index.js","agentferry":{"agent":"agent.json"}`,
	"agentferry-kind-page":       `"agentferry":{"page":{"file":"page.html"}}`,
	"agentferry-kind-rules":      `"agentferry":{"privacyRules":{"command":"bin/rules","categories":[{"id":"x"}]}}`,
	"agentferry-kind-tools":      `"main":"index.js","keywords":["agentferry-tools"]`,
	"agentferry-kind-provider":   `"main":"index.js","agentferry":{"icon":"https://example.com/i.png"}`,
	// a provider with a settings page beside it stays a provider
	"agentferry-kind-provider-page": `"main":"index.js","agentferry":{"page":{"file":"settings.html"}}`,
	"agentferry-kind-down":          "",
}

// kindNPM is npm with each package's search object and the package.json of
// each version, as npm's /<name>/<version> answers it; a version with no
// package.json answers 502. It counts the package.json asks by
// name@version.
type kindNPM struct {
	mu    sync.Mutex
	objs  []json.RawMessage
	pkgs  map[string][]byte // name@version → package.json
	asked map[string]int
}

func (n *kindNPM) count(nv string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.asked[nv]
}

func (n *kindNPM) serve(t *testing.T) {
	t.Helper()
	fakeNPM(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/-/v1/search" {
			// npm's search for "agentferry" is every agentferry plugin; the
			// OpenCode and pi searches find nothing here
			if r.URL.Query().Get("text") != "agentferry" {
				w.Write([]byte(`{"objects":[],"total":0}`))
				return
			}
			from, _ := strconv.Atoi(r.URL.Query().Get("from"))
			var objs []json.RawMessage
			if from == 0 {
				objs = n.objs
			}
			b, _ := json.Marshal(map[string]any{"objects": objs, "total": len(n.objs)})
			w.Write(b)
			return
		}
		name, version, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		nv := name + "@" + version
		n.mu.Lock()
		n.asked[nv]++
		b, ok := n.pkgs[nv]
		n.mu.Unlock()
		if !ok {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		w.Write(b)
	})
}

// kindFixture is npm with agentferry-privacy-cn 0.2.1 as npm has it
// (registry.npmjs.org, 2026-12-19: its search object, maintainers left
// out, and its version's package.json), beside a package of every other
// kind and one whose package.json doesn't come.
func kindFixture(t *testing.T) *kindNPM {
	t.Helper()
	read := func(f string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "npmkind", f))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	n := &kindNPM{pkgs: map[string][]byte{}, asked: map[string]int{}}
	n.objs = append(n.objs, read("search-object-agentferry-privacy-cn.json"))
	n.pkgs["agentferry-privacy-cn@0.2.1"] = read("agentferry-privacy-cn-0.2.1.json")
	for name, agentferry := range kindManifests {
		obj, _ := json.Marshal(map[string]any{"package": map[string]any{"name": name, "version": "1.0.0", "description": "a agentferry plugin", "keywords": []string{"agentferry-plugin"}}})
		n.objs = append(n.objs, obj)
		if agentferry != "" {
			n.pkgs[name+"@1.0.0"] = []byte(`{"name":"` + name + `","version":"1.0.0",` + agentferry + `}`)
		}
	}
	return n
}

// A plugin found on npm alone carries the kind its package.json gives it,
// as a tagged repository's does (manifestKind): liuarui's
// agentferry-privacy-cn, a privacy plugin with no repository card, showed in
// Discover as a provider (plugins#2727). A package.json that didn't come
// is a kind nobody knows, never a provider.
func TestNPMHitCarriesItsKind(t *testing.T) {
	n := kindFixture(t)
	n.serve(t)
	hits, err := Search(context.Background(), "plugin")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"agentferry-privacy-cn":         "privacy",
		"agentferry-kind-middleware":    "middleware",
		"agentferry-kind-hooks":         "hooks",
		"agentferry-kind-agent":         "agent",
		"agentferry-kind-page":          "page",
		"agentferry-kind-rules":         "privacy",
		"agentferry-kind-tools":         "tools",
		"agentferry-kind-provider":      "",
		"agentferry-kind-provider-page": "",
	}
	got := map[string]Hit{}
	for _, h := range hits {
		got[h.Package] = h
	}
	for name, kind := range want {
		h, ok := got[name]
		if !ok {
			t.Errorf("%s not found: %v", name, hits)
			continue
		}
		if h.Kind != kind || h.KindUnknown {
			t.Errorf("%s: kind %q unknown %v, want %q", name, h.Kind, h.KindUnknown, kind)
		}
	}
	if h := got["agentferry-kind-down"]; h.Kind != "" || !h.KindUnknown {
		t.Errorf("a package.json that didn't come: kind %q unknown %v, want unknown", h.Kind, h.KindUnknown)
	}
	// as the Plugins page gets it
	b, _ := json.Marshal(got["agentferry-privacy-cn"])
	if !strings.Contains(string(b), `"kind":"privacy"`) || strings.Contains(string(b), "kindUnknown") {
		t.Errorf("JSON = %s", b)
	}
	b, _ = json.Marshal(got["agentferry-kind-down"])
	if !strings.Contains(string(b), `"kindUnknown":true`) {
		t.Errorf("JSON = %s", b)
	}
}

// What a version's package.json says is kept: a search typed again asks
// npm only of the one that didn't come, and a version npm has newly is
// read as it comes.
func TestNPMKindReadOncePerVersion(t *testing.T) {
	n := kindFixture(t)
	n.serve(t)
	for range 3 {
		if _, err := Search(context.Background(), "plugin"); err != nil {
			t.Fatal(err)
		}
	}
	if c := n.count("agentferry-privacy-cn@0.2.1"); c != 1 {
		t.Errorf("agentferry-privacy-cn@0.2.1 read %d times, want 1", c)
	}
	if c := n.count("agentferry-kind-down@1.0.0"); c != 3 {
		t.Errorf("a package.json that didn't come asked %d times, want 3 (once a search)", c)
	}
	// 0.3.0 says it is middleware now
	n.mu.Lock()
	n.pkgs["agentferry-privacy-cn@0.3.0"] = []byte(`{"name":"agentferry-privacy-cn","version":"0.3.0","agentferry":{"middleware":"mw.js"}}`)
	n.mu.Unlock()
	hits := []Hit{{Package: "agentferry-privacy-cn", NPM: NPM{Version: "0.3.0"}}, {Package: "agentferry-privacy-cn", NPM: NPM{Version: "0.2.1"}}}
	npmKinds(context.Background(), hits)
	if hits[0].Kind != "middleware" || hits[1].Kind != "privacy" {
		t.Errorf("kinds = %q, %q", hits[0].Kind, hits[1].Kind)
	}
	if c := n.count("agentferry-privacy-cn@0.3.0"); c != 1 {
		t.Errorf("0.3.0 read %d times, want 1", c)
	}
}

// An answer that isn't the version's package.json (a proxy's own page, a
// mirror's error in JSON) says nothing of its kind, and a package npm's
// search gave no version is not asked of at all.
func TestNPMKindOnlyFromItsOwnPackageJSON(t *testing.T) {
	n := &kindNPM{pkgs: map[string][]byte{
		"agentferry-a@1.0.0": []byte(`{"error":"not found"}`),
		"agentferry-b@1.0.0": []byte(`{"name":"agentferry-c","version":"1.0.0","agentferry":{"middleware":"mw.js"}}`),
		"agentferry-d@1.0.0": []byte(`<html>`),
	}, asked: map[string]int{}}
	n.serve(t)
	hits := []Hit{{Package: "agentferry-a", NPM: NPM{Version: "1.0.0"}}, {Package: "agentferry-b", NPM: NPM{Version: "1.0.0"}}, {Package: "agentferry-d", NPM: NPM{Version: "1.0.0"}}, {Package: "agentferry-e"}}
	npmKinds(context.Background(), hits)
	for _, h := range hits {
		if h.Kind != "" || !h.KindUnknown {
			t.Errorf("%s: kind %q unknown %v, want unknown", h.Package, h.Kind, h.KindUnknown)
		}
	}
	if c := n.count("agentferry-e@"); c != 0 {
		t.Errorf("a hit with no version asked %d times", c)
	}
}

// A package.json npm is slow to give holds the search for npmKindWait at
// most, and is unknown, not a provider.
func TestNPMKindWaitsNoLongerThanItsBudget(t *testing.T) {
	release := make(chan struct{})
	fakeNPM(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		http.Error(w, "late", http.StatusGatewayTimeout)
	})
	t.Cleanup(func() { close(release) })
	was := npmKindWait
	npmKindWait = 50 * time.Millisecond
	t.Cleanup(func() { npmKindWait = was })
	hits := []Hit{{Package: "agentferry-slow", NPM: NPM{Version: "1.0.0"}}}
	start := time.Now()
	npmKinds(context.Background(), hits)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("waited %v", d)
	}
	if hits[0].Kind != "" || !hits[0].KindUnknown {
		t.Errorf("kind %q unknown %v, want unknown", hits[0].Kind, hits[0].KindUnknown)
	}
}
