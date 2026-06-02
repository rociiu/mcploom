package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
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

func (s *Server) handleAnalyticsSummary(c *gin.Context) {
	summary, err := s.store.Summary(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"summary": summary})
}

func (s *Server) handleAnalyticsTimeseries(c *gin.Context) {
	points, err := s.store.RequestsPerDay(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c))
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
	tools, err := s.store.TopTools(c.Request.Context(), currentWorkspace(c), sinceFromQuery(c), limit)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"top_tools": tools})
}
