package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mcploom/mcploom/internal/config"
	"github.com/mcploom/mcploom/internal/ratelimit"
)

// newRateLimitTestServer builds a minimal Server with just the fields the
// rateLimit middleware needs — no database required.
func newRateLimitTestServer(enabled bool) *Server {
	gin.SetMode(gin.TestMode)
	return &Server{
		cfg:     &config.Config{RateLimitEnabled: enabled},
		limiter: ratelimit.NewMemory(),
		engine:  gin.New(),
	}
}

func TestRateLimitMiddlewareReturns429OverLimit(t *testing.T) {
	s := newRateLimitTestServer(true)
	rule := ratelimit.Rule{Limit: 3, Window: time.Minute}
	s.engine.GET("/x",
		s.rateLimit(rule, func(*gin.Context) string { return "fixed-key" }),
		func(c *gin.Context) { c.Status(http.StatusOK) })

	for i := 1; i <= 3; i++ {
		rec := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/x", nil)
		s.engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: got %d, want 200", i, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/x", nil)
	s.engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("4th request: got %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on 429")
	}
}

func TestRateLimitMiddlewareNoOpWhenDisabled(t *testing.T) {
	s := newRateLimitTestServer(false)
	rule := ratelimit.Rule{Limit: 1, Window: time.Minute}
	s.engine.GET("/x",
		s.rateLimit(rule, func(*gin.Context) string { return "k" }),
		func(c *gin.Context) { c.Status(http.StatusOK) })

	for i := 0; i < 10; i++ {
		rec := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/x", nil)
		s.engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("disabled limiter should allow all; got %d at %d", rec.Code, i)
		}
	}
}
