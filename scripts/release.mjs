#!/usr/bin/env node
// Package AgentFerry's desktop app for release. The app is the engine (Go +
// Wails); this script only reproduces what engine/Makefile does for each
// platform, in a way a GitHub runner without GNU make can run.
//
//   node scripts/release.mjs --windows   engine/bin -> release/agentferry-windows-{amd64,arm64}.exe
//   node scripts/release.mjs --macos     release/agentferry-macos-<arch>.zip (an .app bundle)
//   node scripts/release.mjs --linux     release/agentferry-linux-<arch>.tar.gz
//
// Packaging is unsigned: macOS Gatekeeper and Windows SmartScreen may warn
// until a release is signed with the maintainer's certificates.

import { spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const root = path.resolve(fileURLToPath(new URL("..", import.meta.url)));
const engineDir = path.join(root, "engine");
const releaseDir = path.join(root, "release");

const pkg = JSON.parse(readFileSync(path.join(root, "package.json"), "utf8"));
const version = process.env.AGENTFERRY_VERSION || pkg.version || "dev";
const kind = process.argv.includes("--windows")
  ? "windows"
  : process.argv.includes("--macos")
    ? "macos"
    : process.argv.includes("--linux")
      ? "linux"
      : process.platform === "win32"
        ? "windows"
        : process.platform === "darwin"
          ? "macos"
          : "linux";

function run(cmd, args, env = {}) {
  const result = spawnSync(cmd, args, {
    cwd: engineDir,
    env: { ...process.env, GOTOOLCHAIN: process.env.GOTOOLCHAIN || "auto", ...env },
    stdio: "inherit",
    shell: false,
  });
  if (result.error) {
    console.error(`${cmd}: ${result.error.message}`);
    process.exit(1);
  }
  if (result.status !== 0) process.exit(result.status ?? 1);
}

function go(args, env) {
  run(process.env.GO || "go", args, env);
}

// The UI's files are packed into one zip a release carries instead of the
// tree (engine/internal/gui/assets_packed.go), and the JSON snapshots a
// packedassets file embeds as <name>.gz are gzipped beside their tree's
// copy (engine/build/datapack). Neither is kept in git; every release
// build makes both, as the Makefile's assets-pack does. A build with
// -tags packedassets fails at //go:embed when either is missing. The chat
// page's zip is packed as Zstandard too (chatpage_packed.go), as the
// Makefile's assets-pack does.
function assetsPack() {
  go(["run", "./build/assetpack", "internal/gui/assets", "internal/gui/assets.zip"]);
  go(["run", "./build/datapack"]);
  go(["run", "./build/chatpack", "internal/gateway/chatpage/chat-demo-v0.1.1.zip", "internal/gateway/chatpage/chat-demo.packed.zip"]);
}

const APP_LDFLAGS = `-s -w -X main.version=${version}`;

function buildWindows() {
  const fileVersion = version.replace(/^v/, "").replace(/[^0-9.].*$/, "") || "0.0.0";
  // The ConPTY a Windows release carries for Windows before 11 24H2
  // (internal/conptypair): Microsoft's, fetched and checked against pinned
  // hashes, embedded with the conptypair tag.
  go(["run", "./build/conpty"]);
  go([
    "run",
    "github.com/tc-hib/go-winres@v0.3.3",
    "make",
    "--in",
    "build/windows/winres.json",
    "--arch",
    "amd64,arm64",
    "--out",
    "rsrc",
    "--file-version",
    fileVersion,
    "--product-version",
    fileVersion,
  ]);
  // agentferry.com, the console launcher a terminal runs, is an exe too: the
  // same icon resources go beside its own package (go build picks up a .syso
  // in the package's folder only).
  go([
    "run",
    "github.com/tc-hib/go-winres@v0.3.3",
    "make",
    "--in",
    "build/windows/winres.json",
    "--arch",
    "amd64,arm64",
    "--out",
    "internal/update/launcher/rsrc",
    "--file-version",
    fileVersion,
    "--product-version",
    fileVersion,
  ]);
  assetsPack();
  try {
    for (const arch of ["amd64", "arm64"]) {
      console.log(`  windows/${arch}`);
      go(
        ["build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", `internal/update/launcher-${arch}.com`, "./internal/update/launcher"],
        { GOOS: "windows", GOARCH: arch, CGO_ENABLED: "0" },
      );
      go(
        [
          "build",
          "-tags",
          "production,comlauncher,packedassets,conptypair,grpcnotrace",
          "-trimpath",
          "-ldflags",
          `${APP_LDFLAGS} -H windowsgui`,
          "-o",
          path.join(releaseDir, `agentferry-windows-${arch}.exe`),
          ".",
        ],
        { GOOS: "windows", GOARCH: arch, CGO_ENABLED: "0" },
      );
    }
  } finally {
    for (const name of [
      "rsrc_windows_amd64.syso",
      "rsrc_windows_arm64.syso",
      "internal/update/launcher/rsrc_windows_amd64.syso",
      "internal/update/launcher/rsrc_windows_arm64.syso",
      "internal/update/launcher-amd64.com",
      "internal/update/launcher-arm64.com",
    ]) {
      rmSync(path.join(engineDir, name), { force: true });
    }
  }
}

// macOS 26 draws the app icon from Assets.car, which Xcode's actool compiles
// from AppIcon.icon. The .car kept in the tree lets a build made elsewhere
// produce a bundle, but it goes stale whenever the mark changes, so compile it
// on every macOS package build; otherwise macOS 26 keeps showing the icon
// from the previous build.
function compileAssetsCar() {
  const icons = path.join(engineDir, "build", "darwin");
  const staging = path.join(icons, "actool");
  rmSync(staging, { recursive: true, force: true });
  mkdirSync(staging, { recursive: true });
  run("xcrun", [
    "actool",
    path.join(icons, "AppIcon.icon"),
    "--compile", staging,
    "--platform", "macosx",
    "--minimum-deployment-target", "11.0",
    "--app-icon", "AppIcon",
    "--output-partial-info-plist", path.join(staging, "partial.plist"),
  ]);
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

function buildMacOS() {
  assetsPack();
  compileAssetsCar();
  const arch = process.arch === "arm64" ? "arm64" : "amd64";
  const app = path.join(releaseDir, "AgentFerry.app");
  const macOSDir = path.join(app, "Contents", "MacOS");
  const resources = path.join(app, "Contents", "Resources");
  rmSync(app, { recursive: true, force: true });
  mkdirSync(macOSDir, { recursive: true });
  mkdirSync(resources, { recursive: true });
  go(
    ["build", "-tags", `production,packedassets,grpcnotrace`, "-trimpath", "-ldflags", APP_LDFLAGS, "-o", path.join(macOSDir, "agentferry"), "."],
    { GOOS: "darwin", GOARCH: arch, CGO_ENABLED: "1" },
  );
  cpSync(path.join(engineDir, "build", "darwin", "agentferry.icns"), path.join(resources, "agentferry.icns"));
  cpSync(path.join(engineDir, "build", "darwin", "Assets.car"), path.join(resources, "Assets.car"));
  cpSync(path.join(engineDir, "THIRD_PARTY_NOTICES"), path.join(resources, "THIRD_PARTY_NOTICES"));
  const plist = readFileSync(path.join(engineDir, "build", "darwin", "Info.plist"), "utf8").replaceAll("@VERSION@", version);
  writeFileSync(path.join(app, "Contents", "Info.plist"), plist);
  // --norsrc: macOS 26's signing leaves com.apple.provenance xattrs that
  // ditto would carry as ._ AppleDouble entries a delta Tree rejects
  run("ditto", ["-c", "-k", "--norsrc", "--keepParent", app, path.join(releaseDir, `agentferry-macos-${arch}.zip`)]);
  rmSync(app, { recursive: true, force: true });
}

function buildLinux() {
  assetsPack();
  const arch = process.arch === "arm64" ? "arm64" : "amd64";
  const binary = path.join(releaseDir, `agentferry-linux-${arch}`);
  go(
    ["build", "-tags", "production,gtk3,packedassets,grpcnotrace", "-trimpath", "-ldflags", APP_LDFLAGS, "-o", binary, "."],
    { GOOS: "linux", GOARCH: arch, CGO_ENABLED: "1" },
  );
  // An ELF binary has nowhere to carry an icon; the desktop entry names one,
  // and the 256px icon ships beside it, so a menu or file manager shows the
  // app's mark instead of a generic executable.
  cpSync(path.join(engineDir, "build", "linux", "agentferry.desktop"), path.join(releaseDir, "agentferry.desktop"));
  cpSync(path.join(engineDir, "internal", "gui", "icon-256.png"), path.join(releaseDir, "agentferry.png"));
  try {
    run("tar", ["-czf", `${binary}.tar.gz`, "-C", releaseDir, path.basename(binary), "agentferry.desktop", "agentferry.png"], {});
  } finally {
    rmSync(path.join(releaseDir, "agentferry.desktop"), { force: true });
    rmSync(path.join(releaseDir, "agentferry.png"), { force: true });
  }
}

mkdirSync(releaseDir, { recursive: true });
try {
  if (kind === "windows") buildWindows();
  else if (kind === "macos") buildMacOS();
  else buildLinux();
} finally {
  rmSync(path.join(engineDir, "internal", "gui", "assets.zip"), { force: true });
  rmSync(path.join(engineDir, "internal", "gateway", "chatpage", "chat-demo.packed.zip"), { force: true });
  rmSync(path.join(engineDir, "rsrc_windows_amd64.syso"), { force: true });
  rmSync(path.join(engineDir, "rsrc_windows_arm64.syso"), { force: true });
  rmSync(path.join(engineDir, "internal", "update", "launcher", "rsrc_windows_amd64.syso"), { force: true });
  rmSync(path.join(engineDir, "internal", "update", "launcher", "rsrc_windows_arm64.syso"), { force: true });
  rmSync(path.join(engineDir, "internal", "update", "launcher-amd64.com"), { force: true });
  rmSync(path.join(engineDir, "internal", "update", "launcher-arm64.com"), { force: true });
  if (kind === "windows") {
    rmSync(path.join(engineDir, "internal", "conptypair", "amd64"), { recursive: true, force: true });
    rmSync(path.join(engineDir, "internal", "conptypair", "arm64"), { recursive: true, force: true });
  }
}

console.log(`released ${kind} ${version}: ${releaseDir}`);
