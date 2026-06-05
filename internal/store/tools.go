package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/mcploom/mcploom/internal/auth"
	"github.com/mcploom/mcploom/internal/domain"
)

// pgxRowScanner is satisfied by both pgx.Row (from QueryRow) and pgx.Rows
// (from Query) so a single scan helper can work in both contexts.
type pgxRowScanner interface {
	Scan(dest ...any) error
}

const toolColumns = `id, workspace_id, integration_id, name, description, enabled,
	method, path_template, input_schema, output_schema, param_locations, request_template,
	COALESCE(tags,'{}'), COALESCE(tool_set,''), response_shape, retry, created_at, updated_at`

// scanTool reads a single tool from a row-like scanner.
func scanTool(row pgxRowScanner) (domain.Tool, error) {
	var (
		t          domain.Tool
		input      []byte
		output     []byte
		locations  []byte
		reqTmpl    []byte
		tags       []string
		respShape  []byte
		retryBytes []byte
	)
	err := row.Scan(
		&t.ID, &t.WorkspaceID, &t.IntegrationID, &t.Name, &t.Description, &t.Enabled,
		&t.Method, &t.PathTemplate, &input, &output, &locations, &reqTmpl,
		&tags, &t.ToolSet, &respShape, &retryBytes,
		&t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return domain.Tool{}, err
	}
	t.InputSchema = json.RawMessage(input)
	if len(output) > 0 {
		t.OutputSchema = json.RawMessage(output)
	}
	if len(reqTmpl) > 0 {
		t.RequestTemplate = json.RawMessage(reqTmpl)
	}
	if len(locations) > 0 {
		_ = json.Unmarshal(locations, &t.ParamLocations)
	}
	if t.ParamLocations == nil {
		t.ParamLocations = map[string]domain.ParamLocation{}
	}
	if len(tags) > 0 {
		t.Tags = tags
	}
	if len(respShape) > 0 {
		var rs domain.ResponseShape
		if err := json.Unmarshal(respShape, &rs); err == nil {
			t.ResponseShape = &rs
		}
	}
	if len(retryBytes) > 0 {
		var rc domain.RetryConfig
		if err := json.Unmarshal(retryBytes, &rc); err == nil {
			t.Retry = &rc
		}
	}
	return t, nil
}

// ListTools returns a page of tools in a workspace, ordered by name.
func (s *Store) ListTools(ctx context.Context, workspaceID uuid.UUID, search string, limit, offset int) ([]domain.Tool, error) {
	limit, offset = ClampPage(limit, offset)
	if search = strings.TrimSpace(search); search != "" {
		return s.queryTools(ctx,
			`SELECT `+toolColumns+` FROM tools WHERE workspace_id = $1 AND name ILIKE $2 ORDER BY name LIMIT $3 OFFSET $4`,
			workspaceID, "%"+escapeLike(search)+"%", limit, offset)
	}
	return s.queryTools(ctx,
		`SELECT `+toolColumns+` FROM tools WHERE workspace_id = $1 ORDER BY name LIMIT $2 OFFSET $3`,
		workspaceID, limit, offset)
}

// escapeLike escapes characters that are significant in a LIKE/ILIKE pattern so
// user-supplied search text matches literally. The default backslash escape
// character applies.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// ListEnabledTools returns enabled tools in a workspace (used by the runtime).
func (s *Store) ListEnabledTools(ctx context.Context, workspaceID uuid.UUID) ([]domain.Tool, error) {
	return s.queryTools(ctx,
		`SELECT `+toolColumns+` FROM tools WHERE workspace_id = $1 AND enabled = TRUE ORDER BY name`, workspaceID)
}

