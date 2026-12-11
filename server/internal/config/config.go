// Package config reads the server's settings from its environment, with the
// defaults a compose file and a single binary both want.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// Config is one server's settings.
type Config struct {
	Addr string // where the API listens, host:port
	// DatabaseURL is Postgres, with pgvector. The compose file points it at
	// the postgres service.
	DatabaseURL string
	// DataDir holds what is not in the database yet (open-source checkouts,
	// knowledge documents); it is mounted from the compose file's folder.
	DataDir string
	// Registration says whether anyone may make a new account over the API.
	// It is off by default: a server on the open internet adds its people
	// through an administrator (AGENTFERRY_ADMIN_USER on the first start, or
	// /v2/admin afterwards). Set AGENTFERRY_REGISTRATION=on to open it.
	Registration bool
	// MaxPush is the largest push body taken, in bytes.
	MaxPush int64
	// TLS certificate and key, when the server itself terminates TLS. Behind
	// a reverse proxy both are empty.
	TLSCert, TLSKey string
	// AdminUser and AdminPassword name the server's first administrator,
	// made on the first start only. Once an administrator exists they have no
	// effect, so they can stay in .env without being a back door.
	AdminUser, AdminPassword string
	// Version and MinClient are what /v2/info reports and the client floor
	// the server holds writes to; main sets them from the build.
	Version   string
	MinClient string
	// Embedding is the OpenAI-compatible endpoint that embeds knowledge
	// chunks and queries. Empty URL means none: the knowledge base still
	// stores and searches by words.
	Embedding Embedding
	// LLM is the OpenAI-compatible chat endpoint that writes a knowledge or
	// skill document from chosen conversations, only when the user asks.
	// Empty URL or model means none; extraction then answers 503.
	LLM Embedding
}

// Embedding is one OpenAI-compatible endpoint's settings. For embeddings the
// model must return 1536 dimensions (text-embedding-3-small and several local
// models do).
type Embedding struct {
	URL, Model, Key string
}

// Read is the environment as a Config.
func Read() (Config, error) {
	c := Config{
		Addr:          env("AGENTFERRY_SERVER_ADDR", "127.0.0.1:17640"),
		DatabaseURL:   env("AGENTFERRY_DATABASE_URL", "postgres://agentferry:agentferry@127.0.0.1:5432/agentferry?sslmode=disable"),
		DataDir:       env("AGENTFERRY_DATA_DIR", "./data"),
		Registration:  registrationOf(env("AGENTFERRY_REGISTRATION", "off")),
		MaxPush:       64 << 20,
		TLSCert:       env("AGENTFERRY_TLS_CERT", ""),
		TLSKey:        env("AGENTFERRY_TLS_KEY", ""),
		AdminUser:     env("AGENTFERRY_ADMIN_USER", ""),
		AdminPassword: env("AGENTFERRY_ADMIN_PASSWORD", ""),
		Version:       env("AGENTFERRY_VERSION", "dev"),
		MinClient:     env("AGENTFERRY_MIN_CLIENT", "0.1.0"),
		Embedding: Embedding{
			URL:   env("AGENTFERRY_EMBEDDING_URL", ""),
			Model: env("AGENTFERRY_EMBEDDING_MODEL", "text-embedding-3-small"),
			Key:   env("AGENTFERRY_EMBEDDING_KEY", ""),
		},
		LLM: Embedding{
			URL:   env("AGENTFERRY_LLM_URL", ""),
			Model: env("AGENTFERRY_LLM_MODEL", ""),
			Key:   env("AGENTFERRY_LLM_KEY", ""),
		},
	}
	if s := env("AGENTFERRY_MAX_PUSH", ""); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 1<<20 {
			return c, fmt.Errorf("AGENTFERRY_MAX_PUSH: a number of bytes, at least 1048576, not %q", s)
		}
		c.MaxPush = n
	}
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		return c, fmt.Errorf("AGENTFERRY_SERVER_ADDR: %w", err)
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return c, fmt.Errorf("AGENTFERRY_TLS_CERT and AGENTFERRY_TLS_KEY go together")
	}
	if (c.AdminUser == "") != (c.AdminPassword == "") {
		return c, fmt.Errorf("AGENTFERRY_ADMIN_USER and AGENTFERRY_ADMIN_PASSWORD go together")
	}
	if c.AdminUser != "" && len(c.AdminPassword) < 8 {
		return c, fmt.Errorf("AGENTFERRY_ADMIN_PASSWORD: at least 8 characters")
	}
	return c, nil
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// registrationOf reads AGENTFERRY_REGISTRATION: on, 1 or true open it;
// anything else (off, unset) closes it.
func registrationOf(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "1", "true", "yes":
		return true
	}
	return false
}
