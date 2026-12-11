# Releasing AgentFerry

Releases are built by GitHub Actions, not on a maintainer's laptop. The
workflow is [`.github/workflows/release.yml`](../.github/workflows/release.yml),
and the packaging script it runs is [`scripts/release.mjs`](../scripts/release.mjs).

## Triggers

| What you push | What the workflow does |
|---|---|
| Any commit to `main` | Builds every artifact and refreshes the rolling **`main-latest`** prerelease. If `package.json` has a version that has no `v<version>` tag yet, it also publishes that versioned release. |
| A tag such as `v0.2.0` | Builds every artifact and publishes the versioned release for that tag. |
| **Run workflow** (Actions → release) | Builds and publishes the versioned release, using the `tag` input when given, otherwise the `package.json` version. |

Every run also builds and pushes two Docker images: the headless app to
`ghcr.io/<owner>/<repo>` and the shared server to
`ghcr.io/<owner>/<repo>-server`, each with `sha-<commit>`, `v<version>` and,
from `main` or a tag, `latest` tags.

## What the workflow builds

| Runner | Command | Artifact |
|---|---|---|
| `windows-latest` | `node scripts/release.mjs --windows` | `agentferry-windows-amd64.exe`, `agentferry-windows-arm64.exe` |
| `macos-15-intel` | `node scripts/release.mjs --macos` | `agentferry-macos-amd64.zip` (an `.app` bundle) |
| `macos-15` | `node scripts/release.mjs --macos` | `agentferry-macos-arm64.zip` |
| `ubuntu-latest` | `node scripts/release.mjs --linux` | `agentferry-linux-amd64.tar.gz` |

`macos-13` was retired by GitHub in December 2025; `macos-15-intel` is the
current and last x86_64 image. Each build job has a 90-minute timeout because a
job that asks for a retired runner label queues forever instead of failing.

The packaging script runs `go build` with the release tags
(`production,packedassets,grpcnotrace`, plus `comlauncher,conptypair` on
Windows and `gtk3` on Linux), after packing the UI assets and generating the
Windows icon/version resources. Every artifact carries the app's icon: the
Windows exes (and the console launcher) link it in, the macOS artifact is an
`.app` bundle, and the Linux tarball ships `agentferry.desktop` and
`agentferry.png` beside the binary ([docs/BUILD-ICONS.md](BUILD-ICONS.md)).
A final job downloads every artifact, writes `SHA256SUMS.txt`, and publishes:

- the versioned release at `/releases/tag/v<version>`, and
- the rolling `main-latest` prerelease, replaced on every push to `main`.

## Workflow actions

GitHub moves hosted actions to a newer Node runtime every few years. An action
major that still targets the retired runtime keeps working only because the
runner forces it, and prints a deprecation warning on every job. Both workflows
therefore pin current majors (`actions/checkout@v7`, `actions/setup-node@v7`,
`actions/setup-go@v7`, `actions/upload-artifact@v7`,
`actions/download-artifact@v8`, and the Docker actions at v4/v7).

Two things keep this from regressing:

- `.github/dependabot.yml` checks the `github-actions` ecosystem weekly and
  groups the updates into one PR.
- `scripts/check-actions.mjs` runs in CI and fails when a workflow pins a known
  action below the first major that runs on the current runtime. Raise the
  `MINIMUM` map in that script when an action moves to the next runtime.

## Pre-flight checklist

- [ ] `package.json` `version` matches the tag you intend to push.
- [ ] `package.json` `repository`, `homepage` and `bugs` point at the real repository.
- [ ] `README.md`, `README.zh-CN.md`, `CONTRIBUTING.md`, `SECURITY.md` and `.github/ISSUE_TEMPLATE/config.yml` use the real URL.
- [ ] `CHANGELOG.md` has an entry for the version.
- [ ] `LICENSE` copyright holder is correct.
- [ ] `npm run build` and `npm start` work locally.
- [ ] `npm run build:headless && npm run smoke` is clean locally.
- [ ] `engine/README.md` still names the pinned upstream commit, and the MIT
      license plus `engine/THIRD_PARTY_NOTICES` are present.
