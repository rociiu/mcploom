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
	TokenURL    string   `json:"token_url"`
	AuthURL     string   `json:"auth_url"`
	ClientID    string   `json:"client_id"`
	RedirectURI string   `json:"redirect_uri"`
	Scopes      []string `json:"scopes,omitempty"`
	PKCE        bool     `json:"pkce"`

	client *http.Client

	mu     sync.Mutex
	scopes map[string]*userToken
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
	a.mu.Lock()
	defer a.mu.Unlock()

	if ut, ok := a.scopes[uid]; ok && time.Now().Before(ut.expiresAt.Add(-30*time.Second)) {
		return ut.accessToken, nil
	}

	ut, ok := a.scopes[uid]
	if !ok || ut.refreshToken == "" {
		return "", fmt.Errorf("auth: no cached token for user %q; authorization required", uid)
	}

	return a.refresh(ctx, uid, ut.refreshToken)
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
	a.storeToken(uid, tr)
	return tr.AccessToken, nil
}

func (a *OAuth2AuthorizationCode) doToken(ctx context.Context, form url.Values) (*http.Response, []byte, error) {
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

func (a *OAuth2AuthorizationCode) storeToken(uid string, tr tokenResponse) {
	if a.scopes == nil {
		a.scopes = make(map[string]*userToken)
	}
	ttl := time.Duration(tr.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	a.scopes[uid] = &userToken{
		accessToken:  tr.AccessToken,
		refreshToken: tr.RefreshToken,
		expiresAt:    time.Now().Add(ttl),
	}
}

// StoreToken saves a newly-acquired token for a user (called after the
// authorization-code exchange). Exposed so callers can provision tokens
// server-side after handling the OAuth2 callback.
func (a *OAuth2AuthorizationCode) StoreToken(uid, accessToken, refreshToken string, expiresInSec int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.scopes == nil {
		a.scopes = make(map[string]*userToken)
	}
	ttl := time.Duration(expiresInSec) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	a.scopes[uid] = &userToken{
		accessToken:  accessToken,
		refreshToken: refreshToken,
		expiresAt:    time.Now().Add(ttl),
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

type contextKey string

const userIDKey contextKey = "uid"

// ExchangeCode trades an authorization code for access + refresh tokens using PKCE.
func (a *OAuth2AuthorizationCode) ExchangeCode(ctx context.Context, code, codeVerifier string) (tokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", a.ClientID)
	form.Set("code", code)
	form.Set("redirect_uri", a.RedirectURI)
	if a.PKCE && codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}

	resp, body, err := a.doToken(ctx, form)
	if err != nil {
		return tokenResponse{}, err
	}
	if resp.StatusCode >= 300 {
		return tokenResponse{}, fmt.Errorf("auth: token exchange returned %d: %s", resp.StatusCode, string(body))
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return tokenResponse{}, fmt.Errorf("auth: decode token response: %w", err)
	}
	if tr.AccessToken == "" {
		return tokenResponse{}, fmt.Errorf("auth: token response missing access_token")
	}
	return tr, nil
}
