package server

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mcploom/mcploom/internal/domain"
)

// handleDeleteWorkspace permanently deletes a workspace and all its resources.
// Owner-only.
func (s *Server) handleDeleteWorkspace(c *gin.Context) {
	if !ensureRole(c, domain.RoleOwner) {
		return
	}
	wsID := currentWorkspace(c)
	if err := s.store.DeleteWorkspace(c.Request.Context(), wsID); err != nil {
		serverError(c, err)
		return
	}
	// Drop the cached MCP server; the workspace's audit log is cascade-deleted
	// with it, so there's nothing to record.
	s.runtime.Invalidate(wsID)
	c.Status(http.StatusNoContent)
}

type createWorkspaceRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleListWorkspaces(c *gin.Context) {
	workspaces, err := s.store.ListWorkspacesForUser(c.Request.Context(), currentUser(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"workspaces": workspaces})
}

func (s *Server) handleCreateWorkspace(c *gin.Context) {
	var req createWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		badRequest(c, "workspace name is required")
		return
	}

	slug := slugify(req.Name) + "-" + randomToken(3)
	publicID := randomToken(24)

	ws, err := s.store.CreateWorkspace(c.Request.Context(), strings.TrimSpace(req.Name), slug, currentUser(c), publicID)
	if err != nil {
		serverError(c, err)
		return
	}
	// Workspace creation runs outside the workspace-scoped group, so pass the
	// freshly-created workspace id explicitly rather than via currentWorkspace.
	s.audit(c.Request.Context(), ws.ID, currentUser(c), auditWorkspaceCreated, ws.Name, nil)
	c.JSON(http.StatusCreated, gin.H{"workspace": ws})
}

func (s *Server) handleGetEndpoint(c *gin.Context) {
	ws, err := s.store.GetWorkspaceByID(c.Request.Context(), currentWorkspace(c))
	if err != nil {
		serverError(c, err)
		return
	}
	endpoint, err := s.store.EndpointForWorkspace(c.Request.Context(), ws.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"endpoint": endpoint,
		"url":      s.cfg.PublicBaseURL + "/mcp/" + endpointPathID(ws.Slug, endpoint.PublicID),
	})
}

type updateEndpointRequest struct {
	Enabled *bool `json:"enabled"`
}

// handleUpdateEndpoint enables or disables a workspace's MCP endpoint. When
// disabled, the public /mcp/{workspace-slug-endpoint-id} handler rejects requests with 403; it reads
// the enabled flag from the database on every request, so the change takes
// effect immediately without touching the runtime's per-workspace cache.
func (s *Server) handleUpdateEndpoint(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	var req updateEndpointRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		badRequest(c, "request body must include a boolean 'enabled'")
		return
	}
	endpoint, err := s.store.SetEndpointEnabled(c.Request.Context(), currentWorkspace(c), *req.Enabled)
	if err != nil {
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditEndpointUpdated, endpoint.PublicID, gin.H{"enabled": endpoint.Enabled})
	c.JSON(http.StatusOK, gin.H{"endpoint": endpoint})
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// slugify converts a display name into a URL-safe slug.
func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "workspace"
	}
	return s
}

// randomToken returns a hex token of n bytes (2n hex chars).
func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func endpointPathID(workspaceSlug, publicID string) string {
	workspaceSlug = strings.Trim(strings.TrimSpace(workspaceSlug), "-")
	publicID = strings.TrimSpace(publicID)
	if workspaceSlug == "" {
		return publicID
	}
	return workspaceSlug + "-" + publicID
}

func endpointPublicIDFromPathID(pathID string) string {
	pathID = strings.TrimSpace(pathID)
	if i := strings.LastIndex(pathID, "-"); i >= 0 && i < len(pathID)-1 {
		return pathID[i+1:]
	}
	return pathID
}

func endpointSlugFromPathID(pathID string) string {
	pathID = strings.TrimSpace(pathID)
	if i := strings.LastIndex(pathID, "-"); i > 0 && i < len(pathID)-1 {
		return pathID[:i]
	}
	return ""
}
