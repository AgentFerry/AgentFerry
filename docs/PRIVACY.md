# Privacy

AgentFerry is local-first by construction. It does not have an account, a cloud endpoint or telemetry.

## What is read

AgentFerry reads session stores that other applications already wrote on this machine:

- Claude Code / Codex / CodeBuddy / WorkBuddy / Droid / Pi / Qwen / Kimi / Gemini / Copilot / OpenCode / Cline / Roo / Continue / Aider / Goose / Crush / Zed / Cursor-VS Code-family directories;
- only the files/directories documented in [ADAPTERS.md](ADAPTERS.md).

Stores are opened read-only. SQLite databases are queried with `SELECT` only. The service never edits an agent’s settings, credentials or transcripts.

## What is stored

Everything under `~/.agentferry/` (or `AGENTFERRY_HOME` / `--data-dir`):

| File | Contents |
|---|---|
| `index.json` | session metadata, project path, source path, redacted search text (up to 14k chars), provenance links |
| `config.json` | user configuration, optional |
| `handoffs/*.md` | human-readable handoff packet, including recent conversation |
| `handoffs/*.json` | machine-readable packet, including canonical events |

Search text is derived from messages, reasoning, tool names/inputs/outputs and file paths, then redacted. It is not the full transcript and it is never sent off the machine.

## Redaction

Before a string enters the index, an export, the dashboard, or a ferry, AgentFerry masks patterns such as:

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

Treat `~/.agentferry` like shell history: useful, sensitive, and worth protecting.

## Network

- The HTTP service binds only to `127.0.0.1`.
- It rejects requests whose `Host` header is not local (DNS-rebinding defense).
- The dashboard loads no external fonts, scripts or images.
- There is no analytics, crash reporting or model call.
- `agentferry serve --open` launches your local browser; it does not upload the URL.

## Threat model

**Protected against**

- accidental upload to a vendor;
- casual browsing of another local user’s sessions through the default service (loopback + Host check);
- secrets in plain text entering the index or a handoff by common key formats.

**Not protected against**

- a malicious process running as the same user, which can read your home directory anyway;
- a shared/remote desktop session where the local browser is visible;
- disk theft (no encryption at rest);
- backups/time-machine copies of `~/.agentferry`;
- a handoff packet you intentionally share containing a secret the redactor missed.

If you work with client data, put `~/.agentferry` on an encrypted volume and apply the same retention policy you use for terminal history.

## Deleting data

```bash
# remove the index, configuration and all handoff packets
rm -rf ~/.agentferry

# Windows PowerShell
Remove-Item -Recurse -Force "$env:USERPROFILE\.agentferry"
```

That does not touch the source sessions; delete those through the originating agent. Native copies written into Claude/Codex are ordinary sessions in those agents and can be removed with their own tooling.

## Reporting a vulnerability

Open a private security advisory on the repository or contact the maintainers before filing a public issue. Do not include real secrets or customer transcripts in a report; use a minimal synthetic fixture.
