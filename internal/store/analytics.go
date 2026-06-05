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

// UsageByKey aggregates invocation counts per endpoint key.
type UsageByKey struct {
	KeyID        uuid.UUID `json:"key_id"`
	KeyPrefix    string    `json:"key_prefix"`
	TotalCalls   int64     `json:"total_calls"`
	ErrorCount   int64     `json:"error_count"`
	SuccessRate  float64   `json:"success_rate"`
	AvgLatencyMS float64   `json:"avg_latency_ms"`
}

// Alert records a triggered alert for a workspace.
type Alert struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	KeyID       uuid.UUID `json:"key_id,omitempty"`
	ToolName    string    `json:"tool_name,omitempty"`
	Type        string    `json:"type"`
	Message     string    `json:"message"`
	FiredAt     time.Time `json:"fired_at"`
}

// invocationFilter returns an optional " AND integration_id = $3" clause plus
// the args to append, for analytics queries that already bind $1=workspaceID and
// $2=since. A Nil integration id means "all integrations" (no filter).
func invocationFilter(integrationID uuid.UUID) (string, []any) {
	if integrationID == uuid.Nil {
		return "", nil
	}
	return " AND integration_id = $3", []any{integrationID}
}

// Summary returns aggregate analytics for a workspace over the trailing window,
// optionally scoped to a single integration (Nil = all).
func (s *Store) Summary(ctx context.Context, workspaceID uuid.UUID, since time.Time, integrationID uuid.UUID) (AnalyticsSummary, error) {
	filter, fargs := invocationFilter(integrationID)
	args := append([]any{workspaceID, since}, fargs...)
	var a AnalyticsSummary
	err := s.pool.QueryRow(ctx,
		`SELECT
		    COUNT(*),
		    COALESCE(AVG(CASE WHEN success THEN 1.0 ELSE 0.0 END), 0),
		    COALESCE(AVG(latency_ms), 0),
		    COUNT(*) FILTER (WHERE NOT success)
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2`+filter,
		args...).Scan(&a.TotalRequests, &a.SuccessRate, &a.AvgLatencyMS, &a.ErrorCount)
	if err != nil {
		return AnalyticsSummary{}, fmt.Errorf("store: analytics summary: %w", err)
	}
	return a, nil
}

