# Security policy

AgentFerry reads sensitive local data: agent transcripts can contain source code, credentials, customer data and private reasoning. Treat `~/.agentferry` and any handoff packet as sensitive as shell history.

## Reporting

Please use a private security advisory on the repository, or contact the maintainers directly, before opening a public issue. Include:

- affected version/commit,
- a minimal reproduction with synthetic data,
- impact (data exposure, source mutation, code execution, etc.),
- suggested fix if you have one.

Do not include real secrets or customer transcripts.

## Scope

In scope:

- writes to agent stores outside the dedicated writers;
- path traversal or arbitrary file read/write in the HTTP API or adapters;
- DNS-rebinding or cross-origin access to the loopback API;
- command injection in CLI/browser-open paths;
- redaction bypasses with common credential formats;
- malicious session files causing code execution (parsers should treat transcripts as data).

Out of scope:

- an attacker with the same OS user account reading the home directory;
- secrets that no pattern-based redactor can recognize;
- security of third-party agents themselves;
- unsigned desktop builds (documented limitation).

## Design invariants

1. Adapters open source stores read-only.
2. Writers only create new files, never edit the source.
3. The HTTP server binds to `127.0.0.1` and validates the `Host` header.
4. The UI loads no remote assets and sends no telemetry.
5. Transcript content is treated as untrusted text, never executed.
6. Redaction runs before indexing, export and migration.

See [docs/PRIVACY.md](docs/PRIVACY.md) for the full data-handling model.
