# AgentFerry on a NAS, a home server or any Docker host. This is the same
# program as the desktop app, built headless (`nogui`): the web UI and the
# model gateway, no window. It is the image the engine's own Dockerfile
# builds, with the paths rooted at this repository.
FROM golang:1.26-alpine AS build

WORKDIR /src

COPY engine/go.mod engine/go.sum ./
COPY engine/third_party ./third_party
RUN go mod download

COPY engine ./

ARG VERSION=dev
# grpcnotrace: as LEAN in the engine's Makefile.
RUN CGO_ENABLED=0 go build -tags nogui,grpcnotrace -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/agentferry . \
    && mkdir -p /config/home /config/cache /config/data /config/state

# The runtimes the Library's MCP servers start with: npx (most of them),
# node and npm, and uvx. Node is the official build, taken from the image
# of the same Debian release as the one below; uv's static binaries
# download the Python a uvx server needs into the volume the first time.
FROM node:24.22.3-trixie-slim AS node
FROM ghcr.io/astral-sh/uv:0.13.7 AS uv

# Debian, not distroless: a subscription's CLI is installed with its
# vendor's `curl … | bash`, and the CLI it installs is a glibc binary that
# needs a full system's loader and libraries. Debian 13, not 12: an npm
# package's own binary built on a newer system needs glibc 2.38 or later.
FROM debian:13-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 65532 nonroot \
    && useradd -u 65532 -g nonroot -d /config/home -s /bin/bash nonroot

COPY --link --from=node /usr/local/bin/node /usr/local/bin/node
COPY --link --from=node /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/npm
COPY --link --from=uv /uv /uvx /usr/local/bin/
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
    && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx \
    && printf '#!/bin/sh\nexec uv run --no-project --quiet python "$@"\n' > /usr/local/bin/python3 \
    && chmod 755 /usr/local/bin/python3 \
    && ln -s python3 /usr/local/bin/python

COPY --link --from=build /out/agentferry /agentferry
# agentferry on PATH, so `agentferry accounts add …` works in a terminal
RUN ln -s /agentferry /usr/local/bin/agentferry
USER nonroot
COPY --link --from=build --chown=65532:65532 /config /config

# Everything agentferry and the sign-ins it manages write goes into the volume.
ENV HOME=/config/home \
    XDG_CONFIG_HOME=/config \
    XDG_CACHE_HOME=/config/cache \
    XDG_DATA_HOME=/config/data \
    XDG_STATE_HOME=/config/state \
    NPM_CONFIG_UPDATE_NOTIFIER=false \
    UV_PYTHON_PREFERENCE=only-managed \
    UV_PYTHON=3.14 \
    AGENTFERRY_ADDR=0.0.0.0:17625

VOLUME /config

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/agentferry", "healthcheck"]

EXPOSE 17625 17630

ENTRYPOINT ["/agentferry"]
CMD ["serve"]
