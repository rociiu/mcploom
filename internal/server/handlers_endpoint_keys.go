package server

import (
	"errors"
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
	_ = c.ShouldBindJSON(&req)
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
		keyID, err := s.store.ValidateEndpointKey(c.Request.Context(), workspaceID, presented)
		if err != nil {
			serverError(c, err)
			return false, uuid.Nil
		}
		if keyID == uuid.Nil {
			unauthorizedMCP(c)
			return false, uuid.Nil
		}
		c.Set("keyID", keyID)
		return true, keyID
	}

	if s.cfg.MCPRequireAuth {
		unauthorizedMCP(c)
		return false, uuid.Nil
	}
	hasKeys, err := s.store.HasActiveEndpointKeys(c.Request.Context(), workspaceID)
	if err != nil {
		serverError(c, err)
		return false, uuid.Nil
	}
	if hasKeys {
		unauthorizedMCP(c)
		return false, uuid.Nil
	}
	return true, uuid.Nil // open mode
}

func unauthorizedMCP(c *gin.Context) {
	c.Header("WWW-Authenticate", `Bearer realm="mcploom"`)
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing or invalid MCP endpoint key"})
}
