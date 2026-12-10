package cli

import "testing"

// agentferry web on loopback behind a reverse proxy (#1479) prints the proxy's
// link with the key when told the proxy's address, so nobody joins
// "/?k=…" onto it by hand: AGENTFERRY_WEB_URL, else AGENTFERRY_PUBLIC_URL with no
// port, or https on a port while agentferry serves http (#8014); one with a
// port otherwise names a published Docker port. None without either.
func TestWebProxyLink(t *testing.T) {
	key := "/?k=0123456789abcdef"
	t.Setenv("AGENTFERRY_WEB_URL", "")
	for _, c := range []struct{ env, want string }{
		{"https://agentferry.example.com", "https://agentferry.example.com/?k=0123456789abcdef"},
		{"https://agentferry.example.com/", "https://agentferry.example.com/?k=0123456789abcdef"},
		{"agentferry.example.com", "http://agentferry.example.com/?k=0123456789abcdef"},
		{"https://example.com/agentferry/", "https://example.com/agentferry/?k=0123456789abcdef"},
		{"http://192.168.1.20:17625", ""},
		{"https://agentferry.example.com:666", "https://agentferry.example.com:666/?k=0123456789abcdef"}, // #8014
		{"", ""},
	} {
		t.Setenv("AGENTFERRY_PUBLIC_URL", c.env)
		if got := proxyLink(key); got != c.want {
			t.Errorf("AGENTFERRY_PUBLIC_URL=%q: %q, want %q", c.env, got, c.want)
		}
	}
	// the page's own proxy address, when the gateway's is elsewhere
	t.Setenv("AGENTFERRY_PUBLIC_URL", "https://api.example.com")
	for _, c := range []struct{ env, want string }{
		{"https://agentferry.example.com/", "https://agentferry.example.com/?k=0123456789abcdef"},
		{"agentferry.example.com:8443", "https://agentferry.example.com:8443/?k=0123456789abcdef"},
		{"https://agentferry.example.com/?x=1", ""},
		{"ftp://agentferry.example.com", ""},
	} {
		t.Setenv("AGENTFERRY_WEB_URL", c.env)
		if got := proxyLink(key); got != c.want {
			t.Errorf("AGENTFERRY_WEB_URL=%q: %q, want %q", c.env, got, c.want)
		}
	}
}

// `agentferry web` opens the app's page when the app serves it on the port it
// would take, and starts its own on any other.
func TestWebSamePort(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"127.0.0.1:17630", "127.0.0.1:17630", true},
		{"0.0.0.0:17630", "127.0.0.1:17630", true},
		{"127.0.0.1:17630", "0.0.0.0:3431", false},
		{"", "127.0.0.1:17630", false},
		{"127.0.0.1:17630", "17630", false},
	} {
		if got := samePort(c.a, c.b); got != c.want {
			t.Errorf("samePort(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
