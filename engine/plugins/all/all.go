// Package all registers every built-in plugin. Only agentferry's main imports
// it: core never imports a plugin, and a plugin never imports another.
package all

import (
	_ "github.com/agentferry/agentferry/engine/plugins/budget"
	_ "github.com/agentferry/agentferry/engine/plugins/gateway"
	_ "github.com/agentferry/agentferry/engine/plugins/groups"
	_ "github.com/agentferry/agentferry/engine/plugins/library"
	_ "github.com/agentferry/agentferry/engine/plugins/middleware"
	_ "github.com/agentferry/agentferry/engine/plugins/otel"
	_ "github.com/agentferry/agentferry/engine/plugins/redact"
	_ "github.com/agentferry/agentferry/engine/plugins/rotation"
	_ "github.com/agentferry/agentferry/engine/plugins/routing"
	_ "github.com/agentferry/agentferry/engine/plugins/search"
	_ "github.com/agentferry/agentferry/engine/plugins/server"
	_ "github.com/agentferry/agentferry/engine/plugins/sessions"
	_ "github.com/agentferry/agentferry/engine/plugins/skydive"
	_ "github.com/agentferry/agentferry/engine/plugins/tools"
	_ "github.com/agentferry/agentferry/engine/plugins/usage"
	_ "github.com/agentferry/agentferry/engine/plugins/warmups"
)