- [ ] No `~/.config/agentferry` data, `engine/bin/`, `.env` files or screenshots with real transcripts are tracked.
- [ ] `git status --ignored` shows only expected generated files.
- [ ] The working tree is clean and the tag is pushed from `main`.

## Cut a release

```bash
# 1. Update the version and changelog
npm version 0.2.0 --no-git-tag-version   # or edit package.json by hand
# edit CHANGELOG.md

# 2. Commit and tag
git add package.json CHANGELOG.md
git commit -m "release: v0.2.0"
git tag v0.2.0

# 3. Push the commit and the tag
git push origin main
git push origin v0.2.0
```

The `main` push starts a rolling build, then the tag push starts the versioned
release. The versioned release is *not* a draft: the workflow publishes it
directly, so the version bump, changelog and tag must all be reviewed before
pushing.

If a build fails, fix it on `main` and push again. `main-latest` is replaced
automatically. A versioned release that was already published can be edited in
the GitHub UI, or deleted and re-published by running the workflow with its tag
as input.

## Verify a release

1. Open the release page and check that all expected files are present:
   - Windows `.exe` for `amd64` and `arm64`
   - macOS `.zip` for `x64` and `arm64`
   - Linux `.tar.gz`
   - `SHA256SUMS.txt`
2. Download one artifact per platform and smoke-test it:
   - the window opens and the tray icon appears;
   - the Projects page, the window's first, lists the folders the agents worked
     in (or asks which agents' sessions may be read);
   - the Sessions page lists at least one agent's sessions (or says none);
   - `agentferry --help` and `agentferry tui` work.
3. Download and test the Docker image (see [DOCKER.md](DOCKER.md)):
   ```bash
   docker pull ghcr.io/<owner>/<repo>:v0.2.0
   docker run --rm -p 17630:17630 -p 17625:17625 -v agentferry-data:/config \
     ghcr.io/<owner>/<repo>:v0.2.0 serve --web=0.0.0.0:17630
   ```

## Code signing

Release builds are **unsigned**. Signing is optional for building but matters
for the "install without a security warning" experience:

- **Windows**: an Authenticode certificate from a trusted CA removes the
  SmartScreen "Windows protected your PC" prompt. Sign with `signtool` after
  packaging if you have one.
- **macOS**: a Developer ID certificate plus notarization removes the
  Gatekeeper prompt. Without it, macOS reports the app as "damaged"; users
  clear the quarantine attribute once with
  `xattr -dr com.apple.quarantine /Applications/AgentFerry.app`
  (right-click → Open does not bypass the "damaged" dialog).
- **Linux**: the tarball is not signed by default. Publish `SHA256SUMS.txt` (the
  workflow does).

For an open-source project, an Authenticode certificate usually comes from
SignPath.io's free-for-OSS program or Azure Trusted Signing; Apple's Developer
ID requires the paid Apple Developer Program. Never commit certificates or
passwords, and treat a signing secret like a production credential.

## Docker images

There are two images, built and pushed by the release workflow.

The app image is built from the repository root [`Dockerfile`](../Dockerfile),
which compiles the engine's headless build (`nogui,grpcnotrace`) and runs as
non-root UID 65532 on Debian 13:

- `/config` volume holds settings, sign-ins, library, memory and caches;
- the gateway listens on `17625` and the web UI on `17630`;
- healthcheck runs `agentferry healthcheck`.

The shared server image is built from [`server/Dockerfile`](../server/Dockerfile)
and runs as non-root UID 10001 on Alpine:

- `/data` volume holds the files the database points at;
- the API listens on `17640`;
- the binary's version is injected with `-X main.version`, and
  `AGENTFERRY_VERSION` can override it at runtime.

`docker/build-push-action` builds `linux/amd64,linux/arm64` with the GitHub
Actions cache. No extra secrets are needed; it uses `GITHUB_TOKEN` with
`packages: write`.

## Manual build fallback

If Actions is unavailable:

```powershell
npm run build
node scripts/release.mjs --windows
```

```bash
node scripts/release.mjs --macos    # on macOS
node scripts/release.mjs --linux    # on Linux, with GTK 3 and WebKitGTK 4.1
docker build -t agentferry:local .
```

Manual artifacts must be checksummed and attached to the same draft release, so
users see one set of files.
