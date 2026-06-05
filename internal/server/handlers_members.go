package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/mcploom/mcploom/internal/store"
)

// inviteTTL is how long an invitation token remains valid.
const inviteTTL = 7 * 24 * time.Hour

func (s *Server) handleListMembers(c *gin.Context) {
	members, err := s.store.ListMembers(c.Request.Context(), currentWorkspace(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"members": members})
}

// validRole reports whether r is an assignable role and returns it normalized.
func assignableRole(r string) (domain.Role, bool) {
	switch domain.Role(strings.ToLower(strings.TrimSpace(r))) {
	case domain.RoleOwner:
		return domain.RoleOwner, true
	case domain.RoleAdmin:
		return domain.RoleAdmin, true
	case domain.RoleMember:
		return domain.RoleMember, true
	default:
		return "", false
	}
}

type updateMemberRequest struct {
	Role string `json:"role"`
}

// handleUpdateMemberRole changes a member's role. Admins may manage members and
// admins; only an owner may grant or change the owner role, and the last owner
// cannot be demoted.
func (s *Server) handleUpdateMemberRole(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	targetID, err := uuid.Parse(c.Param("userID"))
	if err != nil {
		badRequest(c, "invalid user id")
		return
	}
	var req updateMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid request body")
		return
	}
	role, ok := assignableRole(req.Role)
	if !ok {
		badRequest(c, "role must be one of owner, admin, member")
		return
	}

	wsID := currentWorkspace(c)
	ctx := c.Request.Context()

	current, err := s.store.GetMemberRole(ctx, wsID, targetID)
	if err != nil {
		notFound(c, "member not found")
		return
	}

	// Only an owner may grant the owner role or modify an existing owner.
	if (role == domain.RoleOwner || current == domain.RoleOwner) && currentRole(c) != domain.RoleOwner {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "only an owner can manage the owner role"})
		return
	}
	// Don't strip the last owner.
	if current == domain.RoleOwner && role != domain.RoleOwner {
		if owners, _ := s.store.CountOwners(ctx, wsID); owners <= 1 {
			badRequest(c, "cannot demote the last owner; promote another member to owner first")
			return
		}
	}

	if err := s.store.UpdateMemberRole(ctx, wsID, targetID, role); err != nil {
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditMemberRoleChanged, targetID.String(), gin.H{"role": role})
	c.JSON(http.StatusOK, gin.H{"status": "updated", "role": role})
}

// handleRemoveMember removes a member. Admins may remove members; only an owner
// may remove an owner, and never the last one. Members may remove themselves.
func (s *Server) handleRemoveMember(c *gin.Context) {
	targetID, err := uuid.Parse(c.Param("userID"))
	if err != nil {
		badRequest(c, "invalid user id")
		return
	}
	wsID := currentWorkspace(c)
	ctx := c.Request.Context()
	self := targetID == currentUser(c)

	// Anyone may leave; otherwise admin+ is required to remove others.
	if !self && !ensureRole(c, domain.RoleAdmin) {
		return
	}

	target, err := s.store.GetMemberRole(ctx, wsID, targetID)
	if err != nil {
		notFound(c, "member not found")
		return
	}
	if target == domain.RoleOwner {
		if currentRole(c) != domain.RoleOwner {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "only an owner can remove an owner"})
			return
		}
		if owners, _ := s.store.CountOwners(ctx, wsID); owners <= 1 {
			badRequest(c, "cannot remove the last owner")
			return
		}
	}

	if err := s.store.RemoveMember(ctx, wsID, targetID); err != nil {
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditMemberRemoved, targetID.String(), nil)
	c.Status(http.StatusNoContent)
}

// --- Invitations -----------------------------------------------------------

type inviteRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

// handleCreateInvitation creates a pending invite and returns a one-time accept
// link (no email delivery in the OSS edition). Admin+ only.
func (s *Server) handleCreateInvitation(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	var req inviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid request body")
		return
	}
	email, ok := normalizeEmail(req.Email)
	if !ok {
		badRequest(c, "a valid email is required")
		return
	}
	req.Email = email
	role, ok := assignableRole(req.Role)
	if !ok {
		role = domain.RoleMember
	}
	// Only an owner can invite someone as an owner.
	if role == domain.RoleOwner && currentRole(c) != domain.RoleOwner {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "only an owner can invite an owner"})
		return
	}

	token, inv, err := s.store.CreateInvitation(c.Request.Context(), currentWorkspace(c), req.Email, role, currentUser(c), inviteTTL)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "a pending invitation for that email already exists"})
			return
		}
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditMemberInvited, inv.Email, gin.H{"role": inv.Role})
	c.JSON(http.StatusCreated, gin.H{
		"invitation":  inv,
		"token":       token,
		"accept_url":  s.cfg.PublicBaseURL + "/invite?token=" + token,
		"accept_note": "Share this link with the invitee; they accept it while signed in with the invited email.",
	})
}

func (s *Server) handleListInvitations(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	invs, err := s.store.ListInvitations(c.Request.Context(), currentWorkspace(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"invitations": invs})
}

func (s *Server) handleRevokeInvitation(c *gin.Context) {
	if !ensureRole(c, domain.RoleAdmin) {
		return
	}
	invID, err := uuid.Parse(c.Param("invitationID"))
	if err != nil {
		badRequest(c, "invalid invitation id")
		return
	}
	if err := s.store.DeleteInvitation(c.Request.Context(), currentWorkspace(c), invID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "invitation not found")
			return
		}
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditInvitationRevoked, invID.String(), nil)
	c.Status(http.StatusNoContent)
}

type acceptInviteRequest struct {
	Token string `json:"token"`
}

// handleAcceptInvitation is not workspace-scoped: the authenticated user accepts
// using a token, and must match the invited email.
func (s *Server) handleAcceptInvitation(c *gin.Context) {
	var req acceptInviteRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		badRequest(c, "token is required")
		return
	}
	user, err := s.store.GetUserByID(c.Request.Context(), currentUser(c))
	if err != nil {
		serverError(c, err)
		return
	}
	ws, err := s.store.AcceptInvitation(c.Request.Context(), strings.TrimSpace(req.Token), user.ID, user.Email)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			notFound(c, "invitation not found")
		case errors.Is(err, store.ErrConflict):
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "invitation already accepted"})
		case errors.Is(err, store.ErrInviteExpired):
			c.AbortWithStatusJSON(http.StatusGone, gin.H{"error": "invitation has expired"})
		case errors.Is(err, store.ErrInviteEmailMismatch):
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "this invitation was sent to a different email"})
		default:
			serverError(c, err)
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"workspace": ws})
}
