// Package config loads MCPLoom's runtime configuration from environment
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
	// endpoint shown to users, e.g. "https://mcploom.example.com".
	PublicBaseURL string
	// CORSOrigins is the allowed browser origins for the dashboard.
	CORSOrigins []string
	// UpstreamTimeout bounds each outbound REST call.
	UpstreamTimeout time.Duration

	// RateLimitEnabled toggles request rate limiting.
	RateLimitEnabled bool
	// AuthRateLimitPerMin caps register/login attempts per client IP per minute.
	AuthRateLimitPerMin int
	// MCPRateLimitPerMin caps requests to a workspace's /mcp endpoint per minute.
	MCPRateLimitPerMin int

	// SSRFProtectImport guards server-side spec-by-URL fetches against SSRF
	// (blocks private/loopback/link-local/metadata ranges). Default on.
	SSRFProtectImport bool
	// SSRFProtectUpstream applies the same guard to outbound tool execution.
	// Off by default, since upstream base URLs may legitimately be internal in
	// self-hosted deployments.
	SSRFProtectUpstream bool
	// SSRFAllowHosts optionally restricts guarded fetches to these hostnames.
	SSRFAllowHosts []string

	// MCPRequireAuth, when true, requires a valid endpoint key on every MCP
	// request even for workspaces that have created no keys (managed posture).
	// When false (default), an endpoint with no keys is open.
	MCPRequireAuth bool

	// OTLPEndpoint enables OpenTelemetry tracing (OTLP/HTTP) when set, e.g.
	// "http://localhost:4318". Empty disables tracing.
	OTLPEndpoint string

	// MCPOAuthIssuer, when set, makes the MCP endpoint an OAuth 2.1 protected
	// resource (RFC 9728): it accepts Bearer JWTs issued by this authorization
	// server (in addition to static endpoint keys) and advertises
	// protected-resource metadata so MCP clients can discover how to authorize.
	MCPOAuthIssuer string
	// MCPOAuthAudience is the expected `aud` claim on presented tokens. Defaults
	// to PublicBaseURL when empty.
	MCPOAuthAudience string
	// MCPOAuthJWKSURL optionally overrides JWKS discovery (otherwise the issuer's
	// well-known metadata is used to locate the JWKS).
	MCPOAuthJWKSURL string
}

// Load reads configuration from the environment, applying defaults suitable for
// local development. It returns an error only for values that have no safe
// default in a real deployment (the master key and JWT secret).
func Load() (*Config, error) {
	c := &Config{
		Env:             getenv("MCPLOOM_ENV", "development"),
		HTTPAddr:        getenv("MCPLOOM_HTTP_ADDR", ":8080"),
		DatabaseURL:     getenv("MCPLOOM_DATABASE_URL", "postgres://mcploom:mcploom@localhost:5432/mcploom?sslmode=disable"),
		RedisURL:        getenv("MCPLOOM_REDIS_URL", "redis://localhost:6379/0"),
		MasterKey:       os.Getenv("MCPLOOM_MASTER_KEY"),
		JWTSecret:       os.Getenv("MCPLOOM_JWT_SECRET"),
		JWTTTL:          getdur("MCPLOOM_JWT_TTL", 24*time.Hour),
		PublicBaseURL:   strings.TrimRight(getenv("MCPLOOM_PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		CORSOrigins:     splitCSV(getenv("MCPLOOM_CORS_ORIGINS", "http://localhost:3000")),
		UpstreamTimeout: getdur("MCPLOOM_UPSTREAM_TIMEOUT", 30*time.Second),

		RateLimitEnabled:    getbool("MCPLOOM_RATELIMIT_ENABLED", true),
		AuthRateLimitPerMin: getint("MCPLOOM_RATELIMIT_AUTH_PER_MIN", 20),
		MCPRateLimitPerMin:  getint("MCPLOOM_RATELIMIT_MCP_PER_MIN", 120),

		SSRFProtectImport:   getbool("MCPLOOM_SSRF_PROTECT_IMPORT", true),
		SSRFProtectUpstream: getbool("MCPLOOM_SSRF_PROTECT_UPSTREAM", false),
		SSRFAllowHosts:      splitCSV(getenv("MCPLOOM_SSRF_ALLOW_HOSTS", "")),

		MCPRequireAuth: getbool("MCPLOOM_MCP_REQUIRE_AUTH", false),
		OTLPEndpoint:   getenv("OTEL_EXPORTER_OTLP_ENDPOINT", os.Getenv("MCPLOOM_OTLP_ENDPOINT")),

		MCPOAuthIssuer:   strings.TrimRight(getenv("MCPLOOM_MCP_OAUTH_ISSUER", ""), "/"),
		MCPOAuthAudience: getenv("MCPLOOM_MCP_OAUTH_AUDIENCE", ""),
		MCPOAuthJWKSURL:  getenv("MCPLOOM_MCP_OAUTH_JWKS_URL", ""),
	}
	// The protected resource's default audience is its own public base URL.
	if c.MCPOAuthIssuer != "" && c.MCPOAuthAudience == "" {
		c.MCPOAuthAudience = c.PublicBaseURL
	}

	if c.MasterKey == "" {
		return nil, fmt.Errorf("config: MCPLOOM_MASTER_KEY is required (generate one with `mcploom gen-key`)")
	}
	if c.JWTSecret == "" {
		if c.Env == "production" {
			return nil, fmt.Errorf("config: MCPLOOM_JWT_SECRET is required in production")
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

func getint(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getbool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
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
