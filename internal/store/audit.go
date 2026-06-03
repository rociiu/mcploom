package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/domain"
)

// InsertAuditLog records a security-relevant event for a workspace. Callers
// treat this as best-effort: a failure to write an audit row must never break
// the operation it describes.
func (s *Store) InsertAuditLog(ctx context.Context, entry domain.AuditLog) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO audit_logs (workspace_id, actor_id, action, target, metadata)
		 VALUES ($1, $2, $3, $4, $5)`,
		entry.WorkspaceID, entry.ActorID, entry.Action, entry.Target, nullJSON(entry.Metadata))
	if err != nil {
		return fmt.Errorf("store: insert audit log: %w", err)
	}
	return nil
}

// ListAuditLogs returns a workspace's audit entries newest-first, paginated.
func (s *Store) ListAuditLogs(ctx context.Context, workspaceID uuid.UUID, limit, offset int) ([]domain.AuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, actor_id, action, target, metadata, created_at
		 FROM audit_logs
		 WHERE workspace_id = $1
		 ORDER BY created_at DESC
		 LIMIT $2 OFFSET $3`,
		workspaceID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("store: list audit logs: %w", err)
	}
	defer rows.Close()

	out := []domain.AuditLog{}
	for rows.Next() {
		var (
			e    domain.AuditLog
			meta []byte
		)
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.ActorID, &e.Action, &e.Target, &meta, &e.CreatedAt); err != nil {
			return nil, err
		}
		if len(meta) > 0 {
			e.Metadata = json.RawMessage(meta)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
