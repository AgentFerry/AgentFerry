# Privacy

AgentFerry is local-first by construction. It does not have an account, a cloud endpoint or telemetry. The whole app — window, tray, TUI, web UI and gateway — is one program running as your user.

## What is read

AgentFerry reads session stores that other applications already wrote on this machine: Claude Code, Codex, Cursor, Gemini CLI, OpenCode, Kimi, Grok, Droid, Pi, Qwen, WorkBuddy/CodeBuddy, Zed and the rest of the agents the engine supports. Only the files documented in [ADAPTERS.md](ADAPTERS.md) are read.

Stores are opened read-only. SQLite databases are queried with `SELECT` only. Unless you explicitly carry a session or write memory/library files, the app never edits an agent's settings, credentials or transcripts.

## What is stored

The app keeps its own state in `~/.config/agentferry` (`$XDG_CONFIG_HOME/agentferry`), with caches under `%LOCALAPPDATA%\agentferry` on Windows; a `.portable` file beside the binary keeps everything beside it instead:

- `settings.json`, `providers.json`, account/subscription state, routing groups, library state and usage/cost history;
- provider API keys and subscription tokens, stored as the engine stores them;
- the memory store (Markdown files and its metadata);
- the session library's index and caches;
- logs and `backups/`.

That data is at least as sensitive as the agents' own stores: treat it like `~/.ssh` or shell history.

Carried sessions become ordinary sessions in the target agent's store; handoff packets are written only when you ask for a handoff.

## Bundled engine

There is no separate engine process to explain: the app **is** the engine (a rebranded MIT fork of Magpie in [`engine/`](../engine/)). It binds the gateway and the web UI to loopback by default; the web UI additionally needs a key. It sends no telemetry. Artifact, library and group sharing do nothing unless `AGENTFERRY_SHARE_SITE` names a compatible self-hosted server. The icon proxy is used only when `AGENTFERRY_ICON_PROXY` is set; otherwise an icon is fetched from the host its author named, which sees the user's IP. The hosted partner list is not fetched; plugin discovery reads public GitHub community data. See [ENGINE.md](ENGINE.md).

## Redaction

Before a string enters an index, an export, a page or a ferry, AgentFerry masks patterns such as:

- private key blocks;
- Anthropic / OpenAI / GitHub / AWS / Slack / Google keys;
- JWTs and `Bearer` tokens;
- credentials embedded in URLs;
- `api_key=`, `password=`, `secret=` style assignments.

This is pattern matching, not a data-loss-prevention product. It can miss:

- secrets in images or attachments (images are not read, only counted);
- custom token formats;
- secrets split across lines or encoded;
- credentials in file paths or repository names.

## Project memory writes

When you ask, the app writes a managed block into the target project:

- `<project>/CLAUDE.md` for Claude Code;
- `<project>/AGENTS.md` for Codex;
- `<project>/GEMINI.md` for Gemini CLI;
- the equivalent file for any other agent that reads one.

Only the text between the managed markers is replaced; everything outside them is preserved. These files are often committed to git, so review them like any other project documentation. The Memory page and CLI preview a block before it is written.

## Network

- The gateway and web UI bind only to `127.0.0.1` by default.
- `agentferry web --lan` and a reverse proxy are explicit choices; put TLS in front before sending traffic over the internet, or use `--tls-cert`/`--tls-key`.
- The gateway's LAN access is guarded by its own keys, with optional budgets and allowlists.
- No page loads external fonts, scripts or images.
- There is no analytics, crash reporting or model call from AgentFerry itself.
- `agentferry web` opens your local browser; it does not upload the URL.
- Sync sends only to the WebDAV, S3, Azure Blob or GitHub location you configure, encrypted with your passphrase.

## Threat model

**Protected against**

- accidental upload to a vendor;
- casual browsing of another local user's sessions (loopback bind, key for the web UI);
- secrets in plain text entering an index or a handoff by common key formats.

**Not protected against**

- a malicious process running as the same user, which can read your home directory anyway;
- a shared/remote desktop session where the local browser is visible;
- disk theft (no encryption at rest);
- a leaked gateway key or web key: whoever holds it can use the gateway and read the pages while the app runs;
- a sync credential or passphrase leak: whoever holds both can read the synced bundle;
- backups/time-machine copies of the config folder;
- a handoff packet you intentionally share containing a secret the redactor missed.

If you work with client data, put the config folder on an encrypted volume and apply the same retention policy you use for terminal history.

## Deleting data

Remove AgentFerry's config folder (`~/.config/agentferry`; on Windows, also `%LOCALAPPDATA%\agentferry`) only after you have exported anything you want to keep — it holds provider keys, subscription state and memory.

That does not touch the source sessions; delete those through the originating agent. Native copies written into Claude/Codex are ordinary sessions in those agents and can be removed with their own tooling.

## Reporting a vulnerability

Open a private security advisory on the repository or contact the maintainers before filing a public issue. Do not include real secrets or customer transcripts in a report; use a minimal synthetic fixture.
