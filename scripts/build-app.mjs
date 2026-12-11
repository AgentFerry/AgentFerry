#!/usr/bin/env node
// Build the AgentFerry desktop app (the vendored Go engine, with its Wails
// window) into engine/bin. AgentFerry is one Go/Wails program, as Magpie is:
// the same binary is the window, the tray, the TUI, the web UI and the CLI.
//
//   node scripts/build-app.mjs             the desktop app for this machine
//   node scripts/build-app.mjs --headless  no GUI (no cgo), for Docker/CI
//
// The desktop build links the platform webview. On Windows and macOS that is
// pure Go (WebView2 / WKWebView); on Linux it needs cgo with GTK 3 and
// WebKitGTK 4.1 installed, so a Linux desktop build is built on the machine
// that runs it. The headless build uses `nogui` and cross-compiles anywhere.

import { spawnSync } from "node:child_process";
import { chmodSync, cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const root = path.resolve(fileURLToPath(new URL("..", import.meta.url)));
const engineDir = path.join(root, "engine");
const outDir = path.join(engineDir, "bin");
const exe = process.platform === "win32" ? "agentferry.exe" : "agentferry";
const out = path.join(outDir, exe);

const headless = process.argv.includes("--headless");

const pkg = JSON.parse(readFileSync(path.join(root, "package.json"), "utf8"));
const version = process.env.AGENTFERRY_VERSION || pkg.version || "dev";

mkdirSync(outDir, { recursive: true });

const go = process.env.GO || "go";
const cgo = headless || process.platform === "win32" ? "0" : "1";
let tags = headless ? "nogui grpcnotrace" : "production grpcnotrace";
if (!headless && process.platform === "linux") tags += " gtk3";

let ldflags = `-s -w -X main.version=${version}`;
// A Windows desktop app is linked as a GUI program: no console window.
if (!headless && process.platform === "win32") ldflags += " -H windowsgui";

const args = ["build", "-tags", tags, "-trimpath", "-ldflags", ldflags, "-o", out, "."];

const env = {
  ...process.env,
  CGO_ENABLED: cgo,
  GOTOOLCHAIN: process.env.GOTOOLCHAIN || "auto",
};

// A Windows program carries its icon, version and DPI-aware manifest as
// resources linked into the exe, not as a file beside it: go-winres writes
// rsrc_windows_<arch>.syso from build/windows/winres.json, which go build
// picks up, and it is removed once the build is done.
let rsrc = null;
if (process.platform === "win32") {
  const arch = process.arch === "arm64" ? "arm64" : "amd64";
  const fileVersion = version.replace(/^v/, "").replace(/[^0-9.].*$/, "") || "0.0.0";
  rsrc = path.join(engineDir, `rsrc_windows_${arch}.syso`);
  const winres = spawnSync(
    go,
    [
      "run",
      "github.com/tc-hib/go-winres@v0.3.3",
      "make",
      "--in",
      "build/windows/winres.json",
      "--arch",
      arch,
      "--out",
      "rsrc",
      "--file-version",
      fileVersion,
      "--product-version",
      fileVersion,
    ],
    { cwd: engineDir, env, stdio: "inherit" },
  );
  if (winres.error || winres.status !== 0) {
    rmSync(rsrc, { force: true });
    console.error("Could not make the Windows icon and manifest resources (go-winres).");
    process.exit(winres.status ?? 1);
  }
}

const result = spawnSync(go, args, {
  cwd: engineDir,
  env,
  stdio: "inherit",
  shell: false,
});

if (rsrc) rmSync(rsrc, { force: true });

if (result.error) {
  console.error(
    `Could not run Go (${go}). Install Go 1.26+ or set GO to the toolchain's path.\n` +
      `Underlying error: ${result.error.message}`,
  );
  process.exit(1);
}
if (result.status !== 0) process.exit(result.status ?? 1);

// macOS 26 draws the app icon from Assets.car, which Xcode's actool compiles
// from AppIcon.icon. Recompile it for every bundle: the copy kept in the tree
// is only for builds made on machines without Xcode, and goes stale as soon
// as the mark changes.
function compileAssetsCar() {
  const icons = path.join(engineDir, "build", "darwin");
  const staging = path.join(icons, "actool");
  rmSync(staging, { recursive: true, force: true });
  mkdirSync(staging, { recursive: true });
  const result = spawnSync(
    "xcrun",
    [
      "actool",
      path.join(icons, "AppIcon.icon"),
      "--compile", staging,
      "--platform", "macosx",
      "--minimum-deployment-target", "11.0",
      "--app-icon", "AppIcon",
      "--output-partial-info-plist", path.join(staging, "partial.plist"),
    ],
    { cwd: engineDir, stdio: "inherit" },
  );
  if (result.error || result.status !== 0) {
    console.error("Could not compile the macOS app icon (xcrun actool; install Xcode command line tools).");
    process.exit(result.status ?? 1);
  }
  const compiled = path.join(staging, "Assets.car");
  if (!existsSync(compiled)) {
    rmSync(staging, { recursive: true, force: true });
    console.error(
      "actool produced no Assets.car: AppIcon.icon needs Xcode 26 (Icon Composer); " +
        "the older actool exits 0 and writes nothing.",
    );
    process.exit(1);
  }
  cpSync(compiled, path.join(icons, "Assets.car"));
  rmSync(staging, { recursive: true, force: true });
}

// macOS draws an app's icon from its .app bundle (Info.plist, .icns and, on
// macOS 26, Assets.car), not from the bare Mach-O: the window shown here is
// the bundle, with the same binary inside (engine/Makefile app does this too).
if (process.platform === "darwin" && !headless) {
  compileAssetsCar();
  const app = path.join(outDir, "AgentFerry.app");
  const macOSDir = path.join(app, "Contents", "MacOS");
  const resources = path.join(app, "Contents", "Resources");
  rmSync(app, { recursive: true, force: true });
  mkdirSync(macOSDir, { recursive: true });
  mkdirSync(resources, { recursive: true });
  cpSync(out, path.join(macOSDir, "agentferry"));
  chmodSync(path.join(macOSDir, "agentferry"), 0o755);
  cpSync(path.join(engineDir, "build", "darwin", "agentferry.icns"), path.join(resources, "agentferry.icns"));
  cpSync(path.join(engineDir, "build", "darwin", "Assets.car"), path.join(resources, "Assets.car"));
  cpSync(path.join(engineDir, "THIRD_PARTY_NOTICES"), path.join(resources, "THIRD_PARTY_NOTICES"));
  const plist = readFileSync(path.join(engineDir, "build", "darwin", "Info.plist"), "utf8").replaceAll("@VERSION@", version);
  writeFileSync(path.join(app, "Contents", "Info.plist"), plist);
  console.log(`app: ${app} (${version}, desktop)`);
}

// An ELF binary has nowhere to carry an icon. The desktop entry and the
// 256px PNG beside the binary give a Linux desktop the app's mark.
if (process.platform === "linux" && !headless) {
  cpSync(path.join(engineDir, "build", "linux", "agentferry.desktop"), path.join(outDir, "agentferry.desktop"));
  cpSync(path.join(engineDir, "internal", "gui", "icon-256.png"), path.join(outDir, "agentferry.png"));
}

console.log(`app: ${out} (${version}, ${headless ? "headless" : "desktop"})`);
