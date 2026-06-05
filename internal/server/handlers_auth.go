package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mcploom/mcploom/internal/store"
)

type registerRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

type authResponse struct {
	Token string `json:"token"`
	User  any    `json:"user"`
}

func (s *Server) handleRegister(c *gin.Context) {
	var req registerRequest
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
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		badRequest(c, "name is required")
		return
	}
	if len(req.Password) < 8 {
		badRequest(c, "password must be at least 8 characters")
		return
	}

	hash, err := hashPassword(req.Password)
	if err != nil {
		serverError(c, err)
		return
	}
	user, err := s.store.CreateUser(c.Request.Context(), req.Email, req.Name, hash)
	if err != nil {
		// Most likely a unique-violation on email.
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "an account with that email already exists"})
		return
	}

	token, err := s.issueToken(user.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, authResponse{Token: token, User: user})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid request body")
		return
	}
	email, ok := normalizeEmail(req.Email)
	if !ok || req.Password == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}
	req.Email = email

	user, err := s.store.GetUserByEmail(c.Request.Context(), req.Email)
	if err != nil || !checkPassword(user.PasswordHash, req.Password) {
		// Same response whether the user is missing or the password is wrong.
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	token, err := s.issueToken(user.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, authResponse{Token: token, User: user})
}

func (s *Server) handleMe(c *gin.Context) {
	user, err := s.store.GetUserByID(c.Request.Context(), currentUser(c))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "user not found")
			return
		}
		serverError(c, err)
		return
	}
	workspaces, err := s.store.ListWorkspacesForUser(c.Request.Context(), user.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user, "workspaces": workspaces})
}
