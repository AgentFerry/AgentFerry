package agent

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// JFunfunfun on X: Pi set by hand onto a provider of its own named agentferry
// (agentferry/<model>, at agentferry's gateway) read as connected in agentferry, which
// then wrote its own list over that provider's models on every catalog
// change, and Disconnect took the provider out. A provider named agentferry
// that agentferry didn't put there is the user's: the agent isn't connected,
// nothing drifts, and neither a sync, a rename nor Disconnect touches its
// files. Connecting it in agentferry takes it on.
func TestPiHandWiredAgentFerryProviderIsTheirs(t *testing.T) {
	syncHome(t)
	a, err := Find("pi")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(a.Path)
	models := filepath.Join(dir, "models.json")
	// Pi's own layout, as a person writes it (pi.dev docs: models.json
	// providers, settings.json defaultProvider/defaultModel)
	settingsJSON := `{
  "defaultProvider": "agentferry",
  "defaultModel": "relay/glm-4.6",
  "defaultThinkingLevel": "medium"
}
`
	modelsJSON := `{
  "providers": {
    "agentferry": {
      "baseUrl": "` + gatewayV1() + `",
      "api": "openai-completions",
      "apiKey": "sk-a-gateway-key-of-mine",
      "models": [{ "id": "relay/glm-4.6", "name": "my GLM" }]
    }
  }
}
`
	hanakoWrite(t, a.Path, settingsJSON, 0o644)
	hanakoWrite(t, models, modelsJSON, 0o644)
	same := func(when string) {
		t.Helper()
		for p, want := range map[string]string{a.Path: settingsJSON, models: modelsJSON} {
			if b, _ := os.ReadFile(p); string(b) != want {
				t.Errorf("%s rewrote %s:\n%s", when, filepath.Base(p), b)
			}
		}
	}
	if v := a.Values()["model"]; v != "agentferry/relay/glm-4.6" {
		t.Fatalf("model reads %q", v)
	}
	if a.Wired() {
		t.Fatal("a provider named agentferry written by hand reads as connected")
	}
	if d := a.Drift(); d != nil {
		t.Errorf("drift on a config agentferry never set: %+v", d)
	}
	// a provider saved: the catalog changed, every agent's list is synced
	if err := provider.Save(provider.Provider{ID: "relay2", Name: "Relay 2", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6"}}); err != nil {
		t.Fatal(err)
	}
	SyncCatalog()
	same("SyncCatalog")
	if _, err := RenameProvider("relay", "relay3"); err != nil {
		t.Fatal(err)
	}
	same("RenameProvider")
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	same("Disconnect")
	if a.Wired() {
		t.Fatal("connected after Disconnect")
	}

	// connected in agentferry, it is agentferry's: Keep (taking the config as it
	// is) leaves it so, Disconnect gives it up
	hanakoWrite(t, a.Path, `{}`, 0o644)
	os.Remove(models)
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	if !a.Wired() {
		t.Fatalf("not connected after Connect: %v", a.Values())
	}
	a.Keep()
	if !a.Wired() {
		t.Fatal("Keep took agentferry's connection away")
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if a.Wired() {
		t.Fatalf("connected after Disconnect: %v", a.Values())
	}
}

// Users who connected before this release read as connected still: an
// older agentferry recorded the model it set (applied.json), or, where Keep
// took that record away, stashed what the agent was on at Connect.
func TestPiConnectedBeforeStaysConnected(t *testing.T) {
	for _, c := range []struct {
		name string
		mark func(a *Agent)
	}{
		{"applied", func(a *Agent) { record(a.ID, "model", "agentferry/relay/glm-4.6") }},
		{"applied, model since gone", func(a *Agent) { record(a.ID, "model", "agentferry/gone/model-x") }},
		{"kept before", func(a *Agent) { stash(map[string]string{a.ID + ".connect.was": `{"model":""}`}) }},
		{"applied, then kept", func(a *Agent) { record(a.ID, "model", "agentferry/relay/glm-4.6"); a.Keep() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			syncHome(t)
			a, err := Find("pi")
			if err != nil {
				t.Fatal(err)
			}
			// as agentferry wrote it: the model field's Set, with nothing recorded
			if err := a.Field("model").Set("agentferry/relay/glm-4.6"); err != nil {
				t.Fatal(err)
			}
			if a.Wired() {
				t.Fatal("unrecorded reads as connected")
			}
			c.mark(a)
			if !a.Wired() {
				t.Fatalf("connected before, reads as not connected: %v", a.Values())
			}
		})
	}
}

// handWiredIDs are the agents whose agentferry is a provider of their own
// config, spelled agentferry (Spelled), Aside's connected natively.
var handWiredIDs = []string{"agy", "opencode", "openchamber", "mimocode", "deveco", "pi", "aside", "omo", "prime-agent", "mu", "feynman", "goose", "zed", "vscode",
	"crush", "dsh", "ds-bot", "commandcode", "fx", "omp", "hermes", "morph", "kimi", "empryo", "oi", "nanobot", "miniq", "paimon", "craft-agents", "minimax-code", "droid",
	"qoder", "qoder-cn", "grok", "kigi", "atomcode", "cline", "snow", "tuanjie-cowork", "open-code-review"}

// Every agent whose agentferry is a provider of its own config (Spelled) holds
// a provider agentferry didn't put there as the user's, as Pi does.
func TestHandWiredAgentFerryProviderSiblings(t *testing.T) {
	ids := handWiredIDs
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			if id == "aside" {
				// connected natively, Aside's provider named agentferry is
				// agentferry's by the key agentferry wrote in it; one with a key of
				// the user's is theirs (asideConnection.provider)
				settings, models := asideHome(t)
				writeFile(t, settings, `{"defaultModel":{"provider":"agentferry","modelId":"relay/glm-4.6"}}`)
				writeFile(t, models, `{"providers":{"agentferry":{"apiKey":"agentferry","baseUrl":"`+gatewayV1()+`","api":"openai-completions","models":[{"id":"relay/glm-4.6"}]}}}`)
				a, err := Find(id)
				if err != nil {
					t.Fatal(err)
				}
				if a.Wired() {
					t.Fatal("Aside's provider named agentferry, with the user's key, reads as connected")
				}
				return
			}
			syncHome(t)
			a, err := Find(id)
			if err != nil {
				t.Fatal(err)
			}
			if a.Spelled == nil {
				t.Fatal("no Spelled")
			}
			if id == "cline" {
				hanakoWrite(t, a.Path, `{"version":1,"modes":{},"providers":{},"lastUsedProvider":"openrouter"}`, 0o600)
			}
			if id == "craft-agents" {
				hanakoWrite(t, a.Path, craftUser, 0o644)
			}
			// written outside agentferry: the field's own Set, nothing recorded
			if err := a.Fields[0].Set("agentferry/relay/glm-4.6"); err != nil {
				t.Fatal(err)
			}
			if a.Wired() {
				t.Fatalf("a provider named agentferry agentferry didn't set reads as connected: %v", a.Values())
			}
			if d := a.Drift(); d != nil {
				t.Errorf("drift: %+v", d)
			}
			// the provider of its model switched off (or removed) in
			// agentferry: the agent's pick is the user's, and its file stays
			// (Howard on Discord: dsh's whole route went with it)
			was, _ := os.ReadFile(a.Path)
			moves, err := Reseat(func() error { return provider.SetOff("relay", true) })
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range moves {
				if m.Agent == a.Name {
					t.Errorf("moved: %+v", m)
				}
			}
			if now, _ := os.ReadFile(a.Path); string(now) != string(was) {
				t.Errorf("its provider switched off, %s was written:\n%s", a.Path, now)
			}
			if err := provider.SetOff("relay", false); err != nil {
				t.Fatal(err)
			}
			if err := a.Connect(); err != nil {
				t.Fatal(err)
			}
			if !a.Wired() {
				t.Fatalf("not connected after Connect: %v", a.Values())
			}
			if err := a.Disconnect(); err != nil {
				t.Fatal(err)
			}
			if a.Wired() {
				t.Fatalf("still connected after Disconnect: %v", a.Values())
			}
		})
	}
}

