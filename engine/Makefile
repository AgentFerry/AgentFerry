# The recipes (clean's rm -rf too) name paths relative to the working
# folder, so they run only in agentferry's own, known by its go.mod: run from
# another one (make -f path/to/Makefile) they would act there. make -C
# works. go.mod is read relative to the working folder, so a path with
# spaces (or a symlinked Makefile) changes nothing.
ifneq ($(shell sed -n 's/^module //p' go.mod 2>/dev/null),github.com/agentferry/agentferry/engine)
  $(error run make in agentferry's folder (make -C path/to/agentferry), not in $(CURDIR))
endif

# A tag may hold $, ( or `, which the shell lines below would run: the
# version keeps only what a version is spelled with.
VERSION ?= $(or $(shell git describe --tags --always --dirty 2>/dev/null | tr -cd 'A-Za-z0-9._+-'),dev)
LDFLAGS  = -s -w -X main.version=$(VERSION)
TAGS     = production
# Tags every build of the binary takes. grpcnotrace: sigstore's Rekor v2
# client links gRPC, whose request tracing (golang.org/x/net/trace) renders
# its /debug pages with html/template. A reachable template Execute calls
# reflect's MethodByName with a name the linker can't know, so it keeps
# every exported method of every type it can reach. Without it (and with
# protobuf v1.36.12) the CLI is about 7.7MB smaller; the GUI's Wails
# bindings still reach such a call. agentferry never runs gRPC, and nothing
# serves the /debug pages the tracing registers (lean_test.go).
LEAN     = grpcnotrace
TARGETS  = darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64 android/arm64

# The GUI links the platform webview through cgo, so it is built natively.
# `nogui` builds the terminal-only agentferry, which cross-compiles anywhere.
# macOS 12 is the oldest Go (1.25 and later) runs on; Info.plist says so too.
ifeq ($(shell uname -s),Darwin)
  export CGO_CFLAGS  = -mmacosx-version-min=12.0
  export CGO_LDFLAGS = -mmacosx-version-min=12.0
endif
# On Linux, GTK 3 and WebKitGTK 4.1: older distributions have them, where
# Wails' default GTK 4 and WebKitGTK 6 would leave them out.
ifeq ($(shell uname -s),Linux)
  TAGS += gtk3
endif
# Termux uses Android's libc and has no desktop webview. Keep the web UI
# and terminal commands, without linking GTK or Wails.
ifeq ($(shell go env GOOS),android)
  TAGS = nogui
  LDFLAGS += $(ANDROIDLD)
endif

.PHONY: assets-pack conpty-pair build-release build winres winres-all cli install test test-ui app icons release release-cli release-windows release-linux clean dev dev-once

# A release build embeds the UI's files as one zip instead of the tree
# (internal/gui/assets_packed.go): a Windows or Linux download is the raw
# binary, and the scripts, styles and svgs are a quarter of their size packed.
# The zip is not kept in git; every release target makes it first. The JSON
# snapshots a packedassets file embeds as <name>.gz are gzipped beside
# their tree's copy (build/datapack, ~0.9MB). The chat page's zip goes in
# with its text as Zstandard and without the fonts no browser loads beside
# their woff2 (build/chatpack, ~0.6MB).
assets-pack:
	@go run ./build/assetpack internal/gui/assets internal/gui/assets.zip
	@go run ./build/datapack
	@go run ./build/chatpack internal/gateway/chatpage/chat-demo-v0.1.1.zip internal/gateway/chatpage/chat-demo.packed.zip

# The small program a plugin starts tui-helper and mcp-helper as
# (internal/helperexe, AGENTFERRY_HELPER_EXE): the two helpers alone, without
# the app's inits. Built for the system the release is for, just before
# it, and embedded with -tags packedhelper beside its SHA-256.
# -buildvcs=false: the same source at two commits is the same bytes, so
# an update that didn't change the helpers reuses the copy written before.
HELPER = CGO_ENABLED=0 go build $$F -trimpath -buildvcs=false -ldflags="-s -w" -o internal/helperexe/helper.bin ./internal/helperexe/cmd && \
	{ sha256sum internal/helperexe/helper.bin 2>/dev/null || shasum -a 256 internal/helperexe/helper.bin; } | cut -c1-64 > internal/helperexe/helper.sum

# The ConPTY a Windows release carries for Windows before 11 24H2
# (internal/conptypair, #5205): Microsoft's, from nuget.org, checked against its pinned hashes and
# embedded with -tags conptypair.
conpty-pair:
	@go run ./build/conpty

# Every build but the test runs takes Go's runtime with the macOS page
# release of build/darwin/footprint-overlay.sh: with Go's own, heap Go
# gave back stayed in Activity Monitor's Memory on macOS 27. It replaces
# a darwin-only file, so other systems' builds are the same with it.
# overlay-go.sh: the go that takes the overlay, when go.mod's version was
# fetched into the module cache.
OVERLAY = P=$$(sh build/darwin/overlay-go.sh .overlay) || exit 1; export PATH="$$P$$PATH"; [ -z "$$P" ] || unset GOROOT; F=$$(sh build/darwin/footprint-overlay.sh .overlay) || exit 1;

# Windows links its icon, version and DPI-aware manifest into the exe from
# build/windows (docs/BUILD-WINDOWS.md): without it a go build has the
# generic Go icon. The resource file go-winres writes is removed after the
# build; the release targets do the same with their own file version.
# go-winres runs on any host, so a Windows exe cross-built on Linux or macOS
# gets the icon too: winres-all writes both arches the CLI release builds.
WINVER = $(shell echo $(VERSION) | sed -E 's/^v//; s/[^0-9.].*//')
winres:
	@go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json \
		--arch $(shell go env GOARCH) --out rsrc \
		--file-version "$(or $(WINVER),0.0.0)" --product-version "$(or $(WINVER),0.0.0)"

winres-all:
	@go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json \
		--arch amd64,arm64 --out rsrc \
		--file-version "$(or $(WINVER),0.0.0)" --product-version "$(or $(WINVER),0.0.0)"

ifeq ($(shell go env GOOS),windows)
build: winres
build-release: winres
cli: winres
endif

# The desktop app's release builds link the copies of Wails and go-toast
# build/leandeps.sh makes, through its -modfile ($$M): each leaves out a
# call of reflect that kept every exported method in the app (~9MB on
# Windows and macOS, TestNothingKeepsEveryMethod).
LEANDEPS = M=$$(sh build/leandeps.sh .leandeps) || exit 1;
build:
	$(OVERLAY) go build $$F -tags "$(TAGS) $(LEAN)" -trimpath -ldflags="$(LDFLAGS)" -o agentferry .
	@rm -f rsrc_windows_*.syso

cli:
	$(OVERLAY) CGO_ENABLED=0 go build $$F -tags "nogui $(LEAN)" -trimpath -ldflags="$(LDFLAGS)" -o agentferry .

build-release: assets-pack
	$(OVERLAY) $(LEANDEPS) $(HELPER) && go build $$M $$F -tags "$(TAGS) packedassets packedhelper $(LEAN)" -trimpath -ldflags="$(LDFLAGS)" -o agentferry .

install:
	go install -tags "$(TAGS) $(LEAN)" -trimpath -ldflags="$(LDFLAGS)" .

test:
	go vet -tags "$(TAGS)" ./... && go test -tags "$(TAGS)" ./...

# The browser regressions under internal/gui/tests: the real pages in
# Playwright's Chromium and WebKit; see internal/gui/tests/README.md.
UI_TESTS = $(wildcard internal/gui/tests/*.test.cjs)
# Files are independent and run in parallel; 1 diagnoses a flaky one.
UI_TEST_CONCURRENCY ?= 2
# A test that never ends fails after this, and its file's process exits
# with it, browsers and all: one hung file once held a machine's suite
# lock for 8h (#8534). The longest test seen in a whole suite under load
# took ~10 minutes; a test's own timeout option still wins.
UI_TEST_TIMEOUT ?= 1800000

test-ui:
	@test -n "$(UI_TESTS)" || { echo "no GUI tests found under internal/gui/tests" >&2; exit 1; }
	node --test --test-concurrency=$(UI_TEST_CONCURRENCY) --test-timeout=$(UI_TEST_TIMEOUT) --test-force-exit $(UI_TESTS)

# macOS 26 draws the app icon from Assets.car, compiled by Xcode's actool
# from AppIcon.icon. Compile it before bundling so a changed mark never ships
# as the stale .car kept in the tree.
assets-car:
	@rm -rf build/darwin/actool && mkdir -p build/darwin/actool
	@xcrun actool build/darwin/AppIcon.icon --compile build/darwin/actool --platform macosx \
		--minimum-deployment-target 11.0 --app-icon AppIcon --output-partial-info-plist build/darwin/actool/partial.plist >/dev/null
	@mv build/darwin/actool/Assets.car build/darwin/Assets.car && rm -rf build/darwin/actool

# macOS bundle: menu bar app with no Dock icon (LSUIElement). With
# SKYDIVE_APP=1 it has Skydive's engine in it as an app of its own, which a
# signed agentferry then starts in place of itself (skydive.OwnApp). Sign that
# one first, with build/darwin/skydive/skydive.entitlements.
SKYDIVE  = "agentferry.app/Contents/Helpers/agentferry Skydive.app"
app: build-release
	@$(MAKE) --no-print-directory assets-car
	@rm -rf agentferry.app
	@mkdir -p agentferry.app/Contents/MacOS agentferry.app/Contents/Resources
	@cp agentferry agentferry.app/Contents/MacOS/agentferry
	@cp build/darwin/agentferry.icns agentferry.app/Contents/Resources/agentferry.icns
	@cp build/darwin/Assets.car agentferry.app/Contents/Resources/Assets.car
	@cp THIRD_PARTY_NOTICES agentferry.app/Contents/Resources/THIRD_PARTY_NOTICES
	@sed 's/@VERSION@/$(VERSION)/' build/darwin/Info.plist > agentferry.app/Contents/Info.plist
ifdef SKYDIVE_APP
	@mkdir -p $(SKYDIVE)/Contents/MacOS $(SKYDIVE)/Contents/Resources
	$(OVERLAY) go build $$F -trimpath -ldflags="-s -w" -o $(SKYDIVE)/Contents/MacOS/agentferry-skydive ./internal/skydive/app
	@cp build/darwin/agentferry.icns $(SKYDIVE)/Contents/Resources/agentferry.icns
	@sed 's/@VERSION@/$(VERSION)/' build/darwin/skydive/Info.plist > $(SKYDIVE)/Contents/Info.plist
endif
	@echo "  agentferry.app"

icons:
	@go run build/icon/gen.go tray internal/gui/tray.png
	@go run build/icon/gen.go tray-flap internal/gui/trayflap
	@go run build/icon/gen.go tray-linux internal/gui/traylinux
	@# Windows draws an app's icon to the edges of its square: the exe's
	@# icon group (build/windows/winres.json) and the tray's .ico
	@for s in 16 20 24 32 40 48 64 128 256; do \
		go run build/icon/gen.go win $$s build/windows/icon-$$s.png; \
	done
	@go run build/icon/gen.go win-ico internal/gui/icon-windows.ico
	@go run build/icon/gen.go app 1024 internal/gui/icon-1024.png
	@go run build/icon/gen.go app 256 internal/gui/icon-256.png
	@go run build/icon/gen.go tray-loop internal/gui/trayloop
	@go run build/icon/gen.go icns build/darwin/agentferry.icns
	@# the browser's icons: a black mark on a near-white ground, so webappmark.go
	@# can draw it in the reader's accent
	@go run build/icon/gen.go web 512 internal/gui/assets/icons/icon-512.png
	@go run build/icon/gen.go web-square 180 internal/gui/assets/icons/apple-touch-icon.png
	@go run build/icon/gen.go win 16 internal/browserext/ext/icon-16.png
	@go run build/icon/gen.go win 32 internal/browserext/ext/icon-32.png
	@go run build/icon/gen.go win 48 internal/browserext/ext/icon-48.png
	@go run build/icon/gen.go win 128 internal/browserext/ext/icon-128.png
	@go run build/icon/gen.go glyph 512 internal/desktopiso/agentferry.png
	@# macOS 26 draws the Dock icon from AppIcon.icon (Xcode 26's actool) in every icon
	@# style: light, dark, and clear or tinted, where the mark's luminance takes the tint;
	@# the compiled Assets.car is kept in the tree for builds made without Xcode.
	@go run build/icon/gen.go glyph 1024 build/darwin/AppIcon.icon/Assets/agentferry.png
	@$(MAKE) --no-print-directory assets-car

release: clean build-release
	@mkdir -p dist
	@cp agentferry dist/agentferry-$(shell go env GOOS)-$(shell go env GOARCH)
	@if [ "$(shell go env GOOS)" = linux ]; then \
		cp build/linux/agentferry.desktop dist/agentferry.desktop; \
		cp internal/gui/icon-256.png dist/agentferry.png; \
	fi
	@$(MAKE) --no-print-directory release-cli

release-cli: assets-pack conpty-pair winres-all
	@mkdir -p dist
	@$(OVERLAY) for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; ext=""; [ $$os = windows ] && ext=.exe; \
		echo "  $$os/$$arch (cli)"; \
		ld=""; [ $$os = android ] && ld="$(ANDROIDLD)"; \
		ht=""; if [ $$os = darwin ] || [ $$os = linux ]; then GOOS=$$os GOARCH=$$arch $(HELPER) || exit 1; ht=packedhelper; fi; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build $$F -tags "nogui packedassets conptypair $$ht $(LEAN)" -trimpath -ldflags="$(LDFLAGS) $$ld" -o dist/agentferry-cli-$$os-$$arch$$ext . || exit 1; \
	done
	@rm -f rsrc_windows_*.syso

# The desktop app for Windows: the system WebView2 needs no cgo, so both
# arches cross-compile. Linked as a GUI program (no console window), with
# the icon, version and a DPI-aware manifest from build/windows. It carries
# agentferry.com, the console program a terminal runs for `agentferry` and waits
# for, which it writes beside itself (internal/update/com.go, #3737).
# The launcher is built without the commit stamped in (-buildvcs=false):
# agentferry.com is written again whenever its bytes differ, and with the
# commit in them every release wrote a new one though the launcher was the
# same (TestLauncherSameAtEveryCommit).
release-windows: assets-pack conpty-pair
	@mkdir -p dist
	@go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json --arch amd64,arm64 --out rsrc \
		--file-version "$(or $(WINVER),0.0.0)" --product-version "$(or $(WINVER),0.0.0)"
	@go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json --arch amd64,arm64 --out internal/update/launcher/rsrc \
		--file-version "$(or $(WINVER),0.0.0)" --product-version "$(or $(WINVER),0.0.0)"
	@$(LEANDEPS) for arch in amd64 arm64; do \
		echo "  windows/$$arch (app)"; \
		CGO_ENABLED=0 GOOS=windows GOARCH=$$arch go build -trimpath -buildvcs=false -ldflags="-s -w" -o internal/update/launcher-$$arch.com ./internal/update/launcher || exit 1; \
		CGO_ENABLED=0 GOOS=windows GOARCH=$$arch go build $$M -tags production,comlauncher,packedassets,conptypair,$(LEAN) -trimpath -ldflags="$(LDFLAGS) -H windowsgui" -o dist/agentferry-windows-$$arch.exe . || exit 1; \
	done; rm -f rsrc_windows_*.syso internal/update/launcher/rsrc_windows_*.syso internal/update/launcher-*.com

# The desktop app for Linux links GTK 3 and WebKitGTK 4.1 through cgo, so it
# is built natively, one arch per machine. An ELF binary has nowhere to carry
# an icon, so the release ships build/linux's desktop entry and the 256px
# icon beside it; a desktop that installs both shows them in menus and files.
release-linux: assets-pack
	@mkdir -p dist
	@echo "  linux/$(shell go env GOARCH) (app)"
	@$(LEANDEPS) $(HELPER) && go build $$M -tags "$(TAGS) packedassets packedhelper $(LEAN)" -trimpath -ldflags="$(LDFLAGS)" -o dist/agentferry-linux-$(shell go env GOARCH) .
	@cp build/linux/agentferry.desktop dist/agentferry.desktop
	@cp internal/gui/icon-256.png dist/agentferry.png

clean:
	rm -rf agentferry agentferry.exe agentferry.app dist .overlay .leandeps internal/gui/assets.zip internal/*/*.json.gz rsrc_windows_*.syso internal/update/launcher-*.com internal/conptypair/amd64 internal/conptypair/arm64 internal/helperexe/helper.bin internal/helperexe/helper.sum
	rm -rf agentferry agentferry.exe agentferry.app dist .overlay .leandeps internal/gui/assets.zip internal/*/*.json.gz internal/gateway/chatpage/chat-demo.packed.zip rsrc_windows_*.syso internal/update/launcher/rsrc_windows_*.syso internal/update/launcher-*.com internal/conptypair/amd64 internal/conptypair/arm64 internal/helperexe/helper.bin internal/helperexe/helper.sum

# Development: the UI is served from internal/gui/assets and the window
# reloads itself when a file there is saved. With fswatch installed, the
# windows stay up and a Go change rebuilds and restarts only the backend
# behind them (build/dev.sh); without it, dev-once runs the app as one
# process. Uses its own ports so a running agentferry keeps serving the agents.
DEV_ADDR ?= 127.0.0.1:3426
DEV_UI ?= 127.0.0.1:3427
DEV_BACKEND ?= 127.0.0.1:3428
DEV_CONTROL ?= 127.0.0.1:3429
dev:
	@if command -v fswatch >/dev/null; then \
	  AGENTFERRY_ADDR=$(DEV_ADDR) AGENTFERRY_DEV_UI=$(DEV_UI) AGENTFERRY_DEV_BACKEND=$(DEV_BACKEND) AGENTFERRY_DEV_CONTROL=$(DEV_CONTROL) build/dev.sh; \
	else $(MAKE) --no-print-directory dev-once; fi

dev-once:
	@go build -tags dev -o agentferry-dev . && echo "  agentferry-dev · UI from internal/gui/assets, reload on save · gateway $(DEV_ADDR)"
	@AGENTFERRY_ADDR=$(DEV_ADDR) AGENTFERRY_DEV_UI=$(DEV_UI) ./agentferry-dev app
