package shortcut

import (
	"strings"
	"testing"
)

func TestTarget(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Tools\agentferry-windows-amd64.exe`:          `C:\Tools\agentferry-windows-amd64.exe`,
		`C:\Tools\agentferry.exe.old`:                    `C:\Tools\agentferry.exe`,
		`C:\Tools\agentferry.exe.old-3`:                  `C:\Tools\agentferry.exe`,
		`C:\Tools\agentferry.exe.new`:                    `C:\Tools\agentferry.exe`,
		`C:\Tools\AGENTFERRY.EXE.OLD`:                    `C:\Tools\AGENTFERRY.EXE`,
		`C:\old\agentferry.exe`:                          `C:\old\agentferry.exe`,
		`C:\Tools\agentferry.exe.older`:                  `C:\Tools\agentferry.exe.older`,
		`/usr/local/bin/agentferry`:                      `/usr/local/bin/agentferry`,
		`C:\Users\me\Downloads\agentferry (1).exe.old-2`: `C:\Users\me\Downloads\agentferry (1).exe`,
	} {
		if got := Target(in); got != want {
			t.Errorf("Target(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStale(t *testing.T) {
	exe := "/tools/agentferry.exe"
	for _, c := range []struct {
		target, dir string
		stale       bool
	}{
		{"", "", true}, // no shortcut yet
		{"/tools/agentferry.exe", "/tools", false},    // already this one
		{"/TOOLS/AgentFerry.EXE", "/Tools/", false},   // the same, in another case
		{"/downloads/agentferry.exe", "/tools", true}, // the exe was moved
		{"/tools/agentferry.exe", "/downloads", true}, // starts in another folder
		{"/tools/agentferry.exe", "", true},           // in no folder
	} {
		if got := Stale(c.target, c.dir, exe); got != c.stale {
			t.Errorf("Stale(%q, %q) = %v, want %v", c.target, c.dir, got, c.stale)
		}
	}
}

// Installed apps runs the exe it names, quoted, with the arguments the
// CLI opens the window on (the path has spaces under a user's name).
func TestUninstallCommand(t *testing.T) {
	got := UninstallCommand(`C:\Users\Ann Lee\AppData\Local\Programs\agentferry\agentferry.exe`)
	want := `"C:\Users\Ann Lee\AppData\Local\Programs\agentferry\agentferry.exe" uninstall --window`
	if got != want {
		t.Fatalf("UninstallCommand = %s, want %s", got, want)
	}
}

// An entry is agentferry's when its UninstallString is the one agentferry writes,
// whatever the path; another app's under the same name is not: Tauri's
// NSIS installer (newdee.AgentFerry) runs its uninstall.exe.
func TestOwnUninstall(t *testing.T) {
	for cmd, want := range map[string]bool{
		UninstallCommand(`C:\Users\Ann Lee\AppData\Local\Programs\agentferry\agentferry.exe`): true,
		UninstallCommand(`D:\Tools\agentferry-windows-amd64.exe`):                             true,
		`"C:\Users\ann\AppData\Local\agentferry\uninstall.exe"`:                               false,
		`"C:\Users\ann\AppData\Local\agentferry\uninstall.exe" /S`:                            false,
		`C:\Tools\agentferry.exe uninstall --window`:                                          false,
		`"C:\a" "C:\b.exe" uninstall --window`:                                                false,
		`" uninstall --window`:                                                                false,
		"":                                                                                    false,
	} {
		if got := OwnUninstall(cmd); got != want {
			t.Errorf("OwnUninstall(%s) = %v, want %v", cmd, got, want)
		}
	}
}

// winget takes an Installed apps entry for the package whose product code
// is the entry's key name, or whose name and publisher are the entry's.
// Under "agentferry" it was newdee.AgentFerry's (product code "agentferry"), and
// `winget upgrade` installed that app beside agentferry (liushiqi on X). The
// names below are winget's own for packages that aren't agentferry, read from
// its index (cdn.winget.microsoft.com/cache/source2.msix, 2026-12-03).
func TestInstalledAppsEntryIsNoOtherPackages(t *testing.T) {
	for _, code := range []string{"agentferry"} { // newdee.AgentFerry
		if strings.EqualFold(ProductCode, code) {
			t.Errorf("ProductCode %q is another package's in winget", ProductCode)
		}
	}
	// name "agentferry" with publisher "blinue" (Blinue.AgentFerry) and "dfine"
	// (newdee.AgentFerry): the publisher alone tells them apart
	for _, pub := range []string{"blinue", "dfine"} {
		if strings.EqualFold(Publisher, pub) {
			t.Errorf("Publisher %q is another agentferry's in winget", Publisher)
		}
	}
	if !strings.EqualFold(LegacyProductCode, "agentferry") {
		t.Errorf("LegacyProductCode = %q: the entry older agentferrys wrote is agentferry", LegacyProductCode)
	}
}
