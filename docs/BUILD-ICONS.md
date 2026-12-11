# Icons on every build

Every build that produces a runnable program carries the AgentFerry mark. What
that means differs by platform, because only two of the three have a place to
put one inside the binary.

## Windows: linked into the .exe

A Windows program's icon, version and DPI-aware manifest are resources linked
into the exe, not a file beside it. Every recipe that writes a `.exe` therefore
runs `go-winres` (pinned to `v0.3.3`) from
[`engine/build/windows/winres.json`](../engine/build/windows/winres.json) first,
and deletes the generated `rsrc_windows_<arch>.syso` afterwards:

| Build | Recipe |
|---|---|
| Desktop app | `npm run build`, `cd engine && make build` / `make build-release` |
| Headless app | `npm run build -- --headless` |
| Terminal-only CLI | `cd engine && make cli`, `make release-cli` |
| Windows release app | `node scripts/release.mjs --windows`, `make release-windows` |
| Console launcher `agentferry.com` | the release recipes above, whose resources go beside `internal/update/launcher` |
| Server | `cd server && make build-windows` (or `make build` on Windows) |

`go-winres` runs on Linux and macOS too, so a Windows exe cross-built there
gets the icon as well (`make release-cli` uses both arches). A bare `go build`
has no resource and shows the generic Go icon: use one of the recipes above.

Details: [docs/BUILD-WINDOWS.md](BUILD-WINDOWS.md).

## macOS: the .app bundle

macOS reads an app's icon from the bundle (`Info.plist`'s
`CFBundleIconFile`/`CFBundleIconName`, `Resources/agentferry.icns`, and
`Resources/Assets.car` for macOS 26's icon styles), never from a bare Mach-O.
So an executable that must show the mark is an `.app`:

- `npm run build` writes `engine/bin/AgentFerry.app` beside the raw binary;
- `node scripts/release.mjs --macos` packages `release/AgentFerry.app` into
  `agentferry-macos-<arch>.zip` (this is what CI publishes);
- `cd engine && make app` builds `agentferry.app` in the engine folder.

The app is an `LSUIElement` menu-bar app, so the Dock stays clear, but Finder,
Launchpad and the about panel show the bundle's icon.

## Linux: a desktop entry and an icon file

An ELF binary has nowhere to carry an icon. Linux desktops take it from a
`.desktop` entry and an icon file installed beside it:

- `engine/build/linux/agentferry.desktop` names `Icon=agentferry`,
  `Exec=agentferry` and `StartupWMClass=agentferry`;
- `engine/internal/gui/icon-256.png` is the icon shipped as `agentferry.png`.

`npm run build` (desktop, Linux) puts both in `engine/bin/`. The release tarball
from `node scripts/release.mjs --linux` (and `make release-linux`) contains the
binary, `agentferry.desktop` and `agentferry.png`. To install the icon for the
current user:

```sh
install -Dm755 agentferry-linux-amd64 ~/.local/bin/agentferry
install -Dm644 agentferry.desktop ~/.local/share/applications/agentferry.desktop
install -Dm644 agentferry.png ~/.local/share/icons/hicolor/256x256/apps/agentferry.png
update-desktop-database ~/.local/share/applications 2>/dev/null || true
```

## Docker: no icon

A container has no desktop shell, so there is nothing to show an icon in. The
image's binary is the same Linux build; the rule above applies if it is copied
out and run on a desktop.

## Where the artwork comes from

All sizes are generated from the swallow mark by `cd engine && make icons`:

- `engine/build/windows/icon-<size>.png` — the Windows icon group;
- `engine/build/darwin/agentferry.icns` and `AppIcon.icon/` → `Assets.car` — macOS;
- `engine/internal/gui/icon-256.png`, `icon-1024.png` — the Linux icon and the
  app's own artwork;
- `engine/internal/gui/tray.png`, `trayflap/`, `traylinux/` — the tray.

`Assets.car` is compiled from `AppIcon.icon` by Xcode's `actool` on every
macOS build (`npm run build`, `make app`, `make icons` and
`node scripts/release.mjs --macos`), so a changed mark cannot ship as a stale
`.car`. The compiled file is also committed, so a build made on a machine
without Xcode still has one.

## Checking a build

```powershell
# Windows: the icon group is resource #3; the version resource shows the version
(Get-Item engine\bin\agentferry.exe).VersionInfo | Format-List FileVersion,ProductName
```

```sh
# macOS
plutil -p engine/bin/AgentFerry.app/Contents/Info.plist | grep CFBundleIcon
lipo -info engine/bin/AgentFerry.app/Contents/MacOS/agentferry
# Linux
desktop-file-validate engine/bin/agentferry.desktop
```
