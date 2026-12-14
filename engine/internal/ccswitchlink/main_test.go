package ccswitchlink

import (
	"errors"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/testenv"
)

// The tests run in a home of their own, never the user's real files.
func TestMain(m *testing.M) { testenv.Main(m) }

func TestIs(t *testing.T) {
	for l, want := range map[string]bool{
		"ccswitch://v1/import?resource=provider&app=claude&name=x": true,
		"CCSwitch://v1/import":         true,
		"agentferry://import?preset=x": false,
		"https://ccswitch.io":          false,
		"":                             false,
	} {
		if Is(l) != want {
			t.Errorf("Is(%q) = %v", l, !want)
		}
	}
	if err := Forward("agentferry://import?preset=x"); err == nil || errors.Is(err, ErrNotInstalled) {
		t.Fatalf("a agentferry:// link was taken: %v", err)
	}
}
