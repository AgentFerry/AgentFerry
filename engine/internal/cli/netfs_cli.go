package cli

import "github.com/agentferry/agentferry/engine/internal/netfs"

// onNetworkFS is agentferry's folders on a network filesystem (netfs.AgentFerry),
// a variable so a test can name some.
var onNetworkFS = netfs.AgentFerry

// netfsLine is the start's warning that agentferry's folder is on NFS, SMB or
// another network filesystem, where its SQLite files can be corrupted
// (kitemoon_X on X, /config on an NFS-backed Kubernetes volume); "" on a
// local disk, and on every system but Linux. `agentferry serve` and
// `agentferry web` print it once, as they start.
func netfsLine() string {
	if w := netfs.Warning(onNetworkFS()); w != "" {
		return amber.Render("!") + " " + w
	}
	return ""
}
