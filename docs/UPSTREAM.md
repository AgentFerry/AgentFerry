# Following upstream Magpie

The engine is a rebranded fork of [yetone/magpie](https://github.com/yetone/magpie)
under MIT. Upstream keeps improving it; this repository follows those changes
on purpose, at its own pace.

This is repository maintenance, not a feature of the shipped app: the client
never contacts upstream, and nothing is vendored at build time. The pin and
the tooling exist so whoever maintains this repository can see what changed
and merge what is worth taking.

## The pin

[`engine/UPSTREAM`](../engine/UPSTREAM) names the upstream commit the engine
was last brought level with:

```text
repo=yetone/magpie
commit=d818f697a491a323f8403b2253299b0291b1844c
date=2026-12-10
version=0.1.6127
```

Everything in `engine/` at or before that commit is the fork; everything
after it is a local change AgentFerry made. `version` is the Magpie release
the engine is level with; `plugin.MagpieCompatVersion` repeats it as the floor
community plugins' `engines.magpie` is judged against
([plugin-runtime](../engine/docs/subsystems/provider-plugins.md)), since their `0.1.<build>`
numbers are a different series from AgentFerry's own releases. Bumping the pin
means bumping that constant and this line together.

## The daily check

`.github/workflows/upstream.yml` runs at 01:17 UTC every day (09:17 in
China) and on demand. It asks GitHub for the commits after the pin and keeps
one open issue, **Upstream Magpie changes**, whose body is the current
report: commit list, authors, and the files each touched. If the repository
has issues disabled, the same report is in the workflow run's summary.

By hand:

```sh
node scripts/upstream.mjs                  # what changed
node scripts/upstream.mjs --report r.md    # also write a Markdown report
node scripts/upstream.mjs --json
node scripts/upstream.mjs --exit-changed   # exit 1 when there are changes
```

Set `GITHUB_TOKEN` to avoid the unauthenticated API's rate limit; CI provides
one automatically.

## Merging

1. Read the issue. Skip upstream's tests-only, release-plumbing and
   unrelated-product commits unless they fix something this fork has.
2. Fetch the upstream tree at a chosen commit into a temporary checkout —
   never merge into the working tree by pulling the whole history:

   ```sh
   git clone https://github.com/yetone/magpie /tmp/magpie
   git -C /tmp/magpie log --oneline <pin>..<commit> -- engine/
   ```

   Upstream's engine lives under its own root; compare file by file against
   `engine/`.
3. Apply the rebrand to anything copied from upstream:

   ```sh
   sed -e 's#github.com/yetone/magpie#github.com/agentferry/agentferry/engine#g' \
       -e 's/Magpie/AgentFerry/g' \
       -e 's/magpie/agentferry/g'
   ```

   Check the result: upstream comments and test names must read as
   AgentFerry's. The fork's own changes (the archive, import, deployment)
   must not be overwritten.
4. Run the engine's checks before committing:

   ```sh
   go -C engine build ./...
   go -C engine test ./internal/gateway ./internal/provider ./internal/cli
   npm run check:actions
   ```

5. Update `engine/UPSTREAM` to the merged upstream commit and date. The next
   daily run then reports only what came after it.

## What is already ours

Do not merge these away; upstream has no equivalent:

- `internal/archive`, `internal/archiveclient` and the gateway's
  `conversation_archive.go` — the server's conversation archive.
- `internal/magpieimport` and `agentferry import magpie` — the config importer.
- `docker-compose.yml` profiles and the deployment docs.
- The rebrand itself, the licenses, and the READMEs.
