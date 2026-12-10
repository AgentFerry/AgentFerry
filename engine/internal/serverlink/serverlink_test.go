package serverlink

// The address typed into the client's Server page: canonical http(s), with
// the scheme a self-hosted address would use when none was typed.

import "testing"

func TestParseURL(t *testing.T) {
	ok := []struct{ in, want string }{
		// a server on this computer or the local network has no TLS yet
		{"127.0.0.1:17640", "http://127.0.0.1:17640"},
		{"localhost:17640", "http://localhost:17640"},
		{"192.168.1.5", "http://192.168.1.5"},
		{"10.0.0.2:17640", "http://10.0.0.2:17640"},
		{"172.16.3.9", "http://172.16.3.9"},
		{"[::1]:17640", "http://[::1]:17640"},
		// a server reachable from elsewhere gets https unless told otherwise
		{"agentferry.example.com", "https://agentferry.example.com"},
		{"nas.ts.net:17640", "https://nas.ts.net:17640"},
		// what was typed decides when it carries a scheme
		{"https://agentferry.example.com/", "https://agentferry.example.com"},
		{"http://127.0.0.1:17640/", "http://127.0.0.1:17640"},
		{"https://agentferry.example.com/base/", "https://agentferry.example.com/base"},
		{"https://agentferry.example.com/?x=1#y", "https://agentferry.example.com"},
	}
	for _, c := range ok {
		got, err := ParseURL(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseURL(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	bad := []string{
		"",
		"ftp://agentferry.example.com",
		"user:pass@agentferry.example.com",
		"https://",
	}
	for _, in := range bad {
		if got, err := ParseURL(in); err == nil {
			t.Errorf("ParseURL(%q) = %q, want an error", in, got)
		}
	}
}
