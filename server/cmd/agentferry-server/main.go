// agentferry-server is the server a set of agentferry computers share: one
// account they sign in to, each computer a device, the projects and sessions
// each pushes, what the user shares from one device to another, and the
// library the server keeps and hands out. Its database is Postgres with
// pgvector, so the knowledge base's chunks and vectors live beside the rest.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/agentferry/agentferry/server/internal/api"
	"github.com/agentferry/agentferry/server/internal/config"
	"github.com/agentferry/agentferry/server/internal/embed"
	"github.com/agentferry/agentferry/server/internal/llm"
	"github.com/agentferry/agentferry/server/internal/password"
	"github.com/agentferry/agentferry/server/internal/store"
	"github.com/agentferry/agentferry/server/internal/webui"
)

// version is set at build time: -ldflags "-X main.version=…", so a client can
// see which server it is talking to.
var version = "dev"

func main() {
	log.SetFlags(log.LstdFlags)
	migrateOnly := flag.Bool("migrate-only", false,
		"apply the database migrations, make the first administrator if asked, and exit")
	flag.Parse()
	cfg, err := config.Read()
	if err != nil {
		log.Fatalf("agentferry-server: %v", err)
	}
	if cfg.Version != "" && cfg.Version != "dev" {
		version = cfg.Version
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pg, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("agentferry-server: database: %v", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		log.Fatalf("agentferry-server: database schema: %v", err)
	}
	if cfg.AdminUser != "" {
		hash, err := password.Hash(cfg.AdminPassword)
		if err != nil {
			log.Fatalf("agentferry-server: admin password: %v", err)
		}
		made, err := pg.EnsureAdmin(ctx, cfg.AdminUser, "", hash)
		if err != nil {
			log.Fatalf("agentferry-server: admin account: %v", err)
		}
		if made {
			log.Printf("agentferry-server: administrator %q made from AGENTFERRY_ADMIN_*; "+
				"they have no effect from now on and can be removed from .env", cfg.AdminUser)
		}
	}
	if *migrateOnly {
		log.Printf("agentferry-server: migrations applied, exiting (migrate-only)")
		return
	}

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: (&api.Server{
			Store:        pg,
			Registration: cfg.Registration,
			MaxPush:      cfg.MaxPush,
			Version:      version,
			MinClient:    cfg.MinClient,
			Embedder:     embed.New(cfg.Embedding.URL, cfg.Embedding.Model, cfg.Embedding.Key),
			Model:        llm.New(cfg.LLM.URL, cfg.LLM.Model, cfg.LLM.Key),
			DataDir:      cfg.DataDir,
			UI:           webui.Handler(),
		}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()

	scheme := "http"
	if cfg.TLSCert != "" {
		scheme = "https"
	}
	log.Printf("agentferry-server on %s://%s · data %s · new accounts %s", scheme, cfg.Addr, cfg.DataDir, onoff(cfg.Registration))
	if cfg.TLSCert != "" {
		err = srv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
	} else {
		err = srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("agentferry-server: %v", err)
	}
}

func onoff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
