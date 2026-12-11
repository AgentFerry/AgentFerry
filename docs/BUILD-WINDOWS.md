# Build the Windows app

AgentFerry is a Go/Wails program, not an Electron app. On Windows the build is pure Go — no cgo, no GTK — and it cross-compiles both architectures from one Windows machine.

## Requirements

- Windows 10/11
- Go **1.26.8+** — `go version` (the build fetches the exact toolchain automatically when it is missing)
- Node.js **22+** — only for the build scripts
- WebView2 — installed by default on Windows 11 and current Windows 10; the installer-free app needs it at runtime

## Build and run

```powershell
npm run build     # -> engine\bin\agentferry.exe, linked as a GUI program
npm start         # open it
npm run smoke     # optional: start it headless, check the web surface, stop it
```

`npm run build` runs `go build -tags "production grpcnotrace"` with `-H windowsgui`, so launching the exe opens the window without a console.

### Icon, version and manifest

A Windows program's icon is a resource linked into the exe, not a file beside
it. `npm run build` therefore generates the resources with `go-winres` (pinned
to `v0.3.3` in `scripts/build-app.mjs`) before `go build`, from
`engine/build/windows/winres.json`:

- the icon group in nine sizes, drawn from the swallow mark by
  `cd engine && make icons`;
- a per-monitor-v2 DPI-aware manifest, so the window is not blurry on a scaled
  display;
- the version resource taken from `package.json`.

The resulting `rsrc_windows_<arch>.syso` is linked into the exe and deleted
once the build finishes. `cd engine && make build` does the same on Windows,
and so do the headless (`npm run build -- --headless`), CLI (`make cli`,
`make release-cli`), release and server recipes: every Windows exe this
repository builds carries the icon. `node scripts/release.mjs --windows` also
links the resources into the console launcher (`agentferry.com`).
A bare `go build` has no such resource and shows the generic Go icon — use one
of the two commands above. The release build embeds the same resource with its
own file version.

Icons on macOS and Linux builds: [docs/BUILD-ICONS.md](BUILD-ICONS.md).

## Package a release build

```powershell
node scripts/release.mjs --windows
```

This reproduces the engine's `make release-windows`:

1. generates the exe icon and version resources with `go-winres`;
2. builds the console launcher (`internal/update/launcher-<arch>.com`) that a terminal runs for `agentferry`;
3. packs the UI assets into `internal/gui/assets.zip`;
4. builds `release\agentferry-windows-amd64.exe` and `release\agentferry-windows-arm64.exe`.

The release is unsigned; Windows SmartScreen may warn on first run. Sign it with your own certificate (or sign in CI with a stored one) if you distribute it widely.

## See also

- [docs/BUILD-ICONS.md](BUILD-ICONS.md) — icons on every platform's builds
- [docs/ENGINE.md](ENGINE.md) — how the app is built and what is in it
- [docs/RELEASING.md](RELEASING.md) — the release workflow
- [engine/Makefile](../engine/Makefile) — the engine's own build targets
