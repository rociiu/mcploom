// Package server wires MCPLoom's HTTP surface: the JSON dashboard API and the
// public multi-tenant MCP endpoint. It depends only on the store, the MCP
// runtime, and the parser registry, so transport concerns stay isolated from
// domain logic.
package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/mcploom/mcploom/internal/config"
	"github.com/mcploom/mcploom/internal/connector"
	"github.com/mcploom/mcploom/internal/mcp"
	"github.com/mcploom/mcploom/internal/mcpauth"
	"github.com/mcploom/mcploom/internal/observability"
	"github.com/mcploom/mcploom/internal/ratelimit"
	"github.com/mcploom/mcploom/internal/safehttp"
	"github.com/mcploom/mcploom/internal/store"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

// Server holds the HTTP server's dependencies.
type Server struct {
	cfg      *config.Config
	store    *store.Store
	runtime  *mcp.Runtime
	executor *mcp.Executor
	parsers  *connector.Registry
	limiter  ratelimit.Limiter
	metrics  *observability.Metrics
	// importClient fetches user-supplied spec URLs, SSRF-guarded when enabled.
	importClient *http.Client
	// mcpAuth validates OAuth 2.1 Bearer JWTs on the MCP endpoint. Nil unless
	// MCPLOOM_MCP_OAUTH_ISSUER is configured (static endpoint keys still work).
	mcpAuth *mcpauth.Verifier
	engine  *gin.Engine
}

// New constructs a Server and registers all routes. A nil limiter defaults to
// an in-memory limiter.
func New(cfg *config.Config, st *store.Store, runtime *mcp.Runtime, executor *mcp.Executor, parsers *connector.Registry, limiter ratelimit.Limiter) *Server {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	if limiter == nil {
		limiter = ratelimit.NewMemory()
	}

	// Spec-URL fetches are SSRF-guarded by default; otherwise a plain client.
	var importClient *http.Client
	if cfg.SSRFProtectImport {
		importClient = safehttp.NewGuard(cfg.SSRFAllowHosts).Client(20 * time.Second)
	} else {
		importClient = &http.Client{Timeout: 20 * time.Second}
	}

	metrics := observability.NewMetrics()
	if runtime != nil {
		runtime.SetMetrics(metrics)
	}

	// When an OAuth issuer is configured, the MCP endpoint becomes an OAuth 2.1
	// protected resource that accepts Bearer JWTs from that authorization server.
	var mcpAuth *mcpauth.Verifier
	if cfg.MCPOAuthIssuer != "" {
		v, err := mcpauth.New(mcpauth.Config{
			Issuer:   cfg.MCPOAuthIssuer,
			Audience: cfg.MCPOAuthAudience,
			JWKSURL:  cfg.MCPOAuthJWKSURL,
		})
		if err != nil {
			slog.Error("MCP OAuth disabled: invalid configuration", "error", err)
		} else {
			mcpAuth = v
			slog.Info("MCP endpoint OAuth 2.1 protected resource enabled", "issuer", cfg.MCPOAuthIssuer)
		}
	}

	s := &Server{
		cfg:          cfg,
		store:        st,
		runtime:      runtime,
		executor:     executor,
		parsers:      parsers,
		limiter:      limiter,
		metrics:      metrics,
		importClient: importClient,
		mcpAuth:      mcpAuth,
		engine:       gin.New(),
	}
	s.routes()
	return s
}

// Handler returns the underlying http.Handler (useful for tests).
func (s *Server) Handler() http.Handler { return s.engine }

// Run starts the HTTP server and blocks until ctx is cancelled (e.g. on
// SIGINT/SIGTERM), then drains in-flight requests with a bounded grace period
// before returning. It returns nil on a clean shutdown.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              s.cfg.HTTPAddr,
		Handler:           s.engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Trigger a graceful shutdown when the context is cancelled.
	shutdownErr := make(chan error, 1)
	go func() {
		<-ctx.Done()
		slog.Info("draining connections before shutdown")
		grace, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		shutdownErr <- srv.Shutdown(grace)
	}()

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// ListenAndServe returned ErrServerClosed: wait for Shutdown to finish.
	return <-shutdownErr
}

