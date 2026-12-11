package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stonesfill on X: Codex was on agentferry's gateway, signed in to nothing,
// and a ChatGPT account added in agentferry (to serve its models from the
// pool) was written into Codex's auth.json, after which the Codex app
// went by that account: requires_openai_auth on agentferry's table, and a
// model picked beside the sign-in. Sign-in agentferry gateway keeps Codex and
// the app on the gateway whatever auth.json holds: agentferry its provider,
// no requires_openai_auth, through Sync, a pick, a connect and the
// account's coming and going, while agentferry API keeps the app's account.
func TestCodexGatewaySignInKeepsTheAppOnTheGateway(t *testing.T) {
	home, read := codexHome(t, "", "")
	auth := filepath.Join(home, ".codex", "auth.json")
	flag := func(cfg string) string {
		i := strings.Index(cfg, "[model_providers.agentferry]")
		if i < 0 {
			t.Fatalf("no agentferry provider table:\n%s", cfg)
		}
		rest := cfg[i+1:]
		if j := strings.Index(rest, "\n["); j >= 0 {
			rest = rest[:j]
		}
		for _, l := range strings.Split(rest, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == "requires_openai_auth" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	onGateway := func(when string) {
		t.Helper()
		cfg := read()
		if !strings.Contains(cfg, `model_provider = "agentferry"`) || flag(cfg) != "" {
			t.Fatalf("%s: agentferry Codex's provider, no requires_openai_auth:\n%s", when, cfg)
		}
	}
	cx := codex(home)
	if err := cx.Field("login").Set("gateway"); err != nil {
		t.Fatal(err)
	}
	if err := cx.Fields[0].Set("fake/m1"); err != nil {
		t.Fatal(err)
	}
	onGateway("signed in to nothing")

	// the account added in agentferry, written for a Codex signed in to nothing
	if err := os.WriteFile(auth, []byte(`{"tokens":{"access_token":"x","id_token":"x.e30.x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cx.Sync(); err != nil {
		t.Fatal(err)
	}
	onGateway("signed in by agentferry, synced")
	if !codexNoAccount() {
		t.Fatalf("an account switch is nothing the app goes by:\n%s", read())
	}
	if err := cx.Fields[0].Set("fake/m1"); err != nil {
		t.Fatal(err)
	}
	onGateway("a model picked")
	if cx.Joined() || cx.Beside() {
		t.Fatalf("joined %v, beside %v:\n%s", cx.Joined(), cx.Beside(), read())
	}
	if err := cx.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if _, err := cx.ConnectHow(); err != nil {
		t.Fatal(err)
	}
	onGateway("off and on again")
	for _, used := range []bool{true, false} {
		codexUsedUp = func() bool { return used }
		if err := cx.Sync(); err != nil {
			t.Fatal(err)
		}
		onGateway("used up " + map[bool]string{true: "yes", false: "no"}[used])
	}
	if c := cx.Check(); c != "" {
		t.Fatal(c)
	}

	// agentferry API, by contrast, gives the app its account back, and
	// agentferry gateway takes it away again
	if err := cx.Field("login").Set("api"); err != nil {
		t.Fatal(err)
	}
	if cfg := read(); flag(cfg) != "true" {
		t.Fatalf("agentferry API with room: requires_openai_auth = true:\n%s", cfg)
	}
	if err := cx.Field("login").Set("gateway"); err != nil {
		t.Fatal(err)
	}
	onGateway("back on agentferry gateway")
	if got := cx.Field("login").Get(); got != "gateway" {
		t.Fatalf("sign-in read back %q", got)
	}
}
