package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/auth"
	"github.com/mcploom/mcploom/internal/connector"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/mcploom/mcploom/internal/store"
)

type createIntegrationRequest struct {
	Name       string `json:"name"`
	BaseURL    string `json:"base_url"`
	SourceType string `json:"source_type"`
}

func (s *Server) handleListIntegrations(c *gin.Context) {
	limit, offset := pageParams(c)
	items, err := s.store.ListIntegrations(c.Request.Context(), currentWorkspace(c), limit, offset)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"integrations": items})
}

// handleGetIntegration returns a single integration plus its configured auth
// type (the type is safe to expose; the auth config/secrets are not).
func (s *Server) handleGetIntegration(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	wsID := currentWorkspace(c)
	in, err := s.store.GetIntegration(c.Request.Context(), wsID, integrationID)
	if err != nil {
		notFound(c, "integration not found")
		return
	}
	authType, err := s.store.AuthType(c.Request.Context(), wsID, integrationID)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"integration": in, "auth_type": authType})
}

type updateIntegrationRequest struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
}

// handleUpdateIntegration edits an integration's name and base URL.
func (s *Server) handleUpdateIntegration(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	var req updateIntegrationRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		badRequest(c, "integration name is required")
		return
	}
	baseURL, msg, ok := validateOptionalHTTPURL(req.BaseURL, "base_url")
	if !ok {
		badRequest(c, msg)
		return
	}
	wsID := currentWorkspace(c)
	in, err := s.store.UpdateIntegration(c.Request.Context(), wsID, integrationID,
		strings.TrimSpace(req.Name), baseURL)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "integration not found")
			return
		}
		serverError(c, err)
		return
	}
	// base_url feeds upstream execution; refresh the live runtime.
	s.runtime.Invalidate(wsID)
	s.auditCtx(c, auditIntegrationUpdated, in.Name, gin.H{"integration_id": in.ID})
	c.JSON(http.StatusOK, gin.H{"integration": in})
}

// handleDeleteIntegration removes an integration and (by cascade) its tools and
// auth profile, then refreshes the live MCP server.
func (s *Server) handleDeleteIntegration(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	wsID := currentWorkspace(c)

	// Scoped lookup first: returns 404 for missing or cross-tenant ids.
	integration, err := s.store.GetIntegration(c.Request.Context(), wsID, integrationID)
	if err != nil {
		notFound(c, "integration not found")
		return
	}
	if err := s.store.DeleteIntegration(c.Request.Context(), wsID, integrationID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "integration not found")
			return
		}
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(wsID)
	s.auditCtx(c, auditIntegrationDeleted, integration.Name, gin.H{"integration_id": integration.ID})
	c.Status(http.StatusNoContent)
}

func (s *Server) handleCreateIntegration(c *gin.Context) {
	var req createIntegrationRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		badRequest(c, "integration name is required")
		return
	}
	sourceType := domain.SourceType(req.SourceType)
	if sourceType == "" {
		sourceType = domain.SourceREST
	}
	if _, err := s.parsers.Get(sourceType); err != nil {
		badRequest(c, "unsupported source_type: "+string(sourceType))
		return
	}
	baseURL, msg, ok := validateOptionalHTTPURL(req.BaseURL, "base_url")
	if !ok {
		badRequest(c, msg)
		return
	}
	if sourceType == domain.SourceGraphQL && baseURL == "" {
		badRequest(c, "base_url is required for graphql integrations")
		return
	}

	in, err := s.store.CreateIntegration(c.Request.Context(), currentWorkspace(c), strings.TrimSpace(req.Name), sourceType, baseURL, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditIntegrationCreated, in.Name, gin.H{"integration_id": in.ID, "source_type": in.SourceType})
	c.JSON(http.StatusCreated, gin.H{"integration": in})
}

type importSpecRequest struct {
	// Provide exactly one of Spec (inline JSON/YAML text) or URL.
	Spec string `json:"spec"`
	URL  string `json:"url"`
}

