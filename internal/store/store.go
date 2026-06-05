// Package store is MCPLoom's persistence layer. It wraps a pgx connection pool
// and exposes workspace-scoped repository methods.
//
// Tenancy invariant: every method that touches a workspace-owned resource takes
// a workspaceID and includes it in the WHERE clause. There is intentionally no
// "get tool by id" without a workspace filter, which makes cross-tenant access
// structurally difficult rather than merely discouraged.
package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mcploom/mcploom/internal/auth"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/mcploom/mcploom/internal/secrets"
)

// ErrNotFound is returned when a scoped lookup matches no row.
var ErrNotFound = errors.New("store: not found")

// DefaultPageLimit and MaxPageLimit bound list-endpoint page sizes.
const (
	DefaultPageLimit = 100
	MaxPageLimit     = 500
)

// ClampPage normalizes limit/offset for paginated queries.
func ClampPage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = DefaultPageLimit
	}
	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// cachedProvider is a built auth provider plus the auth-profile version
// (updated_at) it was built from, so it can be reused across invocations and
// rebuilt only when the profile changes.
type cachedProvider struct {
	version  time.Time
	provider auth.AuthProvider
}

// Store provides access to all persistence operations.
type Store struct {
	pool   *pgxpool.Pool
	cipher *secrets.Cipher

	// providerCache reuses outbound auth providers per integration so that, for
	// example, OAuth2 client-credentials tokens are cached across tool calls
	// instead of being re-fetched on every invocation.
	providerMu    sync.Mutex
	providerCache map[uuid.UUID]cachedProvider
}

// New connects to Postgres and returns a Store. The cipher is used to encrypt
// and decrypt auth-profile configuration.
func New(ctx context.Context, databaseURL string, cipher *secrets.Cipher) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("store: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: ping: %w", err)
	}
	return &Store{pool: pool, cipher: cipher, providerCache: make(map[uuid.UUID]cachedProvider)}, nil
}

// Pool exposes the underlying pool (used by Migrate and health checks).
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// Close releases all database resources.
func (s *Store) Close() { s.pool.Close() }

// --- Users -----------------------------------------------------------------

// CreateUser inserts a new user and returns it.
func (s *Store) CreateUser(ctx context.Context, email, name, passwordHash string) (domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash)
		 VALUES ($1, $2, $3)
		 RETURNING id, email, name, password_hash, created_at, updated_at`,
		email, name, passwordHash,
	).Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return domain.User{}, fmt.Errorf("store: create user: %w", err)
	}
	return u, nil
}

// GetUserByEmail looks up a user by email (used for login).
func (s *Store) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	return s.scanUser(ctx,
		`SELECT id, email, name, password_hash, created_at, updated_at
		 FROM users WHERE email = $1`, email)
}

// GetUserByID looks up a user by id (used for token refresh / "me").
func (s *Store) GetUserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return s.scanUser(ctx,
		`SELECT id, email, name, password_hash, created_at, updated_at
		 FROM users WHERE id = $1`, id)
}

func (s *Store) scanUser(ctx context.Context, query string, args ...any) (domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx, query, args...).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("store: get user: %w", err)
	}
	return u, nil
}

// --- Workspaces ------------------------------------------------------------

// CreateWorkspace creates a workspace, adds the owner as a member, and
// provisions its MCP endpoint — all in one transaction.
func (s *Store) CreateWorkspace(ctx context.Context, name, slug string, ownerID uuid.UUID, publicID string) (domain.Workspace, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Workspace{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var ws domain.Workspace
	err = tx.QueryRow(ctx,
		`INSERT INTO workspaces (name, slug, owner_id)
		 VALUES ($1, $2, $3)
		 RETURNING id, name, slug, owner_id, created_at`,
		name, slug, ownerID,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.OwnerID, &ws.CreatedAt)
	if err != nil {
		return domain.Workspace{}, fmt.Errorf("store: create workspace: %w", err)
	}

	if _, err = tx.Exec(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner')`,
		ws.ID, ownerID); err != nil {
		return domain.Workspace{}, fmt.Errorf("store: add owner membership: %w", err)
	}

	if _, err = tx.Exec(ctx,
		`INSERT INTO mcp_endpoints (workspace_id, public_id, enabled) VALUES ($1, $2, TRUE)`,
		ws.ID, publicID); err != nil {
		return domain.Workspace{}, fmt.Errorf("store: provision endpoint: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return domain.Workspace{}, err
	}
	return ws, nil
}

