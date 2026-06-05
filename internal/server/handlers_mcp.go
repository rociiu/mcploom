package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/mcp"
	"github.com/mcploom/mcploom/internal/store"
)

// handleMCP is the public, multi-tenant MCP endpoint. It maps the opaque path
// token to a workspace, verifies the workspace's MCP endpoint is enabled, and
// delegates to that workspace's cached mcp-go streamable HTTP handler.
//
// A single MCPLoom process serves every workspace here — there is no per-tenant
// MCP server process. The runtime builds and caches one mcp-go server per
// workspace and rebuilds it when tools change.
func (s *Server) handleMCP(c *gin.Context) {
	pathID := c.Param("endpointID")
	publicID := endpointPublicIDFromPathID(pathID)

	ws, err := s.store.GetWorkspaceByEndpointPublicID(c.Request.Context(), publicID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "unknown MCP endpoint"})
			return
		}
		serverError(c, err)
		return
	}
	if slug := endpointSlugFromPathID(pathID); slug != "" && slug != ws.Slug {
		c.JSON(http.StatusNotFound, gin.H{"error": "unknown MCP endpoint"})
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

	// Per-endpoint API-key authentication (open mode when the workspace has no
	// keys and MCPLOOM_MCP_REQUIRE_AUTH is false). Writes 401 and aborts on
	// failure. keyID is stored in context for use in analytics.
	if ok, keyID := s.authorizeMCP(c, ws.ID); !ok {
		return
	} else if keyID != uuid.Nil {
		c.Request = c.Request.WithContext(mcp.WithKeyID(c.Request.Context(), keyID))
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
