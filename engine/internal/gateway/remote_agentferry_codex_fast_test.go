package gateway

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// A agentferry bridged to another that has a Codex subscription is offered
// Fast and Ultrafast on the Codex models the other's accounts serve so,
// as that agentferry is (an X report: "桥接到下游的 agentferry, 下游 agentferry 的路由
// 组也无法开启 fast 模式"). The other's list says the tiers its accounts
// have, and nothing the vendor's doesn't: here the Pro account serves
// gpt-6-luna Ultrafast (tierAccounts). The gateway is both computers', as
// in TestRemoteAgentFerryOffersUltrafast.
func TestRemoteAgentFerryOffersCodexTiers(t *testing.T) {
	tierAccounts(t, nil, nil)
	h := New().Handler()
	remote := httptest.NewServer(h)
	t.Cleanup(remote.Close)

	codex, err := provider.Find("codex")
	if err != nil {
		t.Fatal(err)
	}
	if !provider.CanFast(*codex, "gpt-6-luna") || !provider.UltraOn(*codex, "gpt-6-luna", provider.UltraModels()) {
		t.Fatal("the remote's own Codex should offer gpt-6-luna Fast and Ultrafast")
	}

	id, err := provider.Add(provider.Provider{ID: "office", Name: "Office", Preset: provider.RemoteAgentFerryPreset,
		Chat: strings.TrimPrefix(remote.URL, "http://")})
	if err != nil {
		t.Fatal(err)
	}
	office, err := provider.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := office.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	m := "codex/gpt-6-luna"
	if got := provider.RemoteTiers(*office, m); !slices.Equal(got, []string{"priority", "ultrafast"}) {
		t.Errorf("the remote's list should say %s's tiers, priority and ultrafast; got %v", m, got)
	}
	if !provider.CanFast(*office, m) {
		t.Errorf("%s should be offered Fast through the remote agentferry", m)
	}
	if !provider.CanUltra(*office, m) {
		t.Errorf("%s should be offered Ultrafast through the remote agentferry", m)
	}
}
