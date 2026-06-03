package server

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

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
	publicID := randomToken(12)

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
		"url":      s.cfg.PublicBaseURL + "/mcp/" + ws.Slug,
	})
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
