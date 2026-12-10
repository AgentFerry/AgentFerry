package cli

import (
	"net"
	"os"
	"strconv"

	"github.com/agentferry/agentferry/engine/internal/daemon"
	"github.com/agentferry/agentferry/engine/internal/gateway"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// updateBase is where `agentferry update` asks the running agentferry to restart.
// A agentferry from before gateway.json never wrote where it listens (ljlwlcz
// on X: a service with AGENTFERRY_ADDR=0.0.0.0:10100 was found nowhere by the
// first update, which said "isn't running" and left it on the old version
// until a cold start). So when the record is missing and nothing answers at
// the address the command would use, it looks where such a agentferry runs:
// the address the installed service was written with, the port in Settings,
// the default port. The first that answers as agentferry wins. --addr and
// AGENTFERRY_ADDR are the user's word and are never second-guessed.
func updateBase(explicit string) string {
	if explicit != "" {
		return explicit
	}
	base := gateway.ClientURL()
	if _, ok := gateway.ReadListening(); ok || envAddr() {
		return base
	}
	if updateProbe(base) {
		return base
	}
	for _, u := range updateCandidates() {
		if u != base && updateProbe(u) {
			return u
		}
	}
	return base
}

func envAddr() bool { return os.Getenv("AGENTFERRY_ADDR") != "" }

// updateProbe says whether a agentferry answers at u; a var for the tests.
var updateProbe = func(u string) bool { return gateway.ServedAt(u).Running }

// updateCandidates are the places a agentferry without a record may run; a var
// for the tests.
var updateCandidates = func() []string {
	var out []string
	if a := daemon.Addr(); a != "" {
		if h, p, err := net.SplitHostPort(a); err == nil {
			if ip := net.ParseIP(h); h == "" || ip != nil && ip.IsUnspecified() {
				h = "127.0.0.1"
			}
			out = append(out, "http://"+net.JoinHostPort(h, p))
		}
	}
	out = append(out, gateway.SavedURL(), "http://127.0.0.1:"+strconv.Itoa(settings.DefaultPort))
	return out
}
