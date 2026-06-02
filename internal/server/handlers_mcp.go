package server

import (
	"errors"
	"net/http"

	"github.com/conduithq/conduit/internal/store"
	"github.com/gin-gonic/gin"
)

// handleMCP is the public, multi-tenant MCP endpoint. It maps the path segment
// {slug} to a workspace, verifies the workspace's MCP endpoint is enabled, and
// delegates to that workspace's cached mcp-go streamable HTTP handler.
//
// A single Conduit process serves every workspace here — there is no per-tenant
// MCP server process. The runtime builds and caches one mcp-go server per
// workspace and rebuilds it when tools change.
func (s *Server) handleMCP(c *gin.Context) {
	slug := c.Param("slug")

	ws, err := s.store.GetWorkspaceBySlug(c.Request.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "unknown MCP endpoint"})
			return
		}
		serverError(c, err)
		return
	}

	endpoint, err := s.store.EndpointForWorkspace(c.Request.Context(), ws.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	if !endpoint.Enabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "this MCP endpoint is disabled"})
		return
	}

	handler, err := s.runtime.HandlerFor(c.Request.Context(), ws.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	// The streamable HTTP handler dispatches purely on HTTP method, so it can
	// be mounted at any path.
	handler.ServeHTTP(c.Writer, c.Request)
}
