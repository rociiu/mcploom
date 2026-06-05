package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// sinceFromQuery parses a ?days=N window, defaulting to 30 days.
func sinceFromQuery(c *gin.Context) time.Time {
	days := 30
	if v := c.Query("days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 365 {
			days = n
		}
	}
	return time.Now().UTC().AddDate(0, 0, -days)
}

// integrationFilterFromQuery parses an optional ?integration_id=UUID. An invalid
// or absent value yields uuid.Nil, meaning "all integrations".
func integrationFilterFromQuery(c *gin.Context) uuid.UUID {
	id, err := uuid.Parse(c.Query("integration_id"))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (s *Server) handleAnalyticsSummary(c *gin.Context) {
	summary, err := s.store.Summary(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c), integrationFilterFromQuery(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"summary": summary})
}

func (s *Server) handleAnalyticsTimeseries(c *gin.Context) {
	points, err := s.store.RequestsPerDay(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c), integrationFilterFromQuery(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeseries": points})
}

func (s *Server) handleTopTools(c *gin.Context) {
	limit := 10
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	tools, err := s.store.TopTools(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c), limit, integrationFilterFromQuery(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"top_tools": tools})
}

func (s *Server) handleUsageByKey(c *gin.Context) {
	usage, err := s.store.UsageByKey(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"usage_by_key": usage})
}

func (s *Server) handleUsageByTool(c *gin.Context) {
	usage, err := s.store.UsageByTool(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"usage_by_tool": usage})
}

type checkAlertsRequest struct {
	ErrorRateThreshold float64 `json:"error_rate_threshold"`
	MinRequests        int     `json:"min_requests"`
	WindowSeconds      int     `json:"window_seconds"`
}

func (s *Server) handleCheckAlerts(c *gin.Context) {
	req := checkAlertsRequest{
		ErrorRateThreshold: 0.1,
		MinRequests:        10,
		WindowSeconds:      300,
	}
	if !bindOptionalJSON(c, &req) {
		return
	}
	if req.WindowSeconds <= 0 {
		req.WindowSeconds = 300
	} else if req.WindowSeconds > 86400 {
		req.WindowSeconds = 86400
	}
	if req.MinRequests <= 0 {
		req.MinRequests = 10
	} else if req.MinRequests > 100000 {
		req.MinRequests = 100000
	}
	if req.ErrorRateThreshold < 0 || req.ErrorRateThreshold > 1 {
		badRequest(c, "error_rate_threshold must be between 0 and 1")
		return
	}
	alerts, err := s.store.CheckErrorSpike(c.Request.Context(), currentWorkspace(c),
		time.Duration(req.WindowSeconds)*time.Second, req.MinRequests, req.ErrorRateThreshold)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"alerts": alerts})
}
