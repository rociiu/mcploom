package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLivezDoesNotRequireStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &Server{engine: gin.New()}
	s.engine.GET("/livez", s.handleLive)

	rec := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/livez", nil)
	s.engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("/livez status = %d, want 200", rec.Code)
	}
}
