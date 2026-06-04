// Command mcploom-api is the MCPLoom backend: it serves both the dashboard
// JSON API and the public multi-tenant MCP endpoint from a single process.
//
// Subcommands:
//
//	mcploom-api            run the server (default)
//	mcploom-api gen-key    print a fresh AES-256 master key and exit
package main

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mcploom/mcploom/internal/config"
	"github.com/mcploom/mcploom/internal/connector"
	"github.com/mcploom/mcploom/internal/graphql"
	"github.com/mcploom/mcploom/internal/mcp"
	"github.com/mcploom/mcploom/internal/observability"
	"github.com/mcploom/mcploom/internal/openapi"
	"github.com/mcploom/mcploom/internal/ratelimit"
	"github.com/mcploom/mcploom/internal/safehttp"
	"github.com/mcploom/mcploom/internal/secrets"
	"github.com/mcploom/mcploom/internal/server"
	"github.com/mcploom/mcploom/internal/store"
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
	// Convenience for local `make run` / `go run`: load a .env file from the
	// working directory if present. Real env vars always win, so docker-compose
	// and production (which set env vars directly) are unaffected.
	if loadDotEnv(".env") {
		slog.Info("loaded environment from .env")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	cipher, err := secrets.NewCipherFromString(cfg.MasterKey)
	if err != nil {
		return fmt.Errorf("master key: %w", err)
	}

	// OpenTelemetry tracing (no-op unless OTEL_EXPORTER_OTLP_ENDPOINT is set).
	shutdownTracing, err := observability.InitTracing(context.Background(), "mcploom-api", "0.1.0", cfg.Env, cfg.OTLPEndpoint)
	if err != nil {
		return fmt.Errorf("tracing: %w", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(ctx)
	}()
	if cfg.OTLPEndpoint != "" {
		slog.Info("opentelemetry tracing enabled", "endpoint", cfg.OTLPEndpoint)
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
	parsers.Register(graphql.New())

	// Optionally SSRF-guard outbound tool execution (off by default, since
	// upstream base URLs can legitimately be internal in self-hosted setups).
	var execOpts []mcp.ExecutorOption
	if cfg.SSRFProtectUpstream {
		execOpts = append(execOpts, mcp.WithHTTPClient(
			safehttp.NewGuard(cfg.SSRFAllowHosts).Client(cfg.UpstreamTimeout)))
	}
	executor := mcp.NewExecutor(cfg.UpstreamTimeout, execOpts...)
	runtime := mcp.NewRuntime(st, executor)

	// Rate limiter: Redis-backed when reachable, in-memory otherwise.
	limiter := ratelimit.New(startupCtx, cfg.RedisURL)

	srv := server.New(cfg, st, runtime, executor, parsers, limiter)

	// Cancel the run context on SIGINT/SIGTERM so the server drains gracefully.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	slog.Info("mcploom api listening",
		"addr", cfg.HTTPAddr,
		"public_base_url", cfg.PublicBaseURL,
		"env", cfg.Env)
	if err := srv.Run(ctx); err != nil {
		return err
	}
	slog.Info("server stopped cleanly")
	return nil
}

// loadDotEnv reads KEY=VALUE lines from an env file into the process environment
// without overriding variables that are already set. It supports `#` comments,
// blank lines, an optional `export ` prefix, and matching surrounding quotes. A
// missing file is a no-op (returns false). This is a local-dev convenience, not
// a substitute for setting real env vars in production.
func loadDotEnv(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return true
}
