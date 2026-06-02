// Package config loads Conduit's runtime configuration from environment
// variables. All configuration is environment-driven so the same binary runs
// identically in local Docker, self-hosted, and managed deployments.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings.
type Config struct {
	// Env is "development" or "production"; it controls log verbosity and Gin mode.
	Env string
	// HTTPAddr is the listen address for the API + MCP server, e.g. ":8080".
	HTTPAddr string
	// DatabaseURL is a Postgres DSN.
	DatabaseURL string
	// RedisURL is a Redis connection string (optional; used for rate limiting).
	RedisURL string
	// MasterKey is the AES-256 master key (hex or base64, 32 bytes).
	MasterKey string
	// JWTSecret signs dashboard session tokens.
	JWTSecret string
	// JWTTTL is how long an issued JWT is valid.
	JWTTTL time.Duration
	// PublicBaseURL is the externally-visible base URL, used to render the MCP
	// endpoint shown to users, e.g. "https://conduit.example.com".
	PublicBaseURL string
	// CORSOrigins is the allowed browser origins for the dashboard.
	CORSOrigins []string
	// UpstreamTimeout bounds each outbound REST call.
	UpstreamTimeout time.Duration
}

// Load reads configuration from the environment, applying defaults suitable for
// local development. It returns an error only for values that have no safe
// default in a real deployment (the master key and JWT secret).
func Load() (*Config, error) {
	c := &Config{
		Env:             getenv("CONDUIT_ENV", "development"),
		HTTPAddr:        getenv("CONDUIT_HTTP_ADDR", ":8080"),
		DatabaseURL:     getenv("CONDUIT_DATABASE_URL", "postgres://conduit:conduit@localhost:5432/conduit?sslmode=disable"),
		RedisURL:        getenv("CONDUIT_REDIS_URL", "redis://localhost:6379/0"),
		MasterKey:       os.Getenv("CONDUIT_MASTER_KEY"),
		JWTSecret:       os.Getenv("CONDUIT_JWT_SECRET"),
		JWTTTL:          getdur("CONDUIT_JWT_TTL", 24*time.Hour),
		PublicBaseURL:   strings.TrimRight(getenv("CONDUIT_PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		CORSOrigins:     splitCSV(getenv("CONDUIT_CORS_ORIGINS", "http://localhost:3000")),
		UpstreamTimeout: getdur("CONDUIT_UPSTREAM_TIMEOUT", 30*time.Second),
	}

	if c.MasterKey == "" {
		return nil, fmt.Errorf("config: CONDUIT_MASTER_KEY is required (generate one with `conduit gen-key`)")
	}
	if c.JWTSecret == "" {
		if c.Env == "production" {
			return nil, fmt.Errorf("config: CONDUIT_JWT_SECRET is required in production")
		}
		// Dev fallback so `docker compose up` works out of the box.
		c.JWTSecret = "dev-insecure-jwt-secret-change-me"
	}
	return c, nil
}

// IsProduction reports whether the server is running in production mode.
func (c *Config) IsProduction() bool { return c.Env == "production" }

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getdur(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	// Allow a bare integer to mean seconds.
	if n, err := strconv.Atoi(v); err == nil {
		return time.Duration(n) * time.Second
	}
	return def
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
