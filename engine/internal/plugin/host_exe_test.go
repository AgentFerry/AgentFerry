package plugin

import (
	"os"
	"slices"
	"strings"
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

// A plugin is told the small program a release runs tui-helper as
// (internal/helperexe) where there is one, and never one from agentferry's
// own environment.
func TestHostToldHelperExe(t *testing.T) {
	old := helperExe
	t.Cleanup(func() { helperExe = old })
	helperExe = func() string { return "/tmp/agentferry-helper-501/0123456789abcdef/agentferry" }
	env := hostEnv([]string{"PATH=/usr/bin", "AGENTFERRY_HELPER_EXE=/somewhere/else"})
	if !slices.Contains(env, "AGENTFERRY_HELPER_EXE=/tmp/agentferry-helper-501/0123456789abcdef/agentferry") {
		t.Errorf("no AGENTFERRY_HELPER_EXE in %q", env)
	}
	if slices.Contains(env, "AGENTFERRY_HELPER_EXE=/somewhere/else") {
		t.Errorf("the environment's own AGENTFERRY_HELPER_EXE passed on: %q", env)
	}
	helperExe = func() string { return "" }
	for _, e := range hostEnv([]string{"PATH=/usr/bin", "AGENTFERRY_HELPER_EXE=/somewhere/else"}) {
		if strings.HasPrefix(e, "AGENTFERRY_HELPER_EXE=") {
			t.Errorf("a build without the small program passed %s", e)
		}
	}
}
