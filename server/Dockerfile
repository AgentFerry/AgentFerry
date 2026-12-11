# The server: one binary over Postgres with pgvector. The compose file beside
# this Dockerfile runs it with its database; the volumes it persists live in
# ./data.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/agentferry-server ./cmd/agentferry-server

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 -h /data agentferry
COPY --from=build /out/agentferry-server /usr/local/bin/agentferry-server
USER agentferry
EXPOSE 17640
VOLUME ["/data"]
ENTRYPOINT ["agentferry-server"]