// setUpInAgentFerry marks agents as connected in agentferry, as Connect leaves them
// (its connect.was stash, and no switch-off of an earlier Disconnect), for
// a test that writes a connected agent's files itself.
func setUpInAgentFerry(ids ...string) {
	for _, id := range ids {
		forget(id + disconnectedKey)
		stash(map[string]string{id + ".connect.was": "{}"})
	}
}

// chen on Discord: an agent switched off whose Disconnect stopped partway
// (a write that failed after the user's say was kept) still had agentferry's
// records of setting it up, so a start's sync, the provider moves and
// dsh's round took the provider named agentferry in its config for agentferry's
// and wrote it again, the user's own of that name too. The switch-off is
// the user's say whatever those records still hold: for each agent of the
// kind, nothing agentferry does by itself writes its folder.
func TestSwitchedOffStaysOffWithStaleRecords(t *testing.T) {
	for _, id := range handWiredIDs {
		if id == "aside" { // connected natively: its own Disconnect
			continue
		}
		t.Run(id, func(t *testing.T) {
			syncHome(t)
			a, err := Find(id)
			if err != nil {
				t.Fatal(err)
			}
			if id == "cline" {
				hanakoWrite(t, a.Path, `{"version":1,"modes":{},"providers":{},"lastUsedProvider":"openrouter"}`, 0o600)
			}
			if id == "craft-agents" {
				hanakoWrite(t, a.Path, craftUser, 0o644)
			}
			if err := a.Connect(); err != nil {
				t.Fatal(err)
			}
			if !a.Wired() || !a.setUp() {
				t.Fatalf("not connected after Connect: %v", a.Values())
			}
			// a Disconnect that kept the user's say and then failed: what
			// agentferry recorded of connecting it is all still there
			stash(map[string]string{a.ID + disconnectedKey: "1"})
			if a = mustFind(t, id); a.Wired() {
				t.Error("switched off, it reads as connected")
			}
			if d := a.Drift(); d != nil {
				t.Errorf("switched off, it drifts: %+v", d)
			}
			dir := a.Dir
			if dir == "" {
				dir = filepath.Dir(a.Path)
			}
			was := filesUnder(t, dir)
			// a model added in agentferry: a sync of a connected agent writes it
			// into the agent's list
			if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6", "glm-5"}}); err != nil {
				t.Fatal(err)
			}
			SyncCatalog()
			dshWiredOnce()
			if _, err := Reseat(func() error { return provider.SetOff("relay", true) }); err != nil {
				t.Fatal(err)
			}
			now := filesUnder(t, dir)
			for p, b := range now {
				if was[p] != b {
					t.Errorf("switched off, %s was written:\n%s", p, b)
				}
			}
			for p := range was {
				if _, ok := now[p]; !ok {
					t.Errorf("switched off, %s was taken out", p)
				}
			}
			// and connecting it again takes it on
			provider.SetOff("relay", false)
			if err := mustFind(t, id).Connect(); err != nil {
				t.Fatal(err)
			}
			if a := mustFind(t, id); !a.Wired() || a.Disconnected() {
				t.Errorf("connected again: wired %v, disconnected %v", a.Wired(), a.Disconnected())
			}
		})
	}
}

// filesUnder is every file under dir by its path, with what it holds.
func filesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		out[p] = string(b)
		return nil
	})
	return out
}
