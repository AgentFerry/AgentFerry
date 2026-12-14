package provider

import (
	"slices"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/update"
)

// The other agentferrys an update is asked of are the Remote agentferrys switched
// on, each address once, with their keys; nothing else.
func TestUpdateUpstreamsAreRemoteAgentFerrys(t *testing.T) {
	azureHome(t)
	for _, p := range []Provider{
		{ID: "nas", Name: "NAS", Preset: RemoteAgentFerryPreset, Anthropic: "http://nas.local:17625", Chat: "http://nas.local:17625/v1",
			Addresses: []string{"http://NAS.local:17625/", "http://100.64.0.7:17625/v1"}, Key: "sk-agentferry-nas"},
		{ID: "off", Name: "Off", Preset: RemoteAgentFerryPreset, Anthropic: "http://off.local:17625", Key: "sk-agentferry-off", Off: true},
		{ID: "keys", Name: "Keys", Preset: RemoteAgentFerryPreset, Chat: "http://studio.local:17625/v1",
			Keys: []KeyAccount{{Name: "a", Key: "sk-agentferry-old", Off: true}, {Name: "b", Key: "sk-agentferry-b"}}},
		{ID: "openrouter", Name: "OpenRouter", Chat: "https://openrouter.ai/api/v1", Key: "sk-or"},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	got := update.Upstreams()
	want := []update.Upstream{
		{Root: "http://nas.local:17625", Key: "sk-agentferry-nas"},
		{Root: "http://100.64.0.7:17625", Key: "sk-agentferry-nas"},
		{Root: "http://studio.local:17625", Key: "sk-agentferry-b"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