func (s *Server) routes() {
	s.engine.Use(gin.Logger(), gin.Recovery())
	s.engine.Use(cors.New(cors.Config{
		AllowOrigins:     s.cfg.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))
	s.engine.Use(s.metrics.Middleware())
	// Tracing spans per request; a no-op unless a tracer provider is configured
	// (see observability.InitTracing + OTEL_EXPORTER_OTLP_ENDPOINT).
	s.engine.Use(otelgin.Middleware("mcploom"))

	s.engine.GET("/livez", s.handleLive)
	s.engine.GET("/healthz", s.handleHealth)
	s.engine.GET("/metrics", gin.WrapH(s.metrics.Handler()))

	// Public OAuth2 authorization-code callback. The IdP (not a logged-in user)
	// drives this redirect, so it can't be behind requireAuth; the single-use
	// state token carries the trust. See handlers_oauth.go.
	s.engine.GET("/oauth/callback", s.handleOAuthCallback)

	// RFC 9728 protected-resource metadata for the MCP endpoint: lets MCP clients
	// discover which authorization server to use. Served only when OAuth is on.
	s.engine.GET("/.well-known/oauth-protected-resource/mcp/:endpointID", s.handleProtectedResourceMetadata)

	// Public MCP endpoint: https://host/mcp/{endpointID}. Rate limited per
	// endpoint id.
	mcpRule := ratelimit.Rule{Limit: s.cfg.MCPRateLimitPerMin, Window: time.Minute}
	s.engine.Any("/mcp/:endpointID",
		s.rateLimit(mcpRule, func(c *gin.Context) string { return "mcp:" + c.Param("endpointID") }),
		s.handleMCP)

	api := s.engine.Group("/api/v1")
	{
		// Auth endpoints are rate limited per client IP to blunt credential
		// stuffing / brute force.
		authRule := ratelimit.Rule{Limit: s.cfg.AuthRateLimitPerMin, Window: time.Minute}
		auth := api.Group("/auth")
		auth.Use(s.rateLimit(authRule, func(c *gin.Context) string { return "auth:" + c.ClientIP() }))
		auth.POST("/register", s.handleRegister)
		auth.POST("/login", s.handleLogin)
	}

	authed := api.Group("")
	authed.Use(s.requireAuth())
	{
		authed.GET("/me", s.handleMe)
		authed.GET("/workspaces", s.handleListWorkspaces)
		authed.POST("/workspaces", s.handleCreateWorkspace)
		// Accepting an invitation is not workspace-scoped: the user joins via token.
		authed.POST("/invitations/accept", s.handleAcceptInvitation)
	}

	// Workspace-scoped routes. requireWorkspace enforces that the authenticated
	// user is a member of :workspaceID before any handler runs.
	ws := authed.Group("/workspaces/:workspaceID")
	ws.Use(s.requireWorkspace())
	{
		// Workspace lifecycle + team management.
		ws.DELETE("", s.handleDeleteWorkspace) // owner only
		ws.GET("/members", s.handleListMembers)
		ws.PATCH("/members/:userID", s.handleUpdateMemberRole)
		ws.DELETE("/members/:userID", s.handleRemoveMember)
		ws.GET("/invitations", s.handleListInvitations)
		ws.POST("/invitations", s.handleCreateInvitation)
		ws.DELETE("/invitations/:invitationID", s.handleRevokeInvitation)

		ws.GET("/endpoint", s.handleGetEndpoint)
		ws.PATCH("/endpoint", s.handleUpdateEndpoint)
		ws.GET("/endpoint/keys", s.handleListEndpointKeys)
		ws.POST("/endpoint/keys", s.handleCreateEndpointKey)
		ws.DELETE("/endpoint/keys/:keyID", s.handleRevokeEndpointKey)

		ws.GET("/integrations", s.handleListIntegrations)
		ws.POST("/integrations", s.handleCreateIntegration)
		ws.GET("/integrations/:integrationID", s.handleGetIntegration)
		ws.PATCH("/integrations/:integrationID", s.handleUpdateIntegration)
		ws.POST("/integrations/:integrationID/import", s.handleImportSpec)
		// Spec lifecycle: preview drift, then re-sync (preserving tool curation).
		ws.POST("/integrations/:integrationID/spec/diff", s.handleDiffSpec)
		ws.POST("/integrations/:integrationID/spec/resync", s.handleResyncSpec)
		ws.PUT("/integrations/:integrationID/auth", s.handleConfigureAuth)
		ws.DELETE("/integrations/:integrationID", s.handleDeleteIntegration)
		// OAuth2 authorization-code account connection (per dashboard user).
		ws.POST("/integrations/:integrationID/oauth/authorize", s.handleOAuthAuthorize)
		ws.GET("/integrations/:integrationID/oauth/status", s.handleOAuthStatus)
		ws.DELETE("/integrations/:integrationID/oauth/token", s.handleOAuthDisconnect)

		ws.GET("/tools", s.handleListTools)
		ws.GET("/tools/:toolID", s.handleGetTool)
		ws.PATCH("/tools/:toolID", s.handleUpdateTool)
		ws.POST("/tools/:toolID/run", s.handleRunTool)
		ws.DELETE("/tools/:toolID", s.handleDeleteTool)

		ws.GET("/analytics/summary", s.handleAnalyticsSummary)
		ws.GET("/analytics/timeseries", s.handleAnalyticsTimeseries)
		ws.GET("/analytics/top-tools", s.handleTopTools)
		ws.GET("/analytics/usage-by-key", s.handleUsageByKey)
		ws.GET("/analytics/usage-by-tool", s.handleUsageByTool)
		ws.POST("/analytics/check-alerts", s.handleCheckAlerts)

		ws.GET("/audit-logs", s.handleListAuditLogs)

		ws.GET("/resources", s.handleListResources)
		ws.POST("/resources", s.handleCreateResource)
		ws.DELETE("/resources/:resourceID", s.handleDeleteResource)

		ws.GET("/prompts", s.handleListPrompts)
		ws.POST("/prompts", s.handleCreatePrompt)
		ws.DELETE("/prompts/:promptID", s.handleDeletePrompt)
	}
}

// rateLimit returns middleware that enforces rule against the key produced by
// keyFn. It is a no-op when rate limiting is disabled or the rule is unlimited,
// and fails open if the limiter backend errors.
func (s *Server) rateLimit(rule ratelimit.Rule, keyFn func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !s.cfg.RateLimitEnabled || rule.Limit <= 0 {
			c.Next()
			return
		}
		if !s.limiter.Allow(c.Request.Context(), keyFn(c), rule) {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
			return
		}
		c.Next()
	}
}

func (s *Server) handleHealth(c *gin.Context) {
	if err := s.store.Pool().Ping(c.Request.Context()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) handleLive(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// --- small response helpers ------------------------------------------------

func badRequest(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": msg})
}

// serverError logs the underlying error server-side and returns a generic 500 to
// the client, so internal details (SQL text, paths) never leak in responses.
func serverError(c *gin.Context, err error) {
	slog.Error("request failed",
		"method", c.Request.Method, "path", c.FullPath(), "error", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}

func notFound(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": msg})
}
