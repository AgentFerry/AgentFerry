# Contributing

Thanks for helping make agent sessions portable. By participating you agree to
the [Code of Conduct](CODE_OF_CONDUCT.md).

## Setup

Go 1.26.8+ is required (the toolchain is fetched automatically if missing);
Node 22+ is only for the build scripts.

```bash
git clone https://github.com/agentferry/agentferry.git
cd agentferry
npm run build       # engine/bin/agentferry — the desktop app
npm start           # open it
```

> If you are working from a fork, replace the clone URL with your fork's URL.

On Linux the desktop build links GTK 3 and WebKitGTK 4.1. If you don't have
them, build headless instead:

```bash
npm run build:headless
npm run smoke
```

## What to work on

- **Agent support** — a new reader (or a fix for a format that drifted) in
  `engine/internal/sessions`. Read [docs/ADAPTERS.md](docs/ADAPTERS.md). Include
  a fixture test.
- **A native carry path** — only for a format you can verify against a real
  installation. Add a round-trip test and keep the source read-only.
- **Memory or library targets** — a managed block for an agent's own rule file.
  Keep user text outside the markers untouched and prove idempotency.
- **Gateway, providers, routing, accounts** — see
  [engine/docs/subsystems/](engine/docs/subsystems/).
- **UI** — the pages are dependency-free HTML/CSS/JS in
  `engine/internal/gui/assets/`; the desktop window, the web UI and the TUI
  share them.
- **Upstream Magpie changes** — the daily workflow keeps an issue with what
  landed since `engine/UPSTREAM`; merge what matters as described in
  [docs/UPSTREAM.md](docs/UPSTREAM.md). This is repository maintenance: the
  shipped client never contacts upstream.
- **Docs** — corrections to store paths and limitations are valuable.

## Engine checklist

- [ ] `engine/` is a vendored fork; keep the original MIT `LICENSE` and
      `THIRD_PARTY_NOTICES` intact.
- [ ] Prefer the smallest local patch; do not reformat upstream files.
- [ ] Do not add telemetry, a hosted partner/market/share/update endpoint, or
      a vendor URL. Expose a new endpoint through an `AGENTFERRY_*` setting.
- [ ] Update `engine/README.md` (pinned commit and the change list) and
      `docs/ENGINE.md` when behaviour or status changes.
- [ ] `npm run build && npm start` works; `npm run build:headless && npm run smoke`
      is clean.
- [ ] `go -C engine test ./internal/memory ./internal/stats` and
      `go -C engine test ./internal/provider -run 'Partner'` are clean when
      touching those packages. The full provider suite includes real
      Codex-app integration tests and is not run in CI.

## Code style

- Go, formatted with `gofmt`; follow [engine/docs/code-standards.md](engine/docs/code-standards.md).
- Never write to an agent's store outside a dedicated writer.
- Never replace a user's memory file wholesale; write only a marked block and
  prove idempotency with a test.
- Errors are caught per file, not per scan.

## Tests

```bash
npm test                                  # go vet ./... && go test ./... in engine/
go -C engine test ./internal/sessions     # a package while you work
```

A PR that changes a parser must add or update a fixture. A PR that changes a
writer must prove the source hash is unchanged.

## Commits and PRs

- Keep changes scoped; one adapter or one behaviour per PR.
- Explain the **store format** and the **loss tradeoff**, not only the code.
- Do not include real customer transcripts or secrets in fixtures.

## Security

Do not file public issues containing secrets. See [docs/PRIVACY.md](docs/PRIVACY.md)
and open a private security advisory for vulnerabilities.
