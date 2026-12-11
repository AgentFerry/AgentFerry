package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

// magpiePluginLists are plugins.json paths a Magpie install may use.
// AgentFerry must not write any of them.
func magpiePluginLists(goos, home, appdata string) []string {
	paths := []string{filepath.Join(home, ".config", "magpie", "plugins.json")}
	switch goos {
	case "darwin":
		paths = append(paths, filepath.Join(home, "Library", "Application Support", "magpie", "plugins.json"))
	case "windows":
		if appdata == "" || !filepath.IsAbs(appdata) {
			appdata = filepath.Join(home, "AppData", "Roaming")
		}
		paths = append(paths, filepath.Join(appdata, "magpie", "plugins.json"))
	}
	return paths
}

func TestPluginsJSONStaysInAgentFerryOnEachSystem(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	appdata := filepath.Join(home, "AppData", "Roaming")
	t.Setenv("APPDATA", appdata)
	got := listPath()
	want := filepath.Join(home, ".config", "agentferry", "plugins.json")
	if got != want {
		t.Fatalf("plugins.json = %s, want %s", got, want)
	}
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, p := range magpiePluginLists(goos, home, appdata) {
			if p == got {
				t.Fatalf("%s: agentferry would write Magpie's list %s", goos, p)
			}
			if _, err := os.Stat(p); err == nil {
				t.Fatalf("%s: Magpie's plugins.json exists at %s", goos, p)
			}
		}
	}
}
