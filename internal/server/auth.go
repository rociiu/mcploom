package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/mcploom/mcploom/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// ctxUserID is the gin context key under which the authenticated user id is
// stored by requireAuth.
const ctxUserID = "mcploom_user_id"

// ctxWorkspaceID is the gin context key for the validated workspace id.
const ctxWorkspaceID = "mcploom_workspace_id"

// hashPassword returns a bcrypt hash of the plaintext password.
func hashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	return string(b), err
}

// checkPassword reports whether plain matches the stored bcrypt hash.
func checkPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// issueToken mints a signed JWT for a user.
func (s *Server) issueToken(userID uuid.UUID) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   userID.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.cfg.JWTTTL)),
		Issuer:    "mcploom",
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(s.cfg.JWTSecret))
}

// parseToken validates a JWT and returns its subject (user id).
func (s *Server) parseToken(raw string) (uuid.UUID, error) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.Parse(claims.Subject)
}

// requireAuth is middleware that authenticates the bearer token and stores the
// user id in the request context.
func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing or malformed Authorization header"})
			return
		}
		userID, err := s.parseToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		c.Set(ctxUserID, userID)
		c.Next()
	}
}

// currentUser returns the authenticated user id set by requireAuth.
func currentUser(c *gin.Context) uuid.UUID {
	v, _ := c.Get(ctxUserID)
	id, _ := v.(uuid.UUID)
	return id
}

// ctxRole is the gin context key for the authenticated member's role.
const ctxRole = "conduit_role"

// requireWorkspace is middleware that enforces multi-tenant boundaries: it
// parses :workspaceID, verifies the authenticated user is a member, and records
// their role. This is the single chokepoint that prevents cross-tenant access
// for the dashboard API.
func (s *Server) requireWorkspace() gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID, err := uuid.Parse(c.Param("workspaceID"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid workspace id"})
			return
		}
		role, err := s.store.GetMemberRole(c.Request.Context(), wsID, currentUser(c))
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				// 404, not 403: don't reveal that the workspace exists.
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "workspace not found"})
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Set(ctxWorkspaceID, wsID)
		c.Set(ctxRole, role)
		c.Next()
	}
}

// currentWorkspace returns the validated workspace id set by requireWorkspace.
func currentWorkspace(c *gin.Context) uuid.UUID {
	v, _ := c.Get(ctxWorkspaceID)
	id, _ := v.(uuid.UUID)
	return id
}

// currentRole returns the authenticated member's role set by requireWorkspace.
func currentRole(c *gin.Context) domain.Role {
	v, _ := c.Get(ctxRole)
	r, _ := v.(domain.Role)
	return r
}

// ensureRole writes a 403 and returns false if the caller's role is below min.
func ensureRole(c *gin.Context, min domain.Role) bool {
	if !currentRole(c).AtLeast(min) {
		c.AbortWithStatusJSON(http.StatusForbidden,
			gin.H{"error": "insufficient permissions: requires " + string(min) + " role or higher"})
		return false
	}
	return true
}
