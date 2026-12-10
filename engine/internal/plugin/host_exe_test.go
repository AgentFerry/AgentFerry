package plugin

import (
	"os"
	"slices"
	"testing"
)

// A plugin is told this agentferry's executable, for `tui-helper`, and one
// set in agentferry's own environment is not passed on in its place.
func TestHostToldAgentFerryExe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := hostEnv([]string{"PATH=/usr/bin", "AGENTFERRY_EXE=/somewhere/else"})
	if !slices.Contains(env, "AGENTFERRY_EXE="+exe) {
		t.Errorf("no AGENTFERRY_EXE=%s in %q", exe, env)
	}
	if slices.Contains(env, "AGENTFERRY_EXE=/somewhere/else") {
		t.Errorf("the environment's own AGENTFERRY_EXE passed on: %q", env)
	}
}
