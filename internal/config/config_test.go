package config

import "testing"

func TestLoadRequiresMasterKey(t *testing.T) {
	t.Setenv("MCPLOOM_MASTER_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when MCPLOOM_MASTER_KEY is unset")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("MCPLOOM_MASTER_KEY", "test-key")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Env != "development" {
		t.Errorf("Env = %q, want development", c.Env)
	}
	if c.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q", c.HTTPAddr)
	}
	if !c.RateLimitEnabled || c.AuthRateLimitPerMin != 20 || c.MCPRateLimitPerMin != 120 {
		t.Errorf("rate-limit defaults wrong: %+v", c)
	}
	if !c.SSRFProtectImport || c.SSRFProtectUpstream {
		t.Errorf("ssrf defaults wrong: import=%v upstream=%v", c.SSRFProtectImport, c.SSRFProtectUpstream)
	}
	if c.MCPRequireAuth {
		t.Error("MCPRequireAuth should default false")
	}
	if c.JWTSecret == "" {
		t.Error("expected a dev JWT secret fallback in development")
	}
}

func TestLoadProductionRequiresJWTSecret(t *testing.T) {
	t.Setenv("MCPLOOM_MASTER_KEY", "test-key")
	t.Setenv("MCPLOOM_ENV", "production")
	t.Setenv("MCPLOOM_JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error: JWT secret required in production")
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("MCPLOOM_MASTER_KEY", "k")
	t.Setenv("MCPLOOM_RATELIMIT_ENABLED", "false")
	t.Setenv("MCPLOOM_RATELIMIT_AUTH_PER_MIN", "5")
	t.Setenv("MCPLOOM_CORS_ORIGINS", "https://a.com, https://b.com")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.RateLimitEnabled {
		t.Error("RateLimitEnabled should be false")
	}
	if c.AuthRateLimitPerMin != 5 {
		t.Errorf("AuthRateLimitPerMin = %d, want 5", c.AuthRateLimitPerMin)
	}
	if len(c.CORSOrigins) != 2 || c.CORSOrigins[1] != "https://b.com" {
		t.Errorf("CORSOrigins = %v", c.CORSOrigins)
	}
}

func TestLoadMCPOAuthAudienceDefaultsToBaseURL(t *testing.T) {
	t.Setenv("MCPLOOM_MASTER_KEY", "k")
	t.Setenv("MCPLOOM_PUBLIC_BASE_URL", "https://mcp.example.com")
	t.Setenv("MCPLOOM_MCP_OAUTH_ISSUER", "https://id.example.com/")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	// Trailing slash trimmed on the issuer.
	if c.MCPOAuthIssuer != "https://id.example.com" {
		t.Errorf("MCPOAuthIssuer = %q", c.MCPOAuthIssuer)
	}
	// Audience defaults to the public base URL when issuer is set.
	if c.MCPOAuthAudience != "https://mcp.example.com" {
		t.Errorf("MCPOAuthAudience = %q, want public base URL", c.MCPOAuthAudience)
	}
}

func TestLoadMCPOAuthOffByDefault(t *testing.T) {
	t.Setenv("MCPLOOM_MASTER_KEY", "k")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.MCPOAuthIssuer != "" || c.MCPOAuthAudience != "" {
		t.Errorf("MCP OAuth should be off by default: issuer=%q audience=%q", c.MCPOAuthIssuer, c.MCPOAuthAudience)
	}
}
