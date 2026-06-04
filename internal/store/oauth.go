package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/mcploom/mcploom/internal/auth"
)

// oauthStateTTL bounds how long an authorization round-trip may take before the
// stored PKCE/state row is considered expired.
const oauthStateTTL = 10 * time.Minute

// oauthTokenStore adapts the store to the auth.TokenStore interface for one
// integration. The auth package stays ignorant of persistence; this adapter
// encrypts/decrypts and scopes every access by workspace + integration.
type oauthTokenStore struct {
	s             *Store
	workspaceID   uuid.UUID
	integrationID uuid.UUID
}

type oauthTokenBlob struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func (a *oauthTokenStore) Load(ctx context.Context, userID string) (string, string, time.Time, bool, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return "", "", time.Time{}, false, nil
	}
	return a.s.loadOAuthToken(ctx, a.integrationID, uid)
}

func (a *oauthTokenStore) Save(ctx context.Context, userID, access, refresh string, expiresAt time.Time) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("store: oauth token: invalid user id: %w", err)
	}
	return a.s.saveOAuthToken(ctx, a.workspaceID, a.integrationID, uid, access, refresh, expiresAt)
}

func (s *Store) saveOAuthToken(ctx context.Context, workspaceID, integrationID, userID uuid.UUID, access, refresh string, expiresAt time.Time) error {
	blob, err := json.Marshal(oauthTokenBlob{AccessToken: access, RefreshToken: refresh})
	if err != nil {
		return fmt.Errorf("store: marshal oauth token: %w", err)
	}
	enc, err := s.cipher.Encrypt(blob)
	if err != nil {
		return fmt.Errorf("store: encrypt oauth token: %w", err)
	}
	var exp any
	if !expiresAt.IsZero() {
		exp = expiresAt.UTC()
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO oauth_tokens (workspace_id, integration_id, user_id, token_encrypted, expires_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (integration_id, user_id)
		 DO UPDATE SET token_encrypted = EXCLUDED.token_encrypted,
		               expires_at = EXCLUDED.expires_at,
		               updated_at = now()`,
		workspaceID, integrationID, userID, enc, exp)
	if err != nil {
		return fmt.Errorf("store: save oauth token: %w", err)
	}
	return nil
}

func (s *Store) loadOAuthToken(ctx context.Context, integrationID, userID uuid.UUID) (string, string, time.Time, bool, error) {
	var (
		enc string
		exp *time.Time
	)
	err := s.pool.QueryRow(ctx,
		`SELECT token_encrypted, expires_at FROM oauth_tokens
		 WHERE integration_id = $1 AND user_id = $2`,
		integrationID, userID).Scan(&enc, &exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", time.Time{}, false, nil
	}
	if err != nil {
		return "", "", time.Time{}, false, fmt.Errorf("store: load oauth token: %w", err)
	}
	plain, err := s.cipher.Decrypt(enc)
	if err != nil {
		return "", "", time.Time{}, false, fmt.Errorf("store: decrypt oauth token: %w", err)
	}
	var blob oauthTokenBlob
	if err := json.Unmarshal(plain, &blob); err != nil {
		return "", "", time.Time{}, false, fmt.Errorf("store: decode oauth token: %w", err)
	}
	var expiresAt time.Time
	if exp != nil {
		expiresAt = *exp
	}
	return blob.AccessToken, blob.RefreshToken, expiresAt, true, nil
}

// DeleteOAuthToken removes a user's stored token for an integration (used to
// disconnect an account). It is workspace-scoped and evicts the cached provider.
func (s *Store) DeleteOAuthToken(ctx context.Context, workspaceID, integrationID, userID uuid.UUID) error {
	if _, err := s.GetIntegration(ctx, workspaceID, integrationID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx,
		`DELETE FROM oauth_tokens WHERE integration_id = $1 AND user_id = $2 AND workspace_id = $3`,
		integrationID, userID, workspaceID)
	if err != nil {
		return fmt.Errorf("store: delete oauth token: %w", err)
	}
	s.invalidateProvider(integrationID)
	return nil
}

// HasOAuthToken reports whether the user has a stored token for the integration
// (used by the dashboard to show connected/disconnected state). No secret leaks.
func (s *Store) HasOAuthToken(ctx context.Context, workspaceID, integrationID, userID uuid.UUID) (bool, error) {
	if _, err := s.GetIntegration(ctx, workspaceID, integrationID); err != nil {
		return false, err
	}
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM oauth_tokens
		 WHERE integration_id = $1 AND user_id = $2 AND workspace_id = $3)`,
		integrationID, userID, workspaceID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("store: check oauth token: %w", err)
	}
	return exists, nil
}

func (s *Store) invalidateProvider(integrationID uuid.UUID) {
	s.providerMu.Lock()
	delete(s.providerCache, integrationID)
	s.providerMu.Unlock()
}

// --- Authorization round-trip (authorize -> callback) ----------------------

// OAuthAuthorizationURL builds the IdP authorization URL for an integration and
// persists the state (with the PKCE code_verifier and originating user) so the
// callback can complete the exchange. Returns the URL the user must visit.
func (s *Store) OAuthAuthorizationURL(ctx context.Context, workspaceID, integrationID, userID uuid.UUID, redirectTo string) (string, error) {
	if _, err := s.GetIntegration(ctx, workspaceID, integrationID); err != nil {
		return "", err
	}
	ac, err := s.authCodeProvider(ctx, workspaceID, integrationID)
	if err != nil {
		return "", err
	}
	state, err := randomState()
	if err != nil {
		return "", err
	}
	authURL, verifier, err := ac.BuildAuthorizationURL(state)
	if err != nil {
		return "", fmt.Errorf("store: build authorization url: %w", err)
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO oauth_states (state, workspace_id, integration_id, user_id, code_verifier, redirect_to, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		state, workspaceID, integrationID, userID, verifier, redirectTo, time.Now().Add(oauthStateTTL).UTC())
	if err != nil {
		return "", fmt.Errorf("store: save oauth state: %w", err)
	}
	return authURL, nil
}

// CompleteOAuthCallback consumes a state row, exchanges the authorization code
// for tokens, and persists them for the originating user. Returns the
// redirect_to URL captured at authorize time (may be empty).
func (s *Store) CompleteOAuthCallback(ctx context.Context, state, code string) (redirectTo string, err error) {
	var (
		workspaceID, integrationID, userID uuid.UUID
		verifier                           string
		expiresAt                          time.Time
	)
	// Single-use: delete on read.
	err = s.pool.QueryRow(ctx,
		`DELETE FROM oauth_states WHERE state = $1
		 RETURNING workspace_id, integration_id, user_id, code_verifier, redirect_to, expires_at`,
		state).Scan(&workspaceID, &integrationID, &userID, &verifier, &redirectTo, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("store: unknown or already-used oauth state")
	}
	if err != nil {
		return "", fmt.Errorf("store: consume oauth state: %w", err)
	}
	if time.Now().After(expiresAt) {
		return "", fmt.Errorf("store: oauth state expired; please retry authorization")
	}

	ac, err := s.authCodeProvider(ctx, workspaceID, integrationID)
	if err != nil {
		return "", err
	}
	ac.SetTokenStore(&oauthTokenStore{s: s, workspaceID: workspaceID, integrationID: integrationID})
	if err := ac.ExchangeCode(ctx, userID.String(), code, verifier); err != nil {
		return "", err
	}
	// A new authorization supersedes any cached execution provider's token.
	s.invalidateProvider(integrationID)
	return redirectTo, nil
}

// authCodeProvider builds the integration's auth provider and asserts it is an
// authorization-code provider (the only type these endpoints make sense for).
func (s *Store) authCodeProvider(ctx context.Context, workspaceID, integrationID uuid.UUID) (*auth.OAuth2AuthorizationCode, error) {
	typ, encrypted, _, err := s.authProfileMeta(ctx, integrationID)
	if err != nil {
		return nil, err
	}
	provider, err := s.buildProvider(typ, encrypted, workspaceID, integrationID)
	if err != nil {
		return nil, err
	}
	ac, ok := provider.(*auth.OAuth2AuthorizationCode)
	if !ok {
		return nil, fmt.Errorf("store: integration is not configured for the authorization-code grant")
	}
	return ac, nil
}

func randomState() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("store: generate state: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
