package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/domain"
)

// Audit action constants. Keep these stable — they are part of the API surface
// and may be filtered on by clients.
const (
	auditWorkspaceCreated   = "workspace.created"
	auditIntegrationCreated = "integration.created"
	auditIntegrationUpdated = "integration.updated"
	auditIntegrationDeleted = "integration.deleted"
	auditSpecImported       = "integration.spec_imported"
	auditSpecResynced       = "integration.spec_resynced"
	auditAuthConfigured     = "integration.auth_configured"
	auditOAuthDisconnected  = "integration.oauth_disconnected"
	auditToolUpdated        = "tool.updated"
	auditToolDeleted        = "tool.deleted"
	auditEndpointUpdated    = "endpoint.updated"
	auditEndpointKeyCreated = "endpoint.key_created"
	auditEndpointKeyRevoked = "endpoint.key_revoked"
	auditMemberInvited      = "member.invited"
	auditMemberRoleChanged  = "member.role_changed"
	auditMemberRemoved      = "member.removed"
	auditInvitationRevoked  = "invitation.revoked"
	auditWorkspaceDeleted   = "workspace.deleted"
)

// audit writes an audit entry best-effort. It never blocks or fails the caller;
// a write error is logged and swallowed so auditing can't break an operation.
func (s *Server) audit(ctx context.Context, workspaceID, actorID uuid.UUID, action, target string, metadata any) {
	var meta json.RawMessage
	if metadata != nil {
		if b, err := json.Marshal(metadata); err == nil {
			meta = b
		}
	}
	var actor *uuid.UUID
	if actorID != uuid.Nil {
		actor = &actorID
	}
	if err := s.store.InsertAuditLog(ctx, domain.AuditLog{
		WorkspaceID: workspaceID,
		ActorID:     actor,
		Action:      action,
		Target:      target,
		Metadata:    meta,
	}); err != nil {
		slog.Warn("audit log write failed", "action", action, "workspace", workspaceID, "error", err)
	}
}

// auditCtx is a convenience wrapper for handlers running inside the
// workspace-scoped group, pulling workspace + actor from the gin context.
func (s *Server) auditCtx(c *gin.Context, action, target string, metadata any) {
	s.audit(c.Request.Context(), currentWorkspace(c), currentUser(c), action, target, metadata)
}

func (s *Server) handleListAuditLogs(c *gin.Context) {
	limit := atoiDefault(c.Query("limit"), 50)
	offset := atoiDefault(c.Query("offset"), 0)
	logs, err := s.store.ListAuditLogs(c.Request.Context(), currentWorkspace(c), limit, offset)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"audit_logs": logs})
}

// pageParams reads ?limit and ?offset query params (0 when absent, letting the
// store apply its defaults).
func pageParams(c *gin.Context) (limit, offset int) {
	return atoiDefault(c.Query("limit"), 0), atoiDefault(c.Query("offset"), 0)
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}
