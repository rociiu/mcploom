package server

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/store"
)

// OAuth2 authorization-code flow.
//
// Unlike client-credentials (one service token per integration), the
// authorization-code grant is per-end-user: each dashboard user connects their
// own account and gets their own token. The flow is:
//
//  1. POST .../integrations/:id/oauth/authorize  → returns an authorization_url
//     and persists a single-use state row (with the PKCE verifier).
//  2. The user visits the IdP, approves, and is redirected to the public
//     GET /oauth/callback?code=&state= handler, which exchanges the code and
//     stores the (encrypted) token for that user.
//
// The token is then used automatically by the executor for that user's tool
// runs. The unauthenticated MCP endpoint cannot use it (there is no end-user
// identity there) — see auth.OAuth2AuthorizationCode.

type oauthAuthorizeRequest struct {
	// RedirectTo is an optional dashboard URL to send the user back to after the
	// callback completes (e.g. the integration page).
	RedirectTo string `json:"redirect_to"`
}

// handleOAuthAuthorize starts the authorization-code flow for the current user.
func (s *Server) handleOAuthAuthorize(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	var req oauthAuthorizeRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	req.RedirectTo = strings.TrimSpace(req.RedirectTo)
	if req.RedirectTo != "" {
		u, err := url.Parse(req.RedirectTo)
		if err != nil || !u.IsAbs() || (u.Scheme != "http" && u.Scheme != "https") {
			badRequest(c, "redirect_to must be an absolute http(s) URL")
			return
		}
	}

	wsID := currentWorkspace(c)
	authURL, err := s.store.OAuthAuthorizationURL(c.Request.Context(), wsID, integrationID, currentUser(c), req.RedirectTo)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "integration not found")
			return
		}
		badRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"authorization_url": authURL})
}

// handleOAuthCallback is the public redirect target for the IdP. It is not
// authenticated (the IdP, not a logged-in user, drives the redirect); trust is
// carried by the single-use, short-lived state token.
func (s *Server) handleOAuthCallback(c *gin.Context) {
	if e := c.Query("error"); e != "" {
		desc := c.Query("error_description")
		c.String(http.StatusBadRequest, "authorization failed: %s %s", e, desc)
		return
	}
	state := c.Query("state")
	code := c.Query("code")
	if state == "" || code == "" {
		c.String(http.StatusBadRequest, "missing code or state")
		return
	}
	redirectTo, err := s.store.CompleteOAuthCallback(c.Request.Context(), state, code)
	if err != nil {
		c.String(http.StatusBadRequest, "authorization failed: %s", err.Error())
		return
	}
	if redirectTo == "" {
		redirectTo = s.cfg.PublicBaseURL
	}
	c.Redirect(http.StatusFound, redirectTo)
}

// handleOAuthStatus reports whether the current user has connected their account
// for an integration. Exposes no secret material.
func (s *Server) handleOAuthStatus(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	connected, err := s.store.HasOAuthToken(c.Request.Context(), currentWorkspace(c), integrationID, currentUser(c))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "integration not found")
			return
		}
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"connected": connected})
}

// handleOAuthDisconnect removes the current user's stored token for an integration.
func (s *Server) handleOAuthDisconnect(c *gin.Context) {
	integrationID, err := uuid.Parse(c.Param("integrationID"))
	if err != nil {
		badRequest(c, "invalid integration id")
		return
	}
	wsID := currentWorkspace(c)
	if err := s.store.DeleteOAuthToken(c.Request.Context(), wsID, integrationID, currentUser(c)); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "integration not found")
			return
		}
		serverError(c, err)
		return
	}
	s.auditCtx(c, auditOAuthDisconnected, integrationID.String(), nil)
	c.JSON(http.StatusOK, gin.H{"status": "disconnected"})
}
