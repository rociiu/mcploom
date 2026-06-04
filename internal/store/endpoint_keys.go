package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/mcploom/mcploom/internal/domain"
)

// keyPrefixLen is how many leading characters of a key are stored/displayed as
// a non-secret identifier (e.g. "mlk_3f9a1b2c").
const keyPrefixLen = 12

// generateKey returns a fresh plaintext key, its display prefix, and its hash.
func generateKey() (plain, prefix, hash string, err error) {
	b := make([]byte, 20)
	if _, err = rand.Read(b); err != nil {
		return "", "", "", err
	}
	plain = "mlk_" + hex.EncodeToString(b) // mlk_ + 40 hex chars
	return plain, plain[:keyPrefixLen], hashKey(plain), nil
}

// hashKey returns the hex SHA-256 of a key. Keys are high-entropy random tokens,
// so a fast cryptographic hash (not bcrypt) is the right tool.
func hashKey(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

const endpointKeyColumns = `id, workspace_id, name, key_prefix, created_at, last_used_at, revoked_at`

func scanEndpointKey(row pgx.Row) (domain.EndpointKey, error) {
	var k domain.EndpointKey
	err := row.Scan(&k.ID, &k.WorkspaceID, &k.Name, &k.Prefix, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	return k, err
}

// CreateEndpointKey generates and stores a new key for a workspace, returning
// the plaintext (shown to the user once) and the persisted record.
func (s *Store) CreateEndpointKey(ctx context.Context, workspaceID uuid.UUID, name string) (string, domain.EndpointKey, error) {
	plain, prefix, hash, err := generateKey()
	if err != nil {
		return "", domain.EndpointKey{}, fmt.Errorf("store: generate key: %w", err)
	}
	key, err := scanEndpointKey(s.pool.QueryRow(ctx,
		`INSERT INTO mcp_endpoint_keys (workspace_id, name, key_prefix, key_hash)
		 VALUES ($1, $2, $3, $4)
		 RETURNING `+endpointKeyColumns,
		workspaceID, name, prefix, hash))
	if err != nil {
		return "", domain.EndpointKey{}, fmt.Errorf("store: create endpoint key: %w", err)
	}
	return plain, key, nil
}

// ListEndpointKeys returns a workspace's keys (active and revoked), newest first.
func (s *Store) ListEndpointKeys(ctx context.Context, workspaceID uuid.UUID) ([]domain.EndpointKey, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+endpointKeyColumns+`
		 FROM mcp_endpoint_keys WHERE workspace_id = $1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("store: list endpoint keys: %w", err)
	}
	defer rows.Close()

	out := []domain.EndpointKey{}
	for rows.Next() {
		k, err := scanEndpointKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeEndpointKey marks a key revoked, scoped to its workspace. Returns
// ErrNotFound if no matching active key exists.
func (s *Store) RevokeEndpointKey(ctx context.Context, workspaceID, keyID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE mcp_endpoint_keys SET revoked_at = now()
		 WHERE id = $1 AND workspace_id = $2 AND revoked_at IS NULL`,
		keyID, workspaceID)
	if err != nil {
		return fmt.Errorf("store: revoke endpoint key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// HasActiveEndpointKeys reports whether a workspace has at least one active key.
func (s *Store) HasActiveEndpointKeys(ctx context.Context, workspaceID uuid.UUID) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM mcp_endpoint_keys WHERE workspace_id = $1 AND revoked_at IS NULL)`,
		workspaceID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("store: check active keys: %w", err)
	}
	return exists, nil
}

// ValidateEndpointKey reports whether plain matches an active key for the
// workspace, bumping its last_used_at as a side effect. Returns the matched
// key's ID on success.
func (s *Store) ValidateEndpointKey(ctx context.Context, workspaceID uuid.UUID, plain string) (uuid.UUID, error) {
	var keyID uuid.UUID
	err := s.pool.QueryRow(ctx,
		`UPDATE mcp_endpoint_keys SET last_used_at = now()
		 WHERE workspace_id = $1 AND key_hash = $2 AND revoked_at IS NULL
		 RETURNING id`,
		workspaceID, hashKey(plain)).Scan(&keyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("store: validate endpoint key: %w", err)
	}
	return keyID, nil
}