// RequestsPerDay returns request volume grouped by day, optionally scoped to a
// single integration (Nil = all).
func (s *Store) RequestsPerDay(ctx context.Context, workspaceID uuid.UUID, since time.Time, integrationID uuid.UUID) ([]DailyPoint, error) {
	filter, fargs := invocationFilter(integrationID)
	args := append([]any{workspaceID, since}, fargs...)
	rows, err := s.pool.Query(ctx,
		`SELECT date_trunc('day', created_at) AS day,
		        COUNT(*),
		        COUNT(*) FILTER (WHERE NOT success)
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2`+filter+`
		 GROUP BY day ORDER BY day`,
		args...)
	if err != nil {
		return nil, fmt.Errorf("store: requests per day: %w", err)
	}
	defer rows.Close()

	out := []DailyPoint{}
	for rows.Next() {
		var p DailyPoint
		if err := rows.Scan(&p.Day, &p.Requests, &p.Errors); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// TopTools returns the most-invoked tools in a workspace, optionally scoped to a
// single integration (Nil = all).
func (s *Store) TopTools(ctx context.Context, workspaceID uuid.UUID, since time.Time, limit int, integrationID uuid.UUID) ([]ToolUsage, error) {
	if limit <= 0 {
		limit = 10
	}
	filter, fargs := invocationFilter(integrationID)
	args := append([]any{workspaceID, since}, fargs...)
	args = append(args, limit)
	query := fmt.Sprintf(
		`SELECT tool_name,
		        COUNT(*) AS requests,
		        COALESCE(AVG(CASE WHEN success THEN 1.0 ELSE 0.0 END), 0) AS success_rate
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2%s
		 GROUP BY tool_name
		 ORDER BY requests DESC
		 LIMIT $%d`, filter, len(args))
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: top tools: %w", err)
	}
	defer rows.Close()

	out := []ToolUsage{}
	for rows.Next() {
		var u ToolUsage
		if err := rows.Scan(&u.ToolName, &u.Requests, &u.SuccessRate); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UsageByKey returns per-key usage aggregates for a workspace.
func (s *Store) UsageByKey(ctx context.Context, workspaceID uuid.UUID, since time.Time) ([]UsageByKey, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT k.id, k.key_prefix,
		        COUNT(*) AS total_calls,
		        COUNT(*) FILTER (WHERE NOT i.success) AS error_count,
		        COALESCE(AVG(CASE WHEN i.success THEN 1.0 ELSE 0.0 END), 0) AS success_rate,
		        COALESCE(AVG(i.latency_ms), 0) AS avg_latency_ms
		 FROM mcp_endpoint_keys k
		 LEFT JOIN tool_invocations i ON i.key_id = k.id AND i.created_at >= $2
		 WHERE k.workspace_id = $1 AND k.revoked_at IS NULL
		 GROUP BY k.id, k.key_prefix
		 ORDER BY total_calls DESC`,
		workspaceID, since)
	if err != nil {
		return nil, fmt.Errorf("store: usage by key: %w", err)
	}
	defer rows.Close()

	out := []UsageByKey{}
	for rows.Next() {
		var u UsageByKey
		if err := rows.Scan(&u.KeyID, &u.KeyPrefix, &u.TotalCalls, &u.ErrorCount, &u.SuccessRate, &u.AvgLatencyMS); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UsageByTool returns per-tool usage aggregates for a workspace over the trailing window.
func (s *Store) UsageByTool(ctx context.Context, workspaceID uuid.UUID, since time.Time) ([]ToolUsage, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT tool_name,
		        COUNT(*) AS requests,
		        COALESCE(AVG(CASE WHEN success THEN 1.0 ELSE 0.0 END), 0) AS success_rate,
		        COALESCE(AVG(latency_ms), 0) AS avg_latency_ms
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2
		 GROUP BY tool_name
		 ORDER BY requests DESC`,
		workspaceID, since)
	if err != nil {
		return nil, fmt.Errorf("store: usage by tool: %w", err)
	}
	defer rows.Close()

	out := []ToolUsage{}
	for rows.Next() {
		var u ToolUsage
		var avgLatency float64
		if err := rows.Scan(&u.ToolName, &u.Requests, &u.SuccessRate, &avgLatency); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CheckErrorSpike checks if any key or tool in the workspace has an error rate
// exceeding the given threshold in the sliding window, and returns the triggered alerts.
func (s *Store) CheckErrorSpike(ctx context.Context, workspaceID uuid.UUID, window time.Duration, minRequests int, errorRateThreshold float64) ([]Alert, error) {
	since := time.Now().UTC().Add(-window)
	threshold := 1.0 - errorRateThreshold

	alerts := []Alert{}

	keyRows, kerr := s.pool.Query(ctx,
		`SELECT k.id, k.key_prefix,
		        COUNT(*) AS total,
		        COUNT(*) FILTER (WHERE NOT i.success) AS errors,
		        COALESCE(AVG(CASE WHEN i.success THEN 1.0 ELSE 0.0 END), 0) AS success_rate
		 FROM mcp_endpoint_keys k
		 LEFT JOIN tool_invocations i ON i.key_id = k.id AND i.created_at >= $2
		 WHERE k.workspace_id = $1 AND k.revoked_at IS NULL
		 GROUP BY k.id, k.key_prefix`,
		workspaceID, since)
	if kerr != nil {
		return nil, fmt.Errorf("store: error spike check (key): %w", kerr)
	}
	defer keyRows.Close()

	for keyRows.Next() {
		var keyID uuid.UUID
		var keyPrefix string
		var total, errors int64
		var successRate float64
		if err := keyRows.Scan(&keyID, &keyPrefix, &total, &errors, &successRate); err != nil {
			continue
		}
		if total >= int64(minRequests) && successRate < threshold {
			alerts = append(alerts, Alert{
				WorkspaceID: workspaceID,
				KeyID:       keyID,
				Type:        "error_rate",
				Message:     fmt.Sprintf("key %s: %.0f%% error rate (%d errors / %d calls)", keyPrefix, (1-successRate)*100, errors, total),
				FiredAt:     time.Now().UTC(),
			})
		}
	}

	toolRows, terr := s.pool.Query(ctx,
		`SELECT tool_name,
		        COUNT(*) AS total,
		        COUNT(*) FILTER (WHERE NOT success) AS errors,
		        COALESCE(AVG(CASE WHEN success THEN 1.0 ELSE 0.0 END), 0) AS success_rate
		 FROM tool_invocations
		 WHERE workspace_id = $1 AND created_at >= $2
		 GROUP BY tool_name`,
		workspaceID, since)
	if terr != nil {
		return nil, fmt.Errorf("store: error spike check (tool): %w", terr)
	}
	defer toolRows.Close()

	for toolRows.Next() {
		var toolName string
		var total, errors int64
		var successRate float64
		if err := toolRows.Scan(&toolName, &total, &errors, &successRate); err != nil {
			continue
		}
		if total >= int64(minRequests) && successRate < threshold {
			alerts = append(alerts, Alert{
				WorkspaceID: workspaceID,
				ToolName:    toolName,
				Type:        "error_rate",
				Message:     fmt.Sprintf("tool %s: %.0f%% error rate (%d errors / %d calls)", toolName, (1-successRate)*100, errors, total),
				FiredAt:     time.Now().UTC(),
			})
		}
	}

	return alerts, nil
}
