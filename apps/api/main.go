// Command conduit-api is the Conduit backend: it serves both the dashboard
// JSON API and the public multi-tenant MCP endpoint from a single process.
//
// Subcommands:
//
//	conduit-api            run the server (default)
//	conduit-api gen-key    print a fresh AES-256 master key and exit
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/conduithq/conduit/internal/config"
	"github.com/conduithq/conduit/internal/connector"
	"github.com/conduithq/conduit/internal/mcp"
	"github.com/conduithq/conduit/internal/openapi"
	"github.com/conduithq/conduit/internal/secrets"
	"github.com/conduithq/conduit/internal/server"
	"github.com/conduithq/conduit/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "gen-key" {
		key, err := secrets.GenerateKey()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Println(key)
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	cipher, err := secrets.NewCipherFromString(cfg.MasterKey)
	if err != nil {
		return fmt.Errorf("master key: %w", err)
	}

	// Bounded startup window for connecting + migrating.
	startupCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	st, err := store.New(startupCtx, cfg.DatabaseURL, cipher)
	if err != nil {
		return err
	}
	defer st.Close()

	if err := store.Migrate(startupCtx, st.Pool()); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	slog.Info("database ready, migrations applied")

	// Wire the source-parser registry. Adding GraphQL/gRPC/SOAP support later
	// is a matter of registering another connector.Parser here.
	parsers := connector.NewRegistry()
	parsers.Register(openapi.New())

	executor := mcp.NewExecutor(cfg.UpstreamTimeout)
	runtime := mcp.NewRuntime(st, executor)

	srv := server.New(cfg, st, runtime, executor, parsers)

	// Graceful shutdown on SIGINT/SIGTERM.
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		slog.Info("shutdown signal received")
		os.Exit(0)
	}()

	slog.Info("conduit api listening",
		"addr", cfg.HTTPAddr,
		"public_base_url", cfg.PublicBaseURL,
		"env", cfg.Env)
	return srv.Run()
}
