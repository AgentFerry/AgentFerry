package gui

import "github.com/agentferry/agentferry/engine/internal/netfs"

// netfsMounts is agentferry's folders on a network filesystem, read once a run
// (netfs.AgentFerry), for /api/state's netfs; a variable so a test can name
// some.
var netfsMounts = netfs.AgentFerry
