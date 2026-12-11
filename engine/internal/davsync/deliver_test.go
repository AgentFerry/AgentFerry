package davsync

import (
	"testing"

	"github.com/agentferry/agentferry/engine/internal/access"
	"github.com/agentferry/agentferry/engine/internal/backup"
	"github.com/agentferry/agentferry/engine/internal/provider"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

func TestPublicSyncLeavesKeysHere(t *testing.T) {
	keys := []access.Key{{ID: "k", Secret: "sk-gateway", Masked: "sk-…way"}}
	searches := []provider.SearchAPI{{Vendor: "tavily", Key: "tvly-secret"}}
	proxies := []settings.NamedProxy{{ID: "p", Pass: "pw", Key: "pem"}}
	signins := &provider.SignIns{Codex: "account"}
	in := backup.Bundle{
		Keys: true,
		Providers: []provider.Provider{{
			ID: "a", Key: "sk-secret", SecretAccessKey: "secret", SessionToken: "token",
			KeyAccessKeys: map[string]provider.KeyAccessKey{"k": {}},
		}},
		GatewayKeys: &keys,
		Searches:    &searches,
		Proxies:     &proxies,
		SignIns:     signins,
	}
	got := deliverKeys(Config{Public: true}, in)
	p := got.Providers[0]
	if p.Key != "" || p.SecretAccessKey != "" || p.SessionToken != "" || p.KeyAccessKeys != nil {
		t.Fatalf("public sync carried a provider secret: %+v", p)
	}
	if got.Keys || got.KeyDelivery != "proxy" || got.SignIns != nil {
		t.Fatalf("delivery %+v sign-ins %v", got.KeyDelivery, got.SignIns != nil)
	}
	if (*got.GatewayKeys)[0].Secret != "" || (*got.GatewayKeys)[0].Masked != "sk-…way" {
		t.Fatalf("gateway key %+v", (*got.GatewayKeys)[0])
	}
	if (*got.Searches)[0].Key != "" || (*got.Proxies)[0].Pass != "" || (*got.Proxies)[0].Key != "" {
		t.Fatal("a search key or a proxy password left the computer")
	}
	if in.Providers[0].Key != "sk-secret" {
		t.Fatal("the public sync changed the bundle this computer keeps")
	}
	lan := deliverKeys(Config{}, in)
	if lan.Providers[0].Key != "sk-secret" || lan.KeyDelivery != "" {
		t.Fatalf("LAN sync dropped the key: %+v", lan.Providers[0])
	}
}
