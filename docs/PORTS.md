# Ports

AgentFerry's defaults are its own. None is Magpie's `3425`, and none is a port
common software already listens on, so AgentFerry and a Magpie installation (or
Ollama, LM Studio, a dev server or a database) run side by side without either
one moving.

| what | default | changed by |
| --- | --- | --- |
| gateway: models, MCP router, archive | **17625** | Settings › Gateway address, `AGENTFERRY_ADDR`; Docker `AGENTFERRY_GATEWAY_PORT` |
| web UI (`agentferry web`) | **17630** | `agentferry web --addr host:port`; Docker `AGENTFERRY_WEB_PORT` |
| dedicated server (`server/`) | **17640** | `AGENTFERRY_SERVER_ADDR`; Docker `AGENTFERRY_SERVER_PORT` |

## Why these

- **Not Magpie's.** The engine is a fork of Magpie and inherited Magpie's
  `3425` as the gateway's default. A computer may run both products, so the
  gateway moved; the web UI and the dedicated server follow the same block.
- **Not a port common software takes.** Not Ollama (`11434`), LM Studio
  (`1234`), the usual dev servers (`3000`, `5000`, `8000`, `8080`, `8888`,
  `9000`), databases (`5432`, `6379`, `27017`), nor a media or game server's.
- **Outside the dynamic ranges.** Linux commonly hands out ephemeral ports
  from `32768–60999` and Windows from `49152–65535`; a default below both is
  not taken by an outgoing connection. Windows also excludes ranges for
  Hyper-V/WSL/Docker — on the development machine `1158–3989`, `5358–5457`,
  `7351–8280` and `50000–50059` were reserved — and this block stays clear of
  them.
- **One scheme.** Gateway, web UI and server are `17625`, `17630`, `17640`:
  the order they are met in, easy to remember and to allow through a firewall.

## A plugin's own port

Plugins that serve a loopback console pick their own port (the Grok Build /
Cursor bridge's control console defaults to `3580`). Windows can reserve a
whole range for Hyper-V, WSL or Docker, and a bind inside it fails with
`EADDRINUSE` even when `netstat` shows nothing listening — the console page
then says the connection was refused. `netsh interface ipv4 show
excludedportrange protocol=tcp` lists the ranges. Pick a port outside them in
the plugin's own port field (or its `options.controlPort` in `plugins.json`);
the bridge moves within about two seconds.

## Changing them

A local client keeps the gateway's port in Settings › Gateway (the port
field), or takes `AGENTFERRY_ADDR=host:port`; the web UI takes
`agentferry web --addr host:port`.

A port already saved in `settings.json` (`"port"`) wins over the default, so
an installation made before the move keeps the old one. If another program
already listens there, AgentFerry's gateway cannot bind, and the agent-side
helpers (`agentferry mcp …`, which Claude Desktop and other agents start) send
their requests to that other program: an MCP `initialize` then fails with a
JSON-RPC error. Change the saved port (Settings › Gateway, or the `"port"`
key), or unset it to take the default, and look at what owns the port with
`netstat -ano` (`Get-NetTCPConnection -State Listen` in PowerShell) before
picking another.

The Docker client takes the host side from `.env` (`AGENTFERRY_GATEWAY_PORT`,
`AGENTFERRY_WEB_PORT`). The container side stays `17625`/`17630` unless you also
change `AGENTFERRY_ADDR` and the `serve --web` argument in
[`docker-compose.yml`](../docker-compose.yml).

The dedicated server takes `AGENTFERRY_SERVER_PORT` (host) and
`AGENTFERRY_SERVER_ADDR` (inside) from [`server/.env`](../server/.env.example).

Changing a default in the code means changing all of these together, or the
constraints stop matching the settings and UI:

- `engine/internal/settings/settings.go` — `DefaultPort`
- `engine/internal/gateway/gateway.go` — `DefaultAddr` (must agree with
  `DefaultPort`)
- `engine/internal/gui/apppage.go` — `appPageDefaultPort`
- `server/internal/config/config.go` — the `AGENTFERRY_SERVER_ADDR` fallback
- both `.env.example` files and both `docker-compose.yml` files
- docs and the client's texts that name an example address
