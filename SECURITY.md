# Security policy

AgentFerry reads sensitive local data: agent transcripts can contain source code, credentials, customer data and private reasoning. Project memory files (`CLAUDE.md`, `AGENTS.md`) are often longer-lived and may be committed to git. Treat all of them as sensitive as shell history.

## Reporting

Please use GitHub's private security advisory flow on the repository before opening a public issue. Include:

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
- a memory sync that overwrites user text outside AgentFerry's markers;
- a memory sync that follows a symlink or writes outside the target project;
- malicious session files causing code execution (parsers should treat transcripts as data);
- authentication or origin bypass in the bundled engine's web UI or gateway;
- a privacy-masking bypass in the engine's rule or local-model path;
- a plugin or gateway middleware escaping its intended boundary;
- the engine writing outside its config, cache, log or explicitly configured data folders.

Out of scope:

- an attacker with the same OS user account reading the home directory;
- secrets that no pattern-based redactor can recognize;
- security of third-party agents themselves;
- unsigned desktop builds (documented limitation);
- the upstream Magpie hosted services (usemagpie.ai), which AgentFerry does not operate or bundle credentials for.

## Design invariants

1. Readers open source stores read-only.
2. Writers only create new files, never edit the source.
3. The gateway and web UI bind to `127.0.0.1` by default and validate the `Host` header.
4. The UI loads no remote assets and sends no telemetry.
5. Transcript content is treated as untrusted text, never executed.
6. Redaction runs before indexing, export and migration.
7. Memory sync rewrites only the block between AgentFerry markers and opens the source memory file read-only.
8. The web UI requires a key (a new one each run unless `AGENTFERRY_WEB_KEY` is set).
9. The app sends no telemetry and the hosted vendor services are off or replaced by explicit local configuration.
10. The engine's MIT license and `THIRD_PARTY_NOTICES` ship with every binary build.

See [docs/PRIVACY.md](docs/PRIVACY.md) for the full data-handling model.