func (s *Store) queryTools(ctx context.Context, query string, args ...any) ([]domain.Tool, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: list tools: %w", err)
	}
	defer rows.Close()

	// Return a non-nil slice so empty results marshal to [] rather than null.
	out := []domain.Tool{}
	for rows.Next() {
		t, err := scanTool(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTool returns one tool scoped to its workspace.
func (s *Store) GetTool(ctx context.Context, workspaceID, toolID uuid.UUID) (domain.Tool, error) {
	t, err := scanTool(s.pool.QueryRow(ctx,
		`SELECT `+toolColumns+` FROM tools WHERE id = $1 AND workspace_id = $2`, toolID, workspaceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tool{}, ErrNotFound
	}
	if err != nil {
		return domain.Tool{}, fmt.Errorf("store: get tool: %w", err)
	}
	return t, nil
}

// ToolUpdate carries the mutable fields of a tool. Nil fields are left
// unchanged.
type ToolUpdate struct {
	Name          *string
	Description   *string
	Enabled       *bool
	Tags          *[]string
	ToolSet       *string
	ResponseShape *domain.ResponseShape
	Retry         *domain.RetryConfig
}

// UpdateTool applies a partial update to a tool, scoped to its workspace.
func (s *Store) UpdateTool(ctx context.Context, workspaceID, toolID uuid.UUID, upd ToolUpdate) (domain.Tool, error) {
	q := `UPDATE tools SET
		    name           = COALESCE($3, name),
		    description    = COALESCE($4, description),
		    enabled        = COALESCE($5, enabled),
		    tags           = COALESCE($6, tags),
		    tool_set       = COALESCE($7, tool_set),
		    response_shape = COALESCE($8, response_shape),
		    retry          = COALESCE($9, retry),
		    updated_at     = now()
		 WHERE id = $1 AND workspace_id = $2
		 RETURNING ` + toolColumns

	var tags any
	if upd.Tags != nil {
		tags = *upd.Tags
	}
	var respShape any
	if upd.ResponseShape != nil {
		jb, _ := json.Marshal(upd.ResponseShape)
		respShape = string(jb)
	}
	var retry any
	if upd.Retry != nil {
		jb, _ := json.Marshal(upd.Retry)
		retry = string(jb)
	}

	t, err := scanTool(s.pool.QueryRow(ctx, q,
		toolID, workspaceID,
		upd.Name, upd.Description, upd.Enabled,
		tags, upd.ToolSet, respShape, retry,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tool{}, ErrNotFound
	}
	if err != nil {
		return domain.Tool{}, fmt.Errorf("store: update tool: %w", err)
	}
	return t, nil
}

// DeleteTool removes a tool scoped to its workspace. Returns ErrNotFound if no
// matching tool exists in the workspace.
func (s *Store) DeleteTool(ctx context.Context, workspaceID, toolID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM tools WHERE id = $1 AND workspace_id = $2`,
		toolID, workspaceID)
	if err != nil {
		return fmt.Errorf("store: delete tool: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- mcp.ToolSource implementation -----------------------------------------

// ResolveExecution returns the upstream base URL and a ready auth provider for
// a tool. It decrypts the integration's auth profile server-side; secrets never
// leave this method.
func (s *Store) ResolveExecution(ctx context.Context, tool domain.Tool) (string, auth.AuthProvider, error) {
	integration, err := s.GetIntegration(ctx, tool.WorkspaceID, tool.IntegrationID)
	if err != nil {
		return "", nil, err
	}
	typ, encrypted, version, err := s.authProfileMeta(ctx, tool.IntegrationID)
	if err != nil {
		return "", nil, err
	}

	// Reuse a previously-built provider when the auth profile is unchanged. This
	// is what keeps OAuth2 client-credentials tokens cached across invocations
	// (instead of re-fetching from the IdP and re-decrypting secrets every
	// call). The updated_at version self-corrects across replicas.
	s.providerMu.Lock()
	if e, ok := s.providerCache[tool.IntegrationID]; ok && e.version.Equal(version) {
		p := e.provider
		s.providerMu.Unlock()
		return integration.BaseURL, p, nil
	}
	s.providerMu.Unlock()

	provider, err := s.buildProvider(typ, encrypted, tool.WorkspaceID, tool.IntegrationID)
	if err != nil {
		return "", nil, err
	}

	s.providerMu.Lock()
	s.providerCache[tool.IntegrationID] = cachedProvider{version: version, provider: provider}
	s.providerMu.Unlock()
	return integration.BaseURL, provider, nil
}

// buildProvider decrypts the auth config and constructs an AuthProvider. For the
// authorization-code grant it also attaches the durable per-user token store so
// the provider can load/refresh tokens. It does not touch the provider cache.
func (s *Store) buildProvider(typ domain.AuthType, encrypted string, workspaceID, integrationID uuid.UUID) (auth.AuthProvider, error) {
	var config []byte
	if encrypted != "" {
		plain, derr := s.cipher.Decrypt(encrypted)
		if derr != nil {
			return nil, fmt.Errorf("store: decrypt auth config: %w", derr)
		}
		config = plain
	}
	provider, err := auth.Build(typ, config)
	if err != nil {
		return nil, fmt.Errorf("store: build auth provider: %w", err)
	}
	if ac, ok := provider.(*auth.OAuth2AuthorizationCode); ok {
		ac.SetTokenStore(&oauthTokenStore{s: s, workspaceID: workspaceID, integrationID: integrationID})
	}
	return provider, nil
}

// RecordInvocation persists analytics for a completed tool call. It is
// best-effort: the runtime ignores the error so analytics never break a call.
func (s *Store) RecordInvocation(ctx context.Context, inv domain.ToolInvocation) {
	// Nil UUIDs map to SQL NULL (tool/key/integration may be absent or deleted).
	nilable := func(id uuid.UUID) any {
		if id == uuid.Nil {
			return nil
		}
		return id
	}
	_, _ = s.pool.Exec(ctx,
		`INSERT INTO tool_invocations
		   (workspace_id, tool_id, tool_name, status_code, success, latency_ms, error, key_id, integration_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		inv.WorkspaceID, nilable(inv.ToolID), inv.ToolName, inv.StatusCode, inv.Success, inv.LatencyMS, inv.Error,
		nilable(inv.KeyID), nilable(inv.IntegrationID))
}