// handleImportSpec implements wizard steps 1 & 3: it ingests an OpenAPI/Swagger
// document (inline or by URL), persists it, derives the base URL, generates
// tools, and refreshes the live MCP server.
func (s *Server) handleImportSpec(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	wsID := currentWorkspace(c)

	integration, err := s.store.GetIntegration(c.Request.Context(), wsID, integrationID)
	if err != nil {
		notFound(c, "integration not found")
		return
	}

	var req importSpecRequest
	if !strings.HasPrefix(c.GetHeader("Content-Type"), "multipart/form-data") {
		if !bindOptionalJSON(c, &req) {
			return
		}
	}

	raw, err := s.loadSpecBytes(c, req)
	if err != nil {
		badRequest(c, err.Error())
		return
	}

	parser, err := s.parsers.Get(integration.SourceType)
	if err != nil {
		badRequest(c, err.Error())
		return
	}
	spec, err := parser.Parse(c.Request.Context(), raw)
	if err != nil {
		badRequest(c, "could not parse spec: "+err.Error())
		return
	}
	spec.BaseURL = resolveSpecBaseURL(spec.BaseURL, strings.TrimSpace(req.URL))

	// Remember the source URL (when imported by URL) so the integration can be
	// re-synced later.
	if err := s.store.SaveSpec(c.Request.Context(), wsID, integrationID, json.RawMessage(raw), spec.BaseURL, strings.TrimSpace(req.URL)); err != nil {
		serverError(c, err)
		return
	}
	count, err := s.store.ReplaceTools(c.Request.Context(), wsID, integrationID, spec)
	if err != nil {
		serverError(c, err)
		return
	}

	// The workspace's MCP server must be rebuilt to reflect the new tools.
	s.runtime.Invalidate(wsID)
	s.auditCtx(c, auditSpecImported, integration.Name, gin.H{"tools_generated": count, "title": spec.Title})

	names := make([]string, 0, len(spec.Tools))
	for _, t := range spec.Tools {
		names = append(names, t.Name)
	}
	c.JSON(http.StatusOK, gin.H{
		"title":           spec.Title,
		"base_url":        spec.BaseURL,
		"tools_generated": count,
		"tool_names":      names,
	})
}

// loadSpecBytes returns spec bytes from an inline body, a URL, or a multipart
// file upload (field name "file").
func (s *Server) loadSpecBytes(c *gin.Context, req importSpecRequest) ([]byte, error) {
	if strings.TrimSpace(req.Spec) != "" {
		return []byte(req.Spec), nil
	}
	if u := strings.TrimSpace(req.URL); u != "" {
		if !validHTTPURL(u) {
			return nil, errors.New("spec url must be an absolute http(s) URL")
		}
		return s.fetchSpec(c, u)
	}
	if fh, err := c.FormFile("file"); err == nil {
		f, err := fh.Open()
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, 16<<20))
	}
	return nil, errors.New("provide a spec (inline 'spec', a 'url', or an uploaded 'file')")
}

