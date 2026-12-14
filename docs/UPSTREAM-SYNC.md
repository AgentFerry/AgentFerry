# Syncing upstream Magpie

AgentFerry's `engine/` is a rebranded fork of
[yetone/magpie](https://github.com/yetone/magpie), pinned at a commit in
[`engine/UPSTREAM`](../engine/UPSTREAM). **Every release starts with a sync
to upstream's current `main`.** A version cut from an older pin is not a
release: [`release.yml`](../.github/workflows/release.yml) has an
`upstream` job that runs `node scripts/upstream.mjs --exit-changed` and
fails the whole workflow when the pin is behind.

`npm run check:upstream` reports the commits and files that landed since the
pin. [`.github/workflows/upstream.yml`](../.github/workflows/upstream.yml)
runs it daily and keeps issue "Upstream Magpie changes" current. A sync
closes that issue by moving the pin; the next daily run reports zero.

## What a sync keeps

A sync is **not** a pull or a rebase of the upstream repository. The two
trees differ in every file, because this fork is rebranded:

| Upstream | AgentFerry |
| --- | --- |
| `github.com/yetone/magpie` | `github.com/agentferry/agentferry/engine` |
| `Magpie` / `magpie` / `MAGPIE` | `AgentFerry` / `agentferry` / `AGENTFERRY` |
| `usemagpie.ai` / `usemagpie.com` | `useagentferry.com` |
| gateway `3425`, web UI `3430`, server `3440` | `17625`, `17630`, `17640` |
| Magpie's icons and app bundle | `build/darwin/agentferry.icns`, `build/icon/agentferry*.svg`, the Windows icons |
| upstream's `@*-community` plugin scope | the fork's own scope, where the fork chose one |

These are the fork's decisions. Preserve them, plus the fork's own features
(whatever is not in the branded pin), `engine/UPSTREAM` itself, and the
files under `engine/` that only this repository has. Never copy an
upstream `magpie.svg` or a `MAGPIE.md` over an AgentFerry-named file, and
never let an upstream `3425` into the tree. See
[`docs/PORTS.md`](PORTS.md) and [`docs/BUILD-ICONS.md`](BUILD-ICONS.md).

## Procedure

1. `npm run check:upstream` (or `--json`) to see `ahead`, the commit list
   and the changed files. Clone `yetone/magpie` into its own directory;
   never add it as a remote of this repository or run `git merge` against
   its history directly.
2. Make three trees: the **pin** (`git worktree add --detach <pin-sha>`),
   the **upstream HEAD**, and the **current fork**. Brand the pin and the
   HEAD trees with the forward mapping above, including the port numbers,
   so they can be compared to the fork byte for byte. A reverse mapping
   is a good check: a fork file with no local edits must map back to its
   pinned original exactly.
3. For each file in `git diff --name-only <pin> <HEAD>`:
   - new upstream file, absent in the fork: add the branded file;
   - upstream deleted file, present in the fork: delete it;
   - otherwise do a three-way merge with `git merge-file -p <fork> <branded-pin> <branded-HEAD>`.
     Most files merge cleanly. A file with no local fork edits can simply
     take the branded HEAD.
4. Resolve the remaining conflicts by hand. Take upstream's new behavior,
   keep the fork's branding, palette, icons, ports and features. A test
   brought in from upstream may assume a semantic the fork deliberately
   changed; adapt its assertion and say why in the test.
5. Update `engine/UPSTREAM` with upstream HEAD's sha, date and version
   (`git describe --tags` on the clone), and `docs/ENGINE.md` if it names
   the pin.
6. Run the acceptance checks in
   [`engine/docs/code-standards.md`](../engine/docs/code-standards.md):
   `go build ./...`, `go vet ./...`, `gofmt -l`, `go test` on the packages
   the sync touched (and `npm test` when the sync is large),
   `npm run build:headless && npm run smoke`, and
   `npm run check:upstream` again — it must say "up to date".
7. Record the sync in the release's CHANGELOG entry: the old and new pins,
   and which upstream areas were merged.

## Why the three-way merge

The fork and upstream disagree on ~10,000 paths by content, so a plain
`git merge` of the upstream repository sees thousands of spurious
additions/deletions and can wipe files that only the fork has. Branding
both sides first reduces the difference to the fork's real decisions;
`git merge-file` then applies only upstream's commits since the pin, file
by file. `scripts/upstream.mjs` says the same thing in its report:
"Merge what matters, never blind-pull".

## If the release workflow fails

A green `upstream` job plus a failed `build` job is not an upstream sync
problem. Check the failing step's log. Every `build` job runs
`node scripts/release.mjs <platform>`; its `assetsPack()` must generate
**both** `internal/gui/assets.zip` (`build/assetpack`) and the `*.gz`
files `build/datapack` writes beside the JSON that `-tags packedassets`
embeds. A missing one makes `//go:embed` fail at build time, with no
artifacts uploaded and no release published. The Makefile's `assets-pack`
target is the reference for what a packed build needs.
