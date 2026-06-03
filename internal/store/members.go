package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/mcploom/mcploom/internal/domain"
)

// isUniqueViolation reports whether err is a Postgres unique-constraint error.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Errors specific to membership and invitation flows.
var (
	ErrConflict            = errors.New("store: conflict")
	ErrInviteExpired       = errors.New("store: invitation expired")
	ErrInviteEmailMismatch = errors.New("store: invitation is for a different email")
)

// GetMemberRole returns a user's role in a workspace, or ErrNotFound if the user
// is not a member. This is the authorization primitive for the dashboard API.
func (s *Store) GetMemberRole(ctx context.Context, workspaceID, userID uuid.UUID) (domain.Role, error) {
	var role domain.Role
	err := s.pool.QueryRow(ctx,
		`SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: get member role: %w", err)
	}
	return role, nil
}

// ListMembers returns a workspace's members, most-privileged first.
func (s *Store) ListMembers(ctx context.Context, workspaceID uuid.UUID) ([]domain.Member, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT m.user_id, u.email, u.name, m.role, m.created_at
		 FROM workspace_members m
		 JOIN users u ON u.id = m.user_id
		 WHERE m.workspace_id = $1
		 ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, m.created_at`,
		workspaceID)
	if err != nil {
		return nil, fmt.Errorf("store: list members: %w", err)
	}
	defer rows.Close()

	out := []domain.Member{}
	for rows.Next() {
		var m domain.Member
		if err := rows.Scan(&m.UserID, &m.Email, &m.Name, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CountOwners returns how many owners a workspace has (used to protect the last
// owner from removal/demotion).
func (s *Store) CountOwners(ctx context.Context, workspaceID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = $1 AND role = 'owner'`,
		workspaceID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: count owners: %w", err)
	}
	return n, nil
}

// UpdateMemberRole sets a member's role. Returns ErrNotFound if not a member.
func (s *Store) UpdateMemberRole(ctx context.Context, workspaceID, userID uuid.UUID, role domain.Role) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE workspace_members SET role = $3 WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID, role)
	if err != nil {
		return fmt.Errorf("store: update member role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RemoveMember removes a user from a workspace. Returns ErrNotFound if absent.
func (s *Store) RemoveMember(ctx context.Context, workspaceID, userID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID)
	if err != nil {
		return fmt.Errorf("store: remove member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteWorkspace deletes a workspace and all its resources (FK cascade).
func (s *Store) DeleteWorkspace(ctx context.Context, workspaceID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, workspaceID)
	if err != nil {
		return fmt.Errorf("store: delete workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Invitations -----------------------------------------------------------

func generateInviteToken() (token, hash string, err error) {
	b := make([]byte, 24)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	token = "inv_" + hex.EncodeToString(b)
	return token, hashKey(token), nil
}

// CreateInvitation creates a pending invitation and returns the one-time token.
// Returns ErrConflict if an unaccepted invite for the email already exists.
func (s *Store) CreateInvitation(ctx context.Context, workspaceID uuid.UUID, email string, role domain.Role, invitedBy uuid.UUID, ttl time.Duration) (string, domain.Invitation, error) {
	token, hash, err := generateInviteToken()
	if err != nil {
		return "", domain.Invitation{}, fmt.Errorf("store: generate invite token: %w", err)
	}
	email = strings.ToLower(strings.TrimSpace(email))
	var inv domain.Invitation
	err = s.pool.QueryRow(ctx,
		`INSERT INTO workspace_invitations (workspace_id, email, role, token_hash, invited_by, expires_at)
		 VALUES ($1, $2, $3, $4, $5, now() + $6::interval)
		 RETURNING id, workspace_id, email, role, invited_by, created_at, expires_at, accepted_at`,
		workspaceID, email, role, hash, invitedBy, fmt.Sprintf("%d seconds", int(ttl.Seconds())),
	).Scan(&inv.ID, &inv.WorkspaceID, &inv.Email, &inv.Role, &inv.InvitedBy, &inv.CreatedAt, &inv.ExpiresAt, &inv.AcceptedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return "", domain.Invitation{}, ErrConflict
		}
		return "", domain.Invitation{}, fmt.Errorf("store: create invitation: %w", err)
	}
	return token, inv, nil
}

// ListInvitations returns pending (unaccepted) invitations for a workspace.
func (s *Store) ListInvitations(ctx context.Context, workspaceID uuid.UUID) ([]domain.Invitation, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, email, role, invited_by, created_at, expires_at, accepted_at
		 FROM workspace_invitations
		 WHERE workspace_id = $1 AND accepted_at IS NULL
		 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("store: list invitations: %w", err)
	}
	defer rows.Close()

	out := []domain.Invitation{}
	for rows.Next() {
		var inv domain.Invitation
		if err := rows.Scan(&inv.ID, &inv.WorkspaceID, &inv.Email, &inv.Role, &inv.InvitedBy, &inv.CreatedAt, &inv.ExpiresAt, &inv.AcceptedAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// DeleteInvitation removes a pending invitation, scoped to its workspace.
func (s *Store) DeleteInvitation(ctx context.Context, workspaceID, invitationID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM workspace_invitations WHERE id = $1 AND workspace_id = $2`,
		invitationID, workspaceID)
	if err != nil {
		return fmt.Errorf("store: delete invitation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AcceptInvitation validates a token for the given user and adds membership in a
// single transaction. The user's email must match the invitation.
func (s *Store) AcceptInvitation(ctx context.Context, token string, userID uuid.UUID, userEmail string) (domain.Workspace, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Workspace{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var (
		invID       uuid.UUID
		workspaceID uuid.UUID
		email       string
		role        domain.Role
		expiresAt   time.Time
		acceptedAt  *time.Time
	)
	err = tx.QueryRow(ctx,
		`SELECT id, workspace_id, email, role, expires_at, accepted_at
		 FROM workspace_invitations WHERE token_hash = $1 FOR UPDATE`,
		hashKey(token)).Scan(&invID, &workspaceID, &email, &role, &expiresAt, &acceptedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Workspace{}, ErrNotFound
	}
	if err != nil {
		return domain.Workspace{}, fmt.Errorf("store: lookup invitation: %w", err)
	}
	if acceptedAt != nil {
		return domain.Workspace{}, ErrConflict
	}
	if time.Now().After(expiresAt) {
		return domain.Workspace{}, ErrInviteExpired
	}
	if !strings.EqualFold(email, strings.TrimSpace(userEmail)) {
		return domain.Workspace{}, ErrInviteEmailMismatch
	}

	if _, err = tx.Exec(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (workspace_id, user_id) DO NOTHING`,
		workspaceID, userID, role); err != nil {
		return domain.Workspace{}, fmt.Errorf("store: add membership: %w", err)
	}
	if _, err = tx.Exec(ctx,
		`UPDATE workspace_invitations SET accepted_at = now() WHERE id = $1`, invID); err != nil {
		return domain.Workspace{}, fmt.Errorf("store: mark invitation accepted: %w", err)
	}

	var ws domain.Workspace
	if err = tx.QueryRow(ctx,
		`SELECT id, name, slug, owner_id, created_at FROM workspaces WHERE id = $1`, workspaceID).
		Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.OwnerID, &ws.CreatedAt); err != nil {
		return domain.Workspace{}, fmt.Errorf("store: load workspace: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return domain.Workspace{}, err
	}
	return ws, nil
}
