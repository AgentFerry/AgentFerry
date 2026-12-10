package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/settings"
)

// The serve banner says the gateway takes any key from this machine alone,
// and, when AGENTFERRY_ADDR puts it on the network (a Docker image) or it is
// shared from Settings, a gateway key from others: never from anyone. A
// AGENTFERRY_ADDR pinned to one network address hears this machine from it
// too, so a key is needed here as well (#8879).
func TestKeyNote(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, c := range []struct{ addr, want string }{
		{"", "only listens on localhost"},
		{"127.0.0.1:3426", "only listens on localhost"},
		{"localhost:3426", "only listens on localhost"},
		{"[::1]:3426", "only listens on localhost"},
		{"0.0.0.0:17625", "from others, an enabled gateway key"},
		{":17625", "from others, an enabled gateway key"},
		// pinned to one address, this machine is heard from it too
		{"192.168.1.5:17625", "this machine needs an enabled gateway key"},
		{"[fd00::5]:17625", "this machine needs an enabled gateway key"},
	} {
		t.Setenv("AGENTFERRY_ADDR", c.addr)
		if n := keyNote(); !strings.Contains(n, c.want) || strings.Contains(n, "anyone") {
			t.Errorf("AGENTFERRY_ADDR=%q: %q", c.addr, n)
		}
	}
	for _, key := range []string{"", "sk-agentferry-k"} {
		if err := settings.Save(settings.Settings{LAN: true, LANKey: key}); err != nil {
			t.Fatal(err)
		}
		for _, addr := range []string{"", "0.0.0.0:17625"} {
			t.Setenv("AGENTFERRY_ADDR", addr)
			if n := keyNote(); !strings.Contains(n, "gateway key") || strings.Contains(n, "only listens on localhost") {
				t.Error("shared:", n)
			}
		}
	}
}

// The CLIs print the address other machines are told to reach the gateway
// at: a valid AGENTFERRY_PUBLIC_URL, otherwise the one reached from this
// machine, so `agentferry models` and the serve banner never print a bad one.
func TestAdvertisedURL(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AGENTFERRY_ADDR", "127.0.0.1:17625")
	for _, c := range []struct{ public, want string }{
		{"", "http://127.0.0.1:17625"},
		{"https://agentferry.example.com", "https://agentferry.example.com"},
		{"nas.lan:17625/", "http://nas.lan:17625"},
		{"ftp://agentferry.example.com", "http://127.0.0.1:17625"},
		{"https://agentferry.example.com/agentferry?x=1", "http://127.0.0.1:17625"},
	} {
		t.Setenv("AGENTFERRY_PUBLIC_URL", c.public)
		if got := advertisedURL(); got != c.want {
			t.Errorf("AGENTFERRY_PUBLIC_URL=%q: %q, want %q", c.public, got, c.want)
		}
	}
}

// Shared, the serve banner (docker logs) says where other machines reach
// the gateway: AGENTFERRY_PUBLIC_URL when a container sets it.
func TestShareLines(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AGENTFERRY_ADDR", "0.0.0.0:17625")
	t.Setenv("AGENTFERRY_PUBLIC_URL", "http://192.168.1.20:17625/")
	if l := shareLines(); len(l) != 0 {
		t.Error("unshared:", l)
	}
	if err := settings.Save(settings.Settings{LAN: true, LANKey: "sk-agentferry-k"}); err != nil {
		t.Fatal(err)
	}
	if l := strings.Join(shareLines(), "\n"); !strings.Contains(l, "http://192.168.1.20:17625") || strings.Contains(l, "container") {
		t.Error("shared:", l)
	}
}
