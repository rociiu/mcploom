package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/mcploom/mcploom/internal/store"
)

func (s *Server) handleListEndpointKeys(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	keys, err := s.store.ListEndpointKeys(c.Request.Context(), currentWorkspace(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"keys": keys})
}

type createEndpointKeyRequest struct {
	Name string `json:"name"`
}

// handleCreateEndpointKey mints a new MCP endpoint key. The plaintext key is
// returned exactly once, in this response, and never stored.
func (s *Server) handleCreateEndpointKey(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	var req createEndpointKeyRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "default"
	}

	plain, key, err := s.store.CreateEndpointKey(c.Request.Context(), currentWorkspace(c), name)
	if err != nil {
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditEndpointKeyCreated, key.Prefix, gin.H{"name": key.Name})
	c.JSON(http.StatusCreated, gin.H{
		"key":   key,
		"token": plain, // shown once
	})
}

func (s *Server) handleRevokeEndpointKey(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	keyID, err := uuid.Parse(c.Param("keyID"))
	if err != nil {
		badRequest(c, "invalid key id")
		return
	}
	if err := s.store.RevokeEndpointKey(c.Request.Context(), currentWorkspace(c), keyID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "key not found or already revoked")
			return
		}
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditEndpointKeyRevoked, keyID.String(), nil)
	c.Status(http.StatusNoContent)
}

// extractMCPKey pulls a presented endpoint key from a request: an
// `Authorization: Bearer <key>` header, an `X-MCP-Key` header, or a `?key=`
// query parameter (for clients that can't set headers).
func extractMCPKey(c *gin.Context) string {
	if h := c.GetHeader("Authorization"); h != "" {
		if token, ok := strings.CutPrefix(h, "Bearer "); ok {
			return strings.TrimSpace(token)
		}
	}
	if h := strings.TrimSpace(c.GetHeader("X-MCP-Key")); h != "" {
		return h
	}
	return strings.TrimSpace(c.Query("key"))
}

// authorizeMCP enforces per-endpoint key auth. It returns true if the request
// may proceed; otherwise it writes a 401/500 and returns false.
//
// Policy: a presented key must match an active key. With no key presented, the
// request is allowed only in "open" mode — i.e. the workspace has no active keys
// and MCPLOOM_MCP_REQUIRE_AUTH is false. Creating the first key turns on
// enforcement.
func (s *Server) authorizeMCP(c *gin.Context, workspaceID uuid.UUID) (bool, uuid.UUID) {
	presented := extractMCPKey(c)
	if presented != "" {
		// A JWT (three dot-separated segments) is an OAuth 2.1 access token when
		// the endpoint is configured as a protected resource; anything else is a
		// static endpoint key.
		if s.mcpAuth != nil && looksLikeJWT(presented) {
			if _, err := s.mcpAuth.Verify(c.Request.Context(), presented); err != nil {
				s.unauthorizedMCP(c, "invalid_token")
				return false, uuid.Nil
			}
			return true, uuid.Nil // valid OAuth token; not tied to an endpoint key
		}
		keyID, err := s.store.ValidateEndpointKey(c.Request.Context(), workspaceID, presented)
		if err != nil {
			serverError(c, err)
			return false, uuid.Nil
		}
		if keyID == uuid.Nil {
			s.unauthorizedMCP(c, "invalid_token")
			return false, uuid.Nil
		}
		c.Set("keyID", keyID)
		return true, keyID
	}

	// No credential presented. OAuth-protected resources always challenge; for
	// static-key mode, only require auth when forced or when keys exist.
	if s.mcpAuth != nil || s.cfg.MCPRequireAuth {
		s.unauthorizedMCP(c, "")
		return false, uuid.Nil
	}
	hasKeys, err := s.store.HasActiveEndpointKeys(c.Request.Context(), workspaceID)
	if err != nil {
		serverError(c, err)
		return false, uuid.Nil
	}
	if hasKeys {
		s.unauthorizedMCP(c, "")
		return false, uuid.Nil
	}
	return true, uuid.Nil // open mode
}

func looksLikeJWT(tok string) bool {
	return strings.Count(tok, ".") == 2
}

// unauthorizedMCP writes a 401 with a WWW-Authenticate challenge. When the
// endpoint is an OAuth protected resource it points clients at the
// protected-resource metadata document (RFC 9728 §5.1) so they can discover the
// authorization server. errCode (e.g. "invalid_token") is optional.
func (s *Server) unauthorizedMCP(c *gin.Context, errCode string) {
	if s.mcpAuth != nil {
		metaURL := s.cfg.PublicBaseURL + "/.well-known/oauth-protected-resource/mcp/" + c.Param("endpointID")
		challenge := fmt.Sprintf(`Bearer realm="mcploom", resource_metadata=%q`, metaURL)
		if errCode != "" {
			challenge += fmt.Sprintf(`, error=%q`, errCode)
		}
		c.Header("WWW-Authenticate", challenge)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authorization required"})
		return
	}
	c.Header("WWW-Authenticate", `Bearer realm="mcploom"`)
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing or invalid MCP endpoint key"})
}

// handleProtectedResourceMetadata serves RFC 9728 metadata for an MCP endpoint,
// advertising the authorization server an MCP client should use. Available only
// when the MCP endpoint is configured as an OAuth protected resource.
func (s *Server) handleProtectedResourceMetadata(c *gin.Context) {
	if s.mcpAuth == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "this MCP endpoint does not use OAuth"})
		return
	}
	endpointID := c.Param("endpointID")
	c.JSON(http.StatusOK, gin.H{
		"resource":                 s.cfg.PublicBaseURL + "/mcp/" + endpointID,
		"authorization_servers":    []string{s.mcpAuth.Issuer()},
		"bearer_methods_supported": []string{"header"},
	})
}
