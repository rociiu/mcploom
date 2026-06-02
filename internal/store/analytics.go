package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// AnalyticsSummary powers the dashboard's headline widgets.
type AnalyticsSummary struct {
	TotalRequests int64   `json:"total_requests"`
	SuccessRate   float64 `json:"success_rate"`
	AvgLatencyMS  float64 `json:"avg_latency_ms"`
	ErrorCount    int64   `json:"error_count"`
}

// DailyPoint is one day's request volume.
type DailyPoint struct {
	Day      time.Time `json:"day"`
	Requests int64     `json:"requests"`
	Errors   int64     `json:"errors"`
}

// ToolUsage is per-tool invocation counts.
type ToolUsage struct {
	ToolName    string  `json:"tool_name"`
	Requests    int64   `json:"requests"`
	SuccessRate float64 `json:"success_rate"`
}

// Summary returns aggregate analytics for a workspace over the trailing window.
func (s *Store) Summary(ctx context.Context, workspaceID uuid.UUID, since time.Time) (AnalyticsSummary, error) {
	var a AnalyticsSummary
	err := s.pool.QueryRow(ctx,
		`SELECT
		    COUNT(*),
		    COALESCE(AVG(CASE WHEN success THEN 1.0 ELSE 0.0 END), 0),
		    COALESCE(AVG(latency_ms), 0),
		    COUNT(*) FILTER (WHERE NOT success)
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2`,
		workspaceID, since).Scan(&a.TotalRequests, &a.SuccessRate, &a.AvgLatencyMS, &a.ErrorCount)
	if err != nil {
		return AnalyticsSummary{}, fmt.Errorf("store: analytics summary: %w", err)
	}
	return a, nil
}

// RequestsPerDay returns request volume grouped by day.
func (s *Store) RequestsPerDay(ctx context.Context, workspaceID uuid.UUID, since time.Time) ([]DailyPoint, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT date_trunc('day', created_at) AS day,
		        COUNT(*),
		        COUNT(*) FILTER (WHERE NOT success)
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2
		 GROUP BY day ORDER BY day`,
		workspaceID, since)
	if err != nil {
		return nil, fmt.Errorf("store: requests per day: %w", err)
	}
	defer rows.Close()

	var out []DailyPoint
	for rows.Next() {
		var p DailyPoint
		if err := rows.Scan(&p.Day, &p.Requests, &p.Errors); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// TopTools returns the most-invoked tools in a workspace.
func (s *Store) TopTools(ctx context.Context, workspaceID uuid.UUID, since time.Time, limit int) ([]ToolUsage, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.pool.Query(ctx,
		`SELECT tool_name,
		        COUNT(*) AS requests,
		        COALESCE(AVG(CASE WHEN success THEN 1.0 ELSE 0.0 END), 0) AS success_rate
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2
		 GROUP BY tool_name
		 ORDER BY requests DESC
		 LIMIT $3`,
		workspaceID, since, limit)
	if err != nil {
		return nil, fmt.Errorf("store: top tools: %w", err)
	}
	defer rows.Close()

	var out []ToolUsage
	for rows.Next() {
		var u ToolUsage
		if err := rows.Scan(&u.ToolName, &u.Requests, &u.SuccessRate); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