// fetchSpec downloads a spec from a user-supplied URL using the server's
// import client, which is SSRF-guarded (blocks private/loopback/link-local/
// metadata ranges) when MCPLOOM_SSRF_PROTECT_IMPORT is enabled (the default).
func (s *Server) fetchSpec(c *gin.Context, url string) ([]byte, error) {
	if !validHTTPURL(url) {
		return nil, errors.New("spec url must be an absolute http(s) URL")
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.importClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("could not fetch spec url: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("spec url returned HTTP " + resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

// resyncSpecRequest optionally overrides where the spec is fetched from. When
// empty, the lifecycle endpoints reuse the integration's stored spec_url.
type resyncSpecRequest struct {
	Spec string `json:"spec"`
	URL  string `json:"url"`
}

// specForLifecycle resolves and parses the spec for a diff/resync request: it
// uses an inline body or URL if provided, otherwise the integration's stored
// spec_url. Returns the parsed spec and the raw bytes + source URL used.
func (s *Server) specForLifecycle(c *gin.Context, integration domain.Integration, req resyncSpecRequest) (*connector.Spec, []byte, string, error) {
	sourceURL := strings.TrimSpace(req.URL)
	var raw []byte
	var err error
	switch {
	case strings.TrimSpace(req.Spec) != "":
		raw = []byte(req.Spec)
		sourceURL = "" // inline overrides; don't claim a source URL
	case sourceURL != "":
		raw, err = s.fetchSpec(c, sourceURL)
	case integration.SpecURL != "":
		sourceURL = integration.SpecURL
		raw, err = s.fetchSpec(c, sourceURL)
	default:
		return nil, nil, "", errors.New("no spec source: this integration has no stored spec_url; provide 'spec' or 'url'")
	}
	if err != nil {
		return nil, nil, "", err
	}
	parser, err := s.parsers.Get(integration.SourceType)
	if err != nil {
		return nil, nil, "", err
	}
	spec, err := parser.Parse(c.Request.Context(), raw)
	if err != nil {
		return nil, nil, "", fmt.Errorf("could not parse spec: %w", err)
	}
	spec.BaseURL = resolveSpecBaseURL(spec.BaseURL, sourceURL)
	return spec, raw, sourceURL, nil
}

func resolveSpecBaseURL(baseURL, sourceURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	sourceURL = strings.TrimSpace(sourceURL)
	if baseURL == "" || sourceURL == "" {
		return baseURL
	}

	parsedBase, err := url.Parse(baseURL)
	if err != nil || parsedBase.IsAbs() {
		return baseURL
	}
	parsedSource, err := url.Parse(sourceURL)
	if err != nil || !parsedSource.IsAbs() {
		return baseURL
	}
	return parsedSource.ResolveReference(parsedBase).String()
}

// handleDiffSpec previews how re-importing a spec would change the integration's
// tools, without applying anything (drift detection / review-before-publish).
func (s *Server) handleDiffSpec(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	wsID := currentWorkspace(c)
	integration, err := s.store.GetIntegration(c.Request.Context(), wsID, integrationID)
	if err != nil {
		notFound(c, "integration not found")
		return
	}
	var req resyncSpecRequest
	if !bindOptionalJSON(c, &req) {
		return
	}

	spec, _, sourceURL, err := s.specForLifecycle(c, integration, req)
	if err != nil {
		badRequest(c, err.Error())
		return
	}
	diff, err := s.store.DiffSpec(c.Request.Context(), wsID, integrationID, spec)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"diff":        diff,
		"has_changes": diff.HasChanges(),
		"source_url":  sourceURL,
	})
}

// handleResyncSpec re-imports a spec and applies it, preserving per-tool
// curation for tools that still exist. Returns the diff that was applied.
func (s *Server) handleResyncSpec(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	wsID := currentWorkspace(c)
	integration, err := s.store.GetIntegration(c.Request.Context(), wsID, integrationID)
	if err != nil {
		notFound(c, "integration not found")
		return
	}
	var req resyncSpecRequest
	if !bindOptionalJSON(c, &req) {
		return
	}

	spec, raw, sourceURL, err := s.specForLifecycle(c, integration, req)
	if err != nil {
		badRequest(c, err.Error())
		return
	}
	if err := s.store.SaveSpec(c.Request.Context(), wsID, integrationID, json.RawMessage(raw), spec.BaseURL, sourceURL); err != nil {
		serverError(c, err)
		return
	}
	diff, err := s.store.ResyncTools(c.Request.Context(), wsID, integrationID, spec)
	if err != nil {
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(wsID)
	s.auditCtx(c, auditSpecResynced, integration.Name, gin.H{
		"added": len(diff.Added), "removed": len(diff.Removed), "changed": len(diff.Changed),
	})
	c.JSON(http.StatusOK, gin.H{"diff": diff})
}

type configureAuthRequest struct {
	Type   domain.AuthType `json:"type"`
	Config json.RawMessage `json:"config"`
}

// handleConfigureAuth implements wizard step 2: store the (encrypted) auth
// profile for an integration.
func (s *Server) handleConfigureAuth(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	var req configureAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid request body")
		return
	}
	if req.Type == "" {
		req.Type = domain.AuthNone
	}
	// Validate the config decodes into a working provider before persisting.
	if _, err := auth.Build(req.Type, req.Config); err != nil {
		badRequest(c, "invalid auth config: "+err.Error())
		return
	}

	if err := s.store.UpsertAuthProfile(c.Request.Context(), currentWorkspace(c), integrationID, req.Type, req.Config); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "integration not found")
			return
		}
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(currentWorkspace(c))
	// Audit the auth *type* only — never the secret config.
	s.auditCtx(c, auditAuthConfigured, integrationID.String(), gin.H{"type": req.Type})
	c.JSON(http.StatusOK, gin.H{"type": req.Type, "status": "configured"})
}
