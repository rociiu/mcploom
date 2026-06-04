package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OAuth2AuthorizationCode implements the OAuth2 authorization-code grant with
// PKCE for public clients, token refresh, and per-user session management. It is
// safe for concurrent use; each user gets their own token set.
//
// Configuration:
//
//	{
//	  "token_url": "https://id.example.com/oauth/token",
//	  "auth_url":  "https://id.example.com/oauth/authorize",
//	  "client_id": "abc",
//	  "redirect_uri": "https://mcploom.app/callback",
//	  "scopes": ["read", "write"],
//	  "pkce": true
//	}
//
// Secrets (client_secret, refresh_token) are stored encrypted server-side.
type OAuth2AuthorizationCode struct {
	TokenURL     string   `json:"token_url"`
	AuthURL      string   `json:"auth_url"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret,omitempty"`
	RedirectURI  string   `json:"redirect_uri"`
	Scopes       []string `json:"scopes,omitempty"`
	PKCE         bool     `json:"pkce"`

	client *http.Client

	mu     sync.Mutex
	cache  map[string]*userToken // per-user in-process cache (L1)
	tokens TokenStore            // durable, cross-replica token store (L2)
}

// TokenStore persists per-user authorization-code tokens durably (encrypted, in
// the database) so they survive restarts and are shared across replicas. The
// in-process cache is only an optimization in front of it. When no store is set
// (e.g. unit tests) the provider falls back to the in-process cache alone.
type TokenStore interface {
	// Load returns the stored token for userID. ok is false when none exists.
	Load(ctx context.Context, userID string) (access, refresh string, expiresAt time.Time, ok bool, err error)
	// Save upserts the token set for userID.
	Save(ctx context.Context, userID, access, refresh string, expiresAt time.Time) error
}

// SetTokenStore attaches a durable token store. Called by the store layer after
// building the provider so the auth package stays free of persistence concerns.
func (a *OAuth2AuthorizationCode) SetTokenStore(ts TokenStore) {
	a.mu.Lock()
	a.tokens = ts
	a.mu.Unlock()
}

type userToken struct {
	accessToken  string
	refreshToken string
	expiresAt    time.Time
}

