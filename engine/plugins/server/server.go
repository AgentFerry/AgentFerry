// Package server is the Server page: connecting this computer to an
// agentferry server the user runs, seeing the same account's other
// computers' projects and conversations, sending this computer's, and
// handing the user's own items to their devices (internal/serverlink).
package server

import "github.com/agentferry/agentferry/engine/internal/pluginrt"

func init() {
	pluginrt.Register(pluginrt.Manifest{
		ID: "server", API: "^1", Requires: []string{"window"},
		Name: "Server", Sub: "One server for your computers' agents: sync their projects and conversations, and hand them between devices",
		Parts:  []pluginrt.Part{{Slot: "nav.page", Key: "server"}},
		Client: []string{"i18n.js", "server.css", "client.js"},
	})
}