// ListWorkspacesForUser returns every workspace the user is a member of.
func (s *Store) ListWorkspacesForUser(ctx context.Context, userID uuid.UUID) ([]domain.Workspace, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT w.id, w.name, w.slug, w.owner_id, w.created_at
		 FROM workspaces w
		 JOIN workspace_members m ON m.workspace_id = w.id
		 WHERE m.user_id = $1
		 ORDER BY w.created_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: list workspaces: %w", err)
	}
	defer rows.Close()

	var out []domain.Workspace
	for rows.Next() {
		var w domain.Workspace
		if err := rows.Scan(&w.ID, &w.Name, &w.Slug, &w.OwnerID, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetWorkspaceBySlug returns a workspace by its human-readable slug.
func (s *Store) GetWorkspaceBySlug(ctx context.Context, slug string) (domain.Workspace, error) {
	var w domain.Workspace
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, slug, owner_id, created_at FROM workspaces WHERE slug = $1`, slug).
		Scan(&w.ID, &w.Name, &w.Slug, &w.OwnerID, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Workspace{}, ErrNotFound
	}
	if err != nil {
		return domain.Workspace{}, fmt.Errorf("store: get workspace: %w", err)
	}
	return w, nil
}

// GetWorkspaceByEndpointPublicID returns the workspace behind an opaque public
// MCP endpoint id. It has no membership check because it is used by the public
// MCP surface, which authorizes via endpoint keys/OAuth after routing.
func (s *Store) GetWorkspaceByEndpointPublicID(ctx context.Context, publicID string) (domain.Workspace, error) {
	var w domain.Workspace
	err := s.pool.QueryRow(ctx,
		`SELECT w.id, w.name, w.slug, w.owner_id, w.created_at
		 FROM workspaces w
		 JOIN mcp_endpoints e ON e.workspace_id = w.id
		 WHERE e.public_id = $1`, publicID).
		Scan(&w.ID, &w.Name, &w.Slug, &w.OwnerID, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Workspace{}, ErrNotFound
	}
	if err != nil {
		return domain.Workspace{}, fmt.Errorf("store: get workspace by endpoint: %w", err)
	}
	return w, nil
}

// GetWorkspaceByID returns a workspace by id (used after membership has already
// been verified by middleware).
func (s *Store) GetWorkspaceByID(ctx context.Context, id uuid.UUID) (domain.Workspace, error) {
	var w domain.Workspace
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, slug, owner_id, created_at FROM workspaces WHERE id = $1`, id).
		Scan(&w.ID, &w.Name, &w.Slug, &w.OwnerID, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Workspace{}, ErrNotFound
	}
	if err != nil {
		return domain.Workspace{}, fmt.Errorf("store: get workspace: %w", err)
	}
	return w, nil
}

// IsMember reports whether a user may access a workspace. This is the
// authorization primitive used by the workspace-scoping middleware.
func (s *Store) IsMember(ctx context.Context, workspaceID, userID uuid.UUID) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2)`,
		workspaceID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("store: check membership: %w", err)
	}
	return exists, nil
}

// EndpointForWorkspace returns the MCP endpoint provisioned for a workspace.
func (s *Store) EndpointForWorkspace(ctx context.Context, workspaceID uuid.UUID) (domain.MCPEndpoint, error) {
	var e domain.MCPEndpoint
	err := s.pool.QueryRow(ctx,
		`SELECT id, workspace_id, public_id, enabled, created_at
		 FROM mcp_endpoints WHERE workspace_id = $1`, workspaceID).
		Scan(&e.ID, &e.WorkspaceID, &e.PublicID, &e.Enabled, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.MCPEndpoint{}, ErrNotFound
	}
	if err != nil {
		return domain.MCPEndpoint{}, fmt.Errorf("store: get endpoint: %w", err)
	}
	return e, nil
}

// SetEndpointEnabled toggles a workspace's MCP endpoint on or off and returns
// the updated endpoint. Returns ErrNotFound if the workspace has no endpoint.
func (s *Store) SetEndpointEnabled(ctx context.Context, workspaceID uuid.UUID, enabled bool) (domain.MCPEndpoint, error) {
	var e domain.MCPEndpoint
	err := s.pool.QueryRow(ctx,
		`UPDATE mcp_endpoints SET enabled = $2
		 WHERE workspace_id = $1
		 RETURNING id, workspace_id, public_id, enabled, created_at`,
		workspaceID, enabled).
		Scan(&e.ID, &e.WorkspaceID, &e.PublicID, &e.Enabled, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.MCPEndpoint{}, ErrNotFound
	}
	if err != nil {
		return domain.MCPEndpoint{}, fmt.Errorf("store: set endpoint enabled: %w", err)
	}
	return e, nil
}