// Apply sets the Authorization header for the current user.
func (a *OAuth2AuthorizationCode) Apply(ctx context.Context, req *http.Request) error {
	if req.Header.Get("Authorization") != "" {
		return nil
	}
	uid := userIDFromContext(ctx)
	token, err := a.tokenForUser(ctx, uid)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

func (a *OAuth2AuthorizationCode) tokenForUser(ctx context.Context, uid string) (string, error) {
	if uid == "" {
		return "", fmt.Errorf("auth: authorization-code grant requires an end-user identity; this auth type is not usable on the unauthenticated MCP endpoint")
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	ut, ok := a.lookup(ctx, uid)
	if ok && time.Now().Before(ut.expiresAt.Add(-30*time.Second)) {
		return ut.accessToken, nil
	}
	if !ok || ut.refreshToken == "" {
		return "", fmt.Errorf("auth: no token for user %q; authorization required", uid)
	}
	return a.refresh(ctx, uid, ut.refreshToken)
}

// lookup returns the current token for uid, consulting the in-process cache
// first and then the durable store. Caller holds a.mu.
func (a *OAuth2AuthorizationCode) lookup(ctx context.Context, uid string) (*userToken, bool) {
	if ut, ok := a.cache[uid]; ok {
		return ut, true
	}
	if a.tokens == nil {
		return nil, false
	}
	access, refresh, expiresAt, ok, err := a.tokens.Load(ctx, uid)
	if err != nil || !ok {
		return nil, false
	}
	ut := &userToken{accessToken: access, refreshToken: refresh, expiresAt: expiresAt}
	if a.cache == nil {
		a.cache = make(map[string]*userToken)
	}
	a.cache[uid] = ut
	return ut, true
}

func (a *OAuth2AuthorizationCode) refresh(ctx context.Context, uid, refreshToken string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)

	resp, body, err := a.doToken(ctx, form)
	if err != nil {
		return "", err
	}
	if resp.StatusCode == 401 || resp.StatusCode == 400 {
		return "", fmt.Errorf("auth: refresh token rejected; re-authorization required")
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("auth: token refresh returned %d: %s", resp.StatusCode, string(body))
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", fmt.Errorf("auth: decode refresh response: %w", err)
	}
	// Some IdPs omit a fresh refresh_token on refresh; keep the existing one.
	if tr.RefreshToken == "" {
		tr.RefreshToken = refreshToken
	}
	a.storeToken(ctx, uid, tr)
	return tr.AccessToken, nil
}

func (a *OAuth2AuthorizationCode) doToken(ctx context.Context, form url.Values) (*http.Response, []byte, error) {
	// Client authentication: include client_id always, and client_secret for
	// confidential clients (public/PKCE clients leave it empty).
	form.Set("client_id", a.ClientID)
	if a.ClientSecret != "" {
		form.Set("client_secret", a.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, fmt.Errorf("auth: build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	client := a.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("auth: token request: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp, body, nil
}

// storeToken records a token set in the in-process cache and, when a durable
// store is attached, persists it. Caller holds a.mu.
func (a *OAuth2AuthorizationCode) storeToken(ctx context.Context, uid string, tr tokenResponse) {
	ttl := time.Duration(tr.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	expiresAt := time.Now().Add(ttl)
	if a.cache == nil {
		a.cache = make(map[string]*userToken)
	}
	a.cache[uid] = &userToken{
		accessToken:  tr.AccessToken,
		refreshToken: tr.RefreshToken,
		expiresAt:    expiresAt,
	}
	if a.tokens != nil {
		// Best-effort durable write; an error here only costs a re-auth later.
		_ = a.tokens.Save(ctx, uid, tr.AccessToken, tr.RefreshToken, expiresAt)
	}
}

// BuildAuthorizationURL constructs the authorization URL with optional PKCE.
// Returns the URL and the generated code_verifier (caller stores it for the
// token exchange).
func (a *OAuth2AuthorizationCode) BuildAuthorizationURL(state string) (authURL string, codeVerifier string, err error) {
	if a.AuthURL == "" {
		return "", "", fmt.Errorf("auth: auth_url is required")
	}

	params := url.Values{
		"response_type": {"code"},
		"client_id":     {a.ClientID},
		"redirect_uri":  {a.RedirectURI},
		"state":         {state},
	}
	if len(a.Scopes) > 0 {
		params.Set("scope", strings.Join(a.Scopes, " "))
	}

	if a.PKCE {
		cv, err := generateCodeVerifier()
		if err != nil {
			return "", "", fmt.Errorf("auth: pkce: %w", err)
		}
		codeVerifier = cv
		params.Set("code_challenge", generateCodeChallenge(cv))
		params.Set("code_challenge_method", "S256")
	}

	return a.AuthURL + "?" + params.Encode(), codeVerifier, nil
}

func generateCodeVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func generateCodeChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func userIDFromContext(ctx context.Context) string {
	if uid, ok := ctx.Value(userIDKey).(string); ok {
		return uid
	}
	return ""
}

// WithUserID tags a context with the authenticated end-user identity so the
// authorization-code provider can select that user's token at request time.
// The dashboard "Run Tool" path sets this; the unauthenticated MCP endpoint
// does not (authorization-code auth therefore isn't usable there).
func WithUserID(ctx context.Context, uid string) context.Context {
	return context.WithValue(ctx, userIDKey, uid)
}

type contextKey string

const userIDKey contextKey = "uid"

// ExchangeCode trades an authorization code for an access + refresh token set
// (using PKCE when configured) and persists it for uid. Called from the OAuth2
// callback handler once the IdP has redirected the user back with a code.
func (a *OAuth2AuthorizationCode) ExchangeCode(ctx context.Context, uid, code, codeVerifier string) error {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", a.RedirectURI)
	if a.PKCE && codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}

	resp, body, err := a.doToken(ctx, form)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("auth: token exchange returned %d: %s", resp.StatusCode, string(body))
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return fmt.Errorf("auth: decode token response: %w", err)
	}
	if tr.AccessToken == "" {
		return fmt.Errorf("auth: token response missing access_token")
	}

	a.mu.Lock()
	a.storeToken(ctx, uid, tr)
	a.mu.Unlock()
	return nil
}
