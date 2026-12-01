# Build a Windows `.exe`

AgentFerry ships an Electron shell. On Windows, `electron-builder` produces either:

- an **NSIS installer** — `release\AgentFerry-0.1.0-x64.exe`; and/or
- an **unpacked app folder** — `release\win-unpacked\AgentFerry.exe`, runnable without installation.

Build on Windows for Windows. Cross-building from Linux/macOS is possible with Wine but is not the supported path.

## 1. Requirements

- Windows 10/11 (x64; arm64 is supported by the config)
- Node.js **22.5+** — `node -v`
- npm 10+
- ~1 GB free disk for `node_modules`, Electron and the build output
- Internet on the first build (Electron + NSIS tooling are downloaded once and cached)

The repository does not commit `node_modules` or `dist`; install and build first.

## 2. Install and build

Open **PowerShell** in the project folder:

```powershell
cd D:\work\agent-session-switch

npm ci                 # or: npm install
npm run build          # TypeScript -> dist/
```

Smoke-test the desktop shell before packaging:

```powershell
npm run desktop
```

If that window opens and the dashboard works, packaging will work.

## 3. Build the installer

```powershell
npm run dist:win
```

This runs the TypeScript build and then `electron-builder --win nsis --x64`.

Output:

```text
release\
├── AgentFerry-0.1.0-x64.exe          ← installer
├── win-unpacked\                     ← the installed app, unpacked
└── builder-effective-config.yaml
```

The NSIS installer is per-user by default, lets the user choose the install directory, and creates Start Menu / desktop shortcuts. It is not code-signed, so Windows SmartScreen may show “Windows protected your PC” — choose **More info → Run anyway** for a local build.

### Build both x64 and arm64

The repository config lists both architectures:

```powershell
npm run dist
```

On Windows this produces `AgentFerry-0.1.0-x64.exe` and `AgentFerry-0.1.0-arm64.exe`. Use `dist:win` if you only need x64 and want a faster build.

## 4. Build a portable folder (no installer)

```powershell
npm run pack:win
```

Output:

```text
release\win-unpacked\AgentFerry.exe
```

Double-click `AgentFerry.exe`, or zip the whole `win-unpacked` folder to distribute it. Keep the folder intact; the executable needs the adjacent `resources`, `locales` and DLLs.

## 5. Where the app stores data

```text
%USERPROFILE%\.agentferry\
├── index.json
├── config.json
└── handoffs\
```

The Electron app starts the same loopback service as `agentferry serve`. The installer does not bundle any user sessions. On first launch the dashboard offers **Scan now**.

## 6. Troubleshooting

### Electron download fails (`socket hang up`, timeout)

Electron’s postinstall downloads a ~100 MB binary. Retry, or use a mirror:

```powershell
$env:ELECTRON_MIRROR="https://npmmirror.com/mirrors/electron/"
npm install
```

If `electron-builder` itself fails downloading NSIS/winCodeSign tools:

```powershell
$env:ELECTRON_BUILDER_BINARIES_MIRROR="https://npmmirror.com/mirrors/electron-builder-binaries/"
npm run dist:win
```

The CLI and tests do **not** need the Electron binary; only `desktop`, `pack` and `dist` do.

### `Cannot create symbolic link` / winCodeSign extraction error

Windows needs symlink permission to extract the signing tool. Enable **Settings → Privacy & security → For developers → Developer Mode**, or run the terminal as Administrator once, then retry.

### `EPERM`, file locked, or antivirus blocks the build

- Close any running `AgentFerry.exe`.
- Add the project folder and `release\` to your antivirus exclusions.
- Do not build into a OneDrive-synced folder while it is syncing.
- `rmdir /s /q release` and retry.

### arm64 build fails on an x64 machine

Use the x64-only command:

```powershell
npm run dist:win
```

### App opens a blank window

Run the packaged app from PowerShell to see main-process errors:

```powershell
.\release\win-unpacked\AgentFerry.exe
```

Make sure `npm run build` completed and `dist\src\server.js`, `ui\index.html` and `electron\main.cjs` exist. Re-run `npm run pack:win` after any source change.

### SmartScreen warns about the installer

Expected for an unsigned build. For public distribution, buy a code-signing certificate and set:

```powershell
$env:CSC_LINK="C:\path\to\certificate.pfx"
$env:CSC_KEY_PASSWORD="..."
npm run dist:win
```

Never commit the certificate or password.

### I want a different name/version/icon

- Product name and installer options: `electron-builder.yml`
- Version: `package.json`
- Icon: `build/icon.ico` (Windows), `build/icon.png` (macOS/Linux source)

## 7. What is packaged

`electron-builder.yml` includes only:

```text
dist/**          compiled core, CLI, server, adapters (tests excluded)
ui/**            dashboard + demo
electron/**      main.cjs + preload.cjs
package.json
README.md
LICENSE
```

Production dependencies (`fzstd`, `sql.js`) are included automatically. `sql.js` wasm is kept available inside the asar; the server falls back to it when Electron’s Node runtime does not expose `node:sqlite`.

## 8. Verify the build

1. Launch `AgentFerry.exe`.
2. Click **Scan now**; confirm your agents appear in the left rail.
3. Open a session, click **Ferry to another agent**, choose Codex or Claude Code.
4. Confirm the continuity report appears.
5. For a native ferry, run the displayed `codex resume …` / `claude --resume …` from the target working directory and verify the session is listed.

The test suite (`npm test`) proves the writers and source-immutability invariants with fixtures, but the final `resume` check should be done against your installed agent versions.
