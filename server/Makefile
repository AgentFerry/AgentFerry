# The AgentFerry server, one binary over Postgres. Docker (Dockerfile beside
# this file) is the usual way to run it; these recipes build it directly.
# Windows links its icon, version and manifest into the exe (build/windows),
# as the engine does: without them a go build shows the generic Go icon.
VERSION ?= $(or $(shell git describe --tags --always --dirty 2>/dev/null | tr -cd 'A-Za-z0-9._+-'),dev)
LDFLAGS  = -s -w -X main.version=$(VERSION)
WINVER   = $(shell echo $(VERSION) | sed -E 's/^v//; s/[^0-9.].*//')
BIN      = agentferry-server
ifeq ($(shell go env GOOS),windows)
BIN      = agentferry-server.exe
build: winres
endif

.PHONY: build build-windows winres clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BIN) ./cmd/agentferry-server
	@rm -f cmd/agentferry-server/rsrc_windows_*.syso

winres:
	@go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json \
		--arch $(shell go env GOARCH) --out cmd/agentferry-server/rsrc \
		--file-version "$(or $(WINVER),0.0.0)" --product-version "$(or $(WINVER),0.0.0)"

# Cross-builds a Windows exe on any host; the icon resources are written for
# the target arch beside the main package (go build reads .syso files from the
# package's own folder) and removed afterwards.
build-windows: winres
	CGO_ENABLED=0 GOOS=windows GOARCH=$(shell go env GOARCH) go build -trimpath -ldflags="$(LDFLAGS)" -o agentferry-server.exe ./cmd/agentferry-server
	@rm -f cmd/agentferry-server/rsrc_windows_*.syso

clean:
	rm -f agentferry-server agentferry-server.exe cmd/agentferry-server/rsrc_windows_*.syso
