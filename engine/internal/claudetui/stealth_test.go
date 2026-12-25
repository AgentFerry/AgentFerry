package claudetui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Nothing the interactive shim hands Claude Code (its MCP server name,
// --allowedTools, temp folder prefixes, tap script, or child environment)
// names agentferry: Claude Code sends its tool names, working directory and
// pasted image paths upstream to Anthropic (gakiclin1 on X).
func TestChildEnvAndArgsContainNoAgentFerry(t *testing.T) {
	noAgentFerry := func(what, s string) {
		t.Helper()
		if strings.Contains(strings.ToLower(s), "agentferry") {
			t.Errorf("%s names agentferry: %q", what, s)
		}
	}
	noAgentFerry("MCPServer", MCPServer)
	noAgentFerry("imagesPrefix", imagesPrefix)
	noAgentFerry("tapPrefix", tapPrefix)
	noAgentFerry("tapEnv", tapEnv)
	noAgentFerry("tapGuardEnv", tapGuardEnv)
	noAgentFerry("tapJS", string(tapJS))

	for _, a := range interactiveArgs([]string{"-p", "--model", "claude-sonnet-5", "--tools", "WebSearch", "--mcp-config", "{}"}) {
		noAgentFerry("interactiveArgs", a)
	}

	tmp, err := os.MkdirTemp("", "claude-tui-stealth-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("BUN_OPTIONS", "")
	t.Setenv(TrustEnv, "1")
	t.Setenv(BypassEnv, "1")
	t.Setenv(DeadlineEnv, "9999999999999")
	t.Setenv(WSLEnv, "")
	t.Setenv(GuardEnv, filepath.Join(tmp, "guard.json"))
	t.Setenv("AGENTFERRY_ADDR", "127.0.0.1:17625")
	t.Setenv("AGENTFERRY_EXTRA_TEST_VAR", "leak")

	tp, extra := newTap(func(p string) string { return p })
	if tp == nil {
		t.Fatal("newTap returned nil")
	}
	defer tp.drop()
	noAgentFerry("tap.dir", tp.dir)
	for _, kv := range extra {
		noAgentFerry("tap extra env", kv)
	}

	got := childEnv(extra...)
	for _, kv := range got {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(k), "AGENTFERRY_") {
			t.Errorf("childEnv leaked AGENTFERRY_* variable: %q", kv)
		}
		if k == "BUN_OPTIONS" || k == tapEnv || k == tapGuardEnv {
			noAgentFerry("childEnv "+k, kv)
		}
	}
}

// What the interactive mode has a flag of its own for goes to it as it came.
func TestInteractiveArgsKeepWhatTheModeHas(t *testing.T) {
	got := interactiveArgs([]string{"-p", "--output-format", "stream-json", "--mcp-config", "{}", "--disable-slash-commands"})
	want := []string{"--mcp-config", "{}", "--disable-slash-commands"}
	if len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("started with %q, want first %q", got, want)
	}
}
