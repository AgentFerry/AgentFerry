//go:build nogui

package autostart

// guiBuild: this agentferry (agentferry-cli, Docker) has no GUI, so started with
// Arg it exits; the record names the app instead (program).
var guiBuild = false
