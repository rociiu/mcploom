package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/mcploom/mcploom/internal/connector"
	"github.com/mcploom/mcploom/internal/domain"
)

// CreateIntegration inserts an integration scoped to a workspace.
func (s *Store) CreateIntegration(ctx context.Context, workspaceID uuid.UUID, name string, sourceType domain.SourceType, baseURL string, spec json.RawMessage) (domain.Integration, error) {
	if sourceType == "" {
		sourceType = domain.SourceREST
	}
	var in domain.Integration
	err := s.pool.QueryRow(ctx,
		`INSERT INTO integrations (workspace_id, name, source_type, base_url, openapi_spec)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, workspace_id, name, source_type, base_url, spec_url, spec_synced_at, created_at`,
		workspaceID, name, sourceType, baseURL, nullJSON(spec),
	).Scan(&in.ID, &in.WorkspaceID, &in.Name, &in.SourceType, &in.BaseURL, &in.SpecURL, &in.SpecSyncedAt, &in.CreatedAt)
	if err != nil {
		return domain.Integration{}, fmt.Errorf("store: create integration: %w", err)
	}
	return in, nil
}

// ListIntegrations returns a page of integrations in a workspace.
func (s *Store) ListIntegrations(ctx context.Context, workspaceID uuid.UUID, limit, offset int) ([]domain.Integration, error) {
	limit, offset = ClampPage(limit, offset)
	rows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, name, source_type, base_url, spec_url, spec_synced_at, created_at
		 FROM integrations WHERE workspace_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		workspaceID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("store: list integrations: %w", err)
	}
	defer rows.Close()

	out := []domain.Integration{}
	for rows.Next() {
		var in domain.Integration
		if err := rows.Scan(&in.ID, &in.WorkspaceID, &in.Name, &in.SourceType, &in.BaseURL, &in.SpecURL, &in.SpecSyncedAt, &in.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

// GetIntegration returns a single integration, scoped to its workspace.
func (s *Store) GetIntegration(ctx context.Context, workspaceID, integrationID uuid.UUID) (domain.Integration, error) {
	var in domain.Integration
	err := s.pool.QueryRow(ctx,
		`SELECT id, workspace_id, name, source_type, base_url, spec_url, spec_synced_at, created_at
		 FROM integrations WHERE id = $1 AND workspace_id = $2`,
		integrationID, workspaceID).
		Scan(&in.ID, &in.WorkspaceID, &in.Name, &in.SourceType, &in.BaseURL, &in.SpecURL, &in.SpecSyncedAt, &in.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Integration{}, ErrNotFound
	}
	if err != nil {
		return domain.Integration{}, fmt.Errorf("store: get integration: %w", err)
	}
	return in, nil
}

// SaveSpec persists the raw spec and (optionally) updates the base URL, scoped
// to the workspace. An empty baseURL leaves the existing value unchanged.
func (s *Store) SaveSpec(ctx context.Context, workspaceID, integrationID uuid.UUID, spec json.RawMessage, baseURL, specURL string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE integrations
		 SET openapi_spec = $1,
		     base_url = CASE WHEN $2 <> '' THEN $2 ELSE base_url END,
		     spec_url = CASE WHEN $3 <> '' THEN $3 ELSE spec_url END,
		     spec_synced_at = now()
		 WHERE id = $4 AND workspace_id = $5`,
		nullJSON(spec), baseURL, specURL, integrationID, workspaceID)
	if err != nil {
		return fmt.Errorf("store: save spec: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateIntegration edits an integration's editable fields (name + base URL),
// scoped to its workspace. Returns ErrNotFound if no matching integration exists.
func (s *Store) UpdateIntegration(ctx context.Context, workspaceID, integrationID uuid.UUID, name, baseURL string) (domain.Integration, error) {
	var in domain.Integration
	err := s.pool.QueryRow(ctx,
		`UPDATE integrations SET name = $1, base_url = $2
		 WHERE id = $3 AND workspace_id = $4
		 RETURNING id, workspace_id, name, source_type, base_url, spec_url, spec_synced_at, created_at`,
		name, baseURL, integrationID, workspaceID).
		Scan(&in.ID, &in.WorkspaceID, &in.Name, &in.SourceType, &in.BaseURL, &in.SpecURL, &in.SpecSyncedAt, &in.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Integration{}, ErrNotFound
	}
	if err != nil {
		return domain.Integration{}, fmt.Errorf("store: update integration: %w", err)
	}
	return in, nil
}

// UpdateBaseURL sets the integration base URL (e.g. after spec import).
func (s *Store) UpdateBaseURL(ctx context.Context, workspaceID, integrationID uuid.UUID, baseURL string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE integrations SET base_url = $1 WHERE id = $2 AND workspace_id = $3`,
		baseURL, integrationID, workspaceID)
	if err != nil {
		return fmt.Errorf("store: update base url: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteIntegration removes an integration scoped to its workspace. Its tools
// and auth profile are removed by ON DELETE CASCADE. Returns ErrNotFound if no
// matching integration exists in the workspace.
func (s *Store) DeleteIntegration(ctx context.Context, workspaceID, integrationID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM integrations WHERE id = $1 AND workspace_id = $2`,
		integrationID, workspaceID)
	if err != nil {
		return fmt.Errorf("store: delete integration: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.providerMu.Lock()
	delete(s.providerCache, integrationID)
	s.providerMu.Unlock()
	return nil
}

// --- Auth profiles ---------------------------------------------------------

// UpsertAuthProfile stores the (encrypted) auth configuration for an
// integration. The plaintext config is encrypted with AES-256-GCM before it
// ever touches the database.
func (s *Store) UpsertAuthProfile(ctx context.Context, workspaceID, integrationID uuid.UUID, authType domain.AuthType, config json.RawMessage) error {
	// Verify the integration belongs to the workspace before writing.
	if _, err := s.GetIntegration(ctx, workspaceID, integrationID); err != nil {
		return err
	}

	encrypted := ""
	if len(config) > 0 {
		var err error
		encrypted, err = s.cipher.Encrypt(config)
		if err != nil {
			return fmt.Errorf("store: encrypt auth config: %w", err)
		}
	}

	_, err := s.pool.Exec(ctx,
		`INSERT INTO auth_profiles (integration_id, type, config_encrypted)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (integration_id)
		 DO UPDATE SET type = EXCLUDED.type, config_encrypted = EXCLUDED.config_encrypted, updated_at = now()`,
		integrationID, authType, encrypted)
	if err != nil {
		return fmt.Errorf("store: upsert auth profile: %w", err)
	}
	return nil
}

// authProfileMeta returns the auth type, still-encrypted config, and version
// (updated_at) for an integration. A missing profile means unauthenticated.
// It does not decrypt — callers decrypt only when (re)building a provider.
func (s *Store) authProfileMeta(ctx context.Context, integrationID uuid.UUID) (domain.AuthType, string, time.Time, error) {
	var (
		typ       domain.AuthType
		encrypted string
		updatedAt time.Time
	)
	err := s.pool.QueryRow(ctx,
		`SELECT type, config_encrypted, updated_at
		 FROM auth_profiles WHERE integration_id = $1`, integrationID).
		Scan(&typ, &encrypted, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AuthNone, "", time.Time{}, nil
	}
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("store: get auth profile: %w", err)
	}
	return typ, encrypted, updatedAt, nil
}

// AuthType returns the configured auth type for an integration (safe to expose;
// contains no secrets).
func (s *Store) AuthType(ctx context.Context, workspaceID, integrationID uuid.UUID) (domain.AuthType, error) {
	if _, err := s.GetIntegration(ctx, workspaceID, integrationID); err != nil {
		return "", err
	}
	var t domain.AuthType
	err := s.pool.QueryRow(ctx,
		`SELECT type FROM auth_profiles WHERE integration_id = $1`, integrationID).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AuthNone, nil
	}
	if err != nil {
		return "", fmt.Errorf("store: get auth type: %w", err)
	}
	return t, nil
}

// --- Tool generation persistence -------------------------------------------

// ReplaceTools regenerates the tool set for an integration from a parsed spec,
// in a single transaction. Existing tools for the integration are removed and
// replaced. Returns the number of tools written.
func (s *Store) ReplaceTools(ctx context.Context, workspaceID, integrationID uuid.UUID, spec *connector.Spec) (int, error) {
	if _, err := s.GetIntegration(ctx, workspaceID, integrationID); err != nil {
		return 0, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if _, err := tx.Exec(ctx,
		`DELETE FROM tools WHERE integration_id = $1 AND workspace_id = $2`,
		integrationID, workspaceID); err != nil {
		return 0, fmt.Errorf("store: clear tools: %w", err)
	}

	for _, t := range spec.Tools {
		locations, _ := json.Marshal(t.ParamLocations)
		input := t.InputSchema
		if len(input) == 0 {
			input = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO tools
			   (workspace_id, integration_id, name, description, enabled, method, path_template, input_schema, output_schema, param_locations, request_template)
			 VALUES ($1, $2, $3, $4, TRUE, $5, $6, $7, $8, $9, $10)`,
			workspaceID, integrationID, t.Name, t.Description, string(t.Method), t.PathTemplate,
			string(input), nullJSON(t.OutputSchema), string(locations), nullJSON(t.RequestTemplate),
		); err != nil {
			return 0, fmt.Errorf("store: insert tool %q: %w", t.Name, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(spec.Tools), nil
}

// nullJSON converts an empty raw message to a SQL NULL.
func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}
