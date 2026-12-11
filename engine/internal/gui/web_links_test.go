package gui

import (
	"net"
	"slices"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/gateway"
)

// agentferry web behind a reverse proxy (#372): AGENTFERRY_PUBLIC_URL with no port
// of its own is where the page is, so the link printed for other machines
// is it, scheme, path and all — not http://<its host>:<the page's port>,
// which nothing answers. One with a port names the host the container's
// ports are published on, and the page is there on its own port.
func TestNetworkLinksPublicURL(t *testing.T) {
	key := "/?k=0123456789abcdef"
	for _, c := range []struct{ env, want string }{
		{"https://agentferry.example.com", "https://agentferry.example.com/?k=0123456789abcdef"},
		{"https://agentferry.example.com/", "https://agentferry.example.com/?k=0123456789abcdef"},
		{"https://nas.example.com/agentferry/", "https://nas.example.com/agentferry/?k=0123456789abcdef"},
		{"http://192.168.1.20:17625", "http://192.168.1.20:17630/?k=0123456789abcdef"},
		{"nas.local:13425", "http://nas.local:17630/?k=0123456789abcdef"},
		// https on a port while agentferry serves http: a proxy's (#8014)
		{"https://agentferry.example.com:666", "https://agentferry.example.com:666/?k=0123456789abcdef"},
		{"https://agentferry.example.com:666/agentferry/", "https://agentferry.example.com:666/agentferry/?k=0123456789abcdef"},
	} {
		t.Setenv("AGENTFERRY_PUBLIC_URL", c.env)
		t.Setenv("AGENTFERRY_WEB_URL", "")
		if got := NetworkLinks("17630", key); !slices.Equal(got, []string{c.want}) {
			t.Errorf("AGENTFERRY_PUBLIC_URL=%q: %v, want %s", c.env, got, c.want)
		}
	}
	// AGENTFERRY_WEB_URL is the page's own address, whatever AGENTFERRY_PUBLIC_URL
	// says: the reporter of #8014 set it and still got :17630
	t.Setenv("AGENTFERRY_PUBLIC_URL", "http://192.168.1.20:17625")
	t.Setenv("AGENTFERRY_WEB_URL", "https://agentferry.example.com:666")
	if got := NetworkLinks("17630", key); !slices.Equal(got, []string{"https://agentferry.example.com:666" + key}) {
		t.Errorf("AGENTFERRY_WEB_URL: %v", got)
	}
}

// The links printed for other machines are at the gateway's own addresses
// (gateway.LANHosts), one for one: Settings showed a computer's static
// public address under the gateway and not under the page.
func TestNetworkLinksAtTheGatewaysHosts(t *testing.T) {
	t.Setenv("AGENTFERRY_PUBLIC_URL", "")
	t.Setenv("AGENTFERRY_WEB_URL", "")
	var want []string
	for _, h := range gateway.LANHosts() {
		want = append(want, "http://"+net.JoinHostPort(h, "17630")+"/?k=k")
	}
	if got := NetworkLinks("17630", "/?k=k"); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
