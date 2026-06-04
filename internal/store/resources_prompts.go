package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/mcploom/mcploom/internal/domain"
)

const resourceColumns = `id, workspace_id, name, description, uri, mime_type, args_schema, content, created_at, updated_at`

func scanResource(row pgx.Row) (domain.Resource, error) {
	var r domain.Resource
	var mimeType, argsSchema, content []byte
	err := row.Scan(
		&r.ID, &r.WorkspaceID, &r.Name, &r.Description, &r.URI,
		&mimeType, &argsSchema, &content,
		&r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return domain.Resource{}, err
	}
	r.MIMEType = string(mimeType)
	if len(argsSchema) > 0 {
		r.ArgsSchema = json.RawMessage(argsSchema)
	}
	if len(content) > 0 {
		r.Content = json.RawMessage(content)
	}
	return r, nil
}

func scanResources(rows []domain.Resource, err error) ([]domain.Resource, error) {
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []domain.Resource{}, nil
	}
	return rows, nil
}

func (s *Store) ListResources(ctx context.Context, workspaceID uuid.UUID) ([]domain.Resource, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+resourceColumns+` FROM resources WHERE workspace_id = $1 ORDER BY name`,
		workspaceID,
	)
	if err != nil {
		return nil, fmt.Errorf("store: list resources: %w", err)
	}
	defer rows.Close()

	out := []domain.Resource{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetResource(ctx context.Context, workspaceID uuid.UUID, resourceID uuid.UUID) (domain.Resource, error) {
	r, err := scanResource(s.pool.QueryRow(ctx,
		`SELECT `+resourceColumns+` FROM resources WHERE id = $1 AND workspace_id = $2`,
		resourceID, workspaceID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Resource{}, ErrNotFound
	}
	return r, err
}

func (s *Store) CreateResource(ctx context.Context, r domain.Resource) (domain.Resource, error) {
	var mimeType, argsSchema, content []byte
	if r.MIMEType != "" {
		mimeType = []byte(r.MIMEType)
	}
	if r.ArgsSchema != nil {
		argsSchema = r.ArgsSchema
	}
	if r.Content != nil {
		content = r.Content
	}
	return scanResource(s.pool.QueryRow(ctx,
		`INSERT INTO resources (workspace_id, name, description, uri, mime_type, args_schema, content)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING `+resourceColumns,
		r.WorkspaceID, r.Name, r.Description, r.URI, mimeType, argsSchema, content,
	))
}

func (s *Store) DeleteResource(ctx context.Context, workspaceID, resourceID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM resources WHERE id = $1 AND workspace_id = $2`,
		resourceID, workspaceID,
	)
	if err != nil {
		return fmt.Errorf("store: delete resource: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const promptColumns = `id, workspace_id, name, description, messages, args_schema, created_at, updated_at`

func scanPrompt(row pgx.Row) (domain.Prompt, error) {
	var p domain.Prompt
	var msgs, argsSchema []byte
	err := row.Scan(
		&p.ID, &p.WorkspaceID, &p.Name, &p.Description,
		&msgs, &argsSchema,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return domain.Prompt{}, err
	}
	if len(msgs) > 0 {
		var messages []domain.PromptMessage
		if err := json.Unmarshal(msgs, &messages); err == nil {
			p.Messages = messages
		}
	}
	if len(argsSchema) > 0 {
		p.ArgsSchema = json.RawMessage(argsSchema)
	}
	return p, nil
}

func (s *Store) ListPrompts(ctx context.Context, workspaceID uuid.UUID) ([]domain.Prompt, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+promptColumns+` FROM prompts WHERE workspace_id = $1 ORDER BY name`,
		workspaceID,
	)
	if err != nil {
		return nil, fmt.Errorf("store: list prompts: %w", err)
	}
	defer rows.Close()

	out := []domain.Prompt{}
	for rows.Next() {
		p, err := scanPrompt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPrompt(ctx context.Context, workspaceID uuid.UUID, promptID uuid.UUID) (domain.Prompt, error) {
	p, err := scanPrompt(s.pool.QueryRow(ctx,
		`SELECT `+promptColumns+` FROM prompts WHERE id = $1 AND workspace_id = $2`,
		promptID, workspaceID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Prompt{}, ErrNotFound
	}
	return p, err
}

func (s *Store) CreatePrompt(ctx context.Context, p domain.Prompt) (domain.Prompt, error) {
	msgs, _ := json.Marshal(p.Messages)
	var argsSchema []byte
	if p.ArgsSchema != nil {
		argsSchema = p.ArgsSchema
	}
	return scanPrompt(s.pool.QueryRow(ctx,
		`INSERT INTO prompts (workspace_id, name, description, messages, args_schema)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+promptColumns,
		p.WorkspaceID, p.Name, p.Description, msgs, argsSchema,
	))
}

func (s *Store) DeletePrompt(ctx context.Context, workspaceID, promptID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM prompts WHERE id = $1 AND workspace_id = $2`,
		promptID, workspaceID,
	)
	if err != nil {
		return fmt.Errorf("store: delete prompt: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
