package provider

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

// remoteLookHome saves n providers with an Anthropic address, none of them
// a Remote agentferry, and, with office, one Remote agentferry beside them.
func remoteLookHome(t testing.TB, n int, office bool) {
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	for i := range n {
		id := fmt.Sprintf("relay%d", i)
		if err := Save(Provider{ID: id, Name: "Relay " + id, Chat: "https://" + id + ".example/v1", Anthropic: "https://" + id + ".example", Key: "sk-" + id}); err != nil {
			t.Fatal(err)
		}
	}
	if office {
		if err := Save(Provider{ID: "office", Name: "Office", Preset: RemoteAgentFerryPreset, Chat: "http://192.0.2.1:17625/v1", Key: "sk-agentferry-office"}); err != nil {
			t.Fatal(err)
		}
	}
}

// The Remote agentferrys the loops follow are found among every provider
// with an Anthropic address, and only they are: a relay beside one isn't
// followed, and with none there is nothing to follow.
func TestRemoteAgentFerrysFoundAmongOthers(t *testing.T) {
	ids := func(ps []Provider) (out []string) {
		for _, p := range ps {
			out = append(out, p.ID)
		}
		return out
	}
	remoteLookHome(t, 9, true)
	if got := ids(followedAgentFerrys()); !slices.Equal(got, []string{"office"}) {
		t.Fatalf("followedAgentFerrys = %v, want [office]", got)
	}
	if got := ids(pickedAgentFerrys()); !slices.Equal(got, []string{"office"}) {
		t.Fatalf("pickedAgentFerrys = %v, want [office]", got)
	}
	if p := followedAgentFerrys()[0]; p.Anthropic != "http://192.0.2.1:17625" {
		t.Fatalf("the Remote agentferry followed isn't normalized: Anthropic %q", p.Anthropic)
	}
	remoteLookHome(t, 9, false)
	if HasPickedAgentFerry() || len(followedAgentFerrys()) != 0 {
		t.Fatalf("a Remote agentferry found with none saved")
	}
}

// A look for Remote agentferrys, which the picks loop takes every 30s and the
// lists loop every minute, costs no more than reading providers.json from
// its parse kept: the providers that aren't one are passed by unbuilt.
func TestRemoteAgentFerryLookBuildsNoOthers(t *testing.T) {
	remoteLookHome(t, 9, false)
	storedFile()
	read := testing.AllocsPerRun(50, func() { storedFile() })
	look := testing.AllocsPerRun(50, func() { HasPickedAgentFerry(); followedAgentFerrys() })
	if look > 2*read {
		t.Fatalf("a look for Remote agentferrys made %v allocations, reading providers.json %v: the others were built", look, read)
	}
}

// BenchmarkRemoteAgentFerryLook is the look the picks and lists loops take,
// among nine providers with an Anthropic address and no Remote agentferry.
func BenchmarkRemoteAgentFerryLook(b *testing.B) {
	remoteLookHome(b, 9, false)
	storedFile()
	b.ReportAllocs()
	for b.Loop() {
		HasPickedAgentFerry()
		followedAgentFerrys()
	}
}
