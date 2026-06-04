package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMetricsMiddlewareAndHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := NewMetrics()
	r := gin.New()
	r.Use(m.Middleware())
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/metrics", gin.WrapH(m.Handler()))

	// Generate some traffic.
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/ping", nil)
		r.ServeHTTP(rec, req)
	}
	m.RecordToolInvocation(true, "dashboard")
	m.RecordToolInvocation(false, "mcp")

	rec := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/metrics", nil)
	r.ServeHTTP(rec, req)
	body := rec.Body.String()

	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d", rec.Code)
	}
	for _, want := range []string{
		`mcploom_http_requests_total{method="GET",route="/ping",status="200"} 3`,
		`mcploom_tool_invocations_total{outcome="success",source="dashboard"} 1`,
		`mcploom_tool_invocations_total{outcome="error",source="mcp"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q", want)
		}
	}
	// The scrape endpoint must not count itself.
	if strings.Contains(body, `route="/metrics"`) {
		t.Error("/metrics should not be self-counted")
	}
}
