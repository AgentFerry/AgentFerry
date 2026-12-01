# Contributing

Thanks for helping make agent sessions portable.

## Setup

```bash
git clone https://github.com/agentferry/agentferry.git
cd agentferry
npm install
npm run build
npm test
```

Node.js 22.5+ is recommended. The UI has no build step; `ui/index.html` is served directly. `npm run build:demo` creates self-contained demo files for visual review.

## What to work on

- **New read adapter** — the highest-value contribution. Read [docs/ADAPTERS.md](docs/ADAPTERS.md). Include a fixture test.
- **Native writer** — only for a format you can verify against a real installation. Add a round-trip test and keep the source read-only.
- **Format drift** — if an agent changed its store, update the adapter, the capability matrix and the test fixture.
- **UI** — the dashboard is dependency-free HTML/CSS/JS in `ui/`.
- **Docs** — corrections to store paths and limitations are valuable.

## Adapter checklist

- [ ] Registered in `src/adapters/index.ts`.
- [ ] Definition in `src/registry.ts` with honest capabilities.
- [ ] `detect` is cheap and `scan` tolerates partial/corrupt files.
- [ ] Stable `externalId` (store id, else hash of source path).
- [ ] Header cwd is authoritative; slug decode is fallback only.
- [ ] Subagents are skipped or marked `sidechain`.
- [ ] Mirrored events are deduplicated.
- [ ] Fixture test added.
- [ ] `npm run typecheck && npm test` clean.
- [ ] Store path added to `docs/ADAPTERS.md` and `docs/CAPABILITY-MATRIX.md`.

## Code style

- TypeScript, ESM, strict mode.
- No runtime dependency unless there is a clear reason (`fzstd` and `sql.js` are the only two).
- Prefer small pure helpers in `src/util.ts` / `src/adapters/base.ts` over duplication.
- Never write to an agent’s store outside a dedicated writer.
- Errors are caught per file, not per scan.

## Tests

```bash
npm test
```

The suite covers 21 adapter fixtures, loss scoring, native writers, source immutability, search/CJK, redaction, HTTP and CLI. A PR that changes a parser must add or update a fixture. A PR that changes a writer must prove the source hash is unchanged.

## Commits and PRs

- Keep changes scoped; one adapter or one behavior per PR.
- Explain the **store format** and the **loss tradeoff**, not only the code.
- Include the output of `agentferry doctor` for a new adapter if possible (redact paths/secrets).
- Do not include real customer transcripts or secrets in fixtures.

## Security

Do not file public issues containing secrets. See [docs/PRIVACY.md](docs/PRIVACY.md) and open a private security advisory for vulnerabilities.
