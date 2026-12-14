//go:build darwin && !cgo

package proc

import (
	"net/netip"
	"testing"
)

// Only the socket from the client to the server is the caller's; the one
// the other way round is agentferry's own.
func TestLsofOwner(t *testing.T) {
	out := "p10\nf5\nn127.0.0.1:17625->127.0.0.1:50000\np77\nf9\nn127.0.0.1:50000->127.0.0.1:17625\np88\nf3\nn[::1]:50000->[::1]:17625\n"
	c, s := netip.MustParseAddrPort("127.0.0.1:50000"), netip.MustParseAddrPort("127.0.0.1:17625")
	if got := lsofOwner(out, c, s, 10); got != 77 {
		t.Fatalf("owner %d, want 77", got)
	}
	if got := lsofOwner(out, s, c, 10); got != 0 {
		t.Fatalf("agentferry's own end named %d", got)
	}
	if got := lsofOwner(out, netip.MustParseAddrPort("[::1]:50000"), netip.MustParseAddrPort("[::1]:17625"), 10); got != 88 {
		t.Fatalf("v6 owner %d, want 88", got)
	}
}
