package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentferry/agentferry/engine/internal/provider"
)

// The Yi Agent fixture's https icon is never fetched from a test: the
// fetch ran on its own goroutine through the real icon proxy and wrote
// plugin-icons.json into a HOME whose test had ended (#9318).
func TestPluggedIconStaysOffTheNetwork(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "yi-agent", "yi-agent.agent.js"))
	if err != nil {
		t.Fatal(err)
	}
	home := pluggedHome(t, string(src))
	const icon = "https://raw.githubusercontent.com/YichenGong/yi-agent/main/integrations/agentferry-agent-yi-agent/icon.png"
	if !strings.Contains(string(src), icon) {
		t.Fatal("the fixture's icon changed; name it here")
	}
	// RepoIcons waits for the fetch to be over
	if got := provider.RepoIcons([]string{icon}, 20*time.Second); got[0] != "" {
		t.Fatalf("icon fetched in a test: %q", got[0])
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "agentferry", "plugin-icons.json")); err == nil {
		t.Fatal("plugin-icons.json written from a fetched icon")
	}
}
