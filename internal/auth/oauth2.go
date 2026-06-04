package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OAuth2ClientCredentials implements the OAuth2 client-credentials grant. It
// fetches an access token from the token endpoint and caches it until shortly
// before expiry, refreshing transparently. It is safe for concurrent use.
//
//	{
//	  "token_url":"https://id.example.com/oauth/token",
//	  "client_id":"abc",
//	  "client_secret":"secret",
//	  "scopes":["read","write"],
//	  "audience":"https://api.example.com"  // optional
//	}
type OAuth2ClientCredentials struct {
	TokenURL     string   `json:"token_url"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	Scopes       []string `json:"scopes,omitempty"`
	Audience     string   `json:"audience,omitempty"`

	client *http.Client

	mu          sync.Mutex
	cachedToken string
	expiresAt   time.Time
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

func (a *OAuth2ClientCredentials) Apply(ctx context.Context, req *http.Request) error {
	token, err := a.token(ctx)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

// token returns a valid cached token or fetches a new one.
func (a *OAuth2ClientCredentials) token(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// 30s safety margin so an in-flight request doesn't use a token that
	// expires mid-flight.
	if a.cachedToken != "" && time.Now().Before(a.expiresAt.Add(-30*time.Second)) {
		return a.cachedToken, nil
	}

	if a.TokenURL == "" || a.ClientID == "" {
		return "", fmt.Errorf("auth: oauth2 requires token_url and client_id")
	}

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", a.ClientID)
	form.Set("client_secret", a.ClientSecret)
	if len(a.Scopes) > 0 {
		form.Set("scope", strings.Join(a.Scopes, " "))
	}
	if a.Audience != "" {
		form.Set("audience", a.Audience)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("auth: oauth2 build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	client := a.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("auth: oauth2 token request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("auth: oauth2 token endpoint returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", fmt.Errorf("auth: oauth2 decode token response: %w", err)
	}
	if tr.AccessToken == "" {
		return "", fmt.Errorf("auth: oauth2 token response missing access_token")
	}

	a.cachedToken = tr.AccessToken
	ttl := time.Duration(tr.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour // sensible default when the server omits expires_in
	}
	a.expiresAt = time.Now().Add(ttl)
	return a.cachedToken, nil
}
