package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mcploom/mcploom/internal/domain"
)

func newReq(t *testing.T) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "https://api.example.com/v1/users?page=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestAPIKeyHeader(t *testing.T) {
	p, err := Build(domain.AuthAPIKey, json.RawMessage(`{"key":"X-API-Key","value":"k123","in":"header"}`))
	if err != nil {
		t.Fatal(err)
	}
	req := newReq(t)
	if err := p.Apply(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("X-API-Key"); got != "k123" {
		t.Fatalf("header = %q, want k123", got)
	}
}

func TestAPIKeyQuery(t *testing.T) {
	p, _ := Build(domain.AuthAPIKey, json.RawMessage(`{"key":"api_key","value":"k123","in":"query"}`))
	req := newReq(t)
	if err := p.Apply(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if got := req.URL.Query().Get("api_key"); got != "k123" {
		t.Fatalf("query api_key = %q, want k123", got)
	}
	if got := req.URL.Query().Get("page"); got != "1" {
		t.Fatalf("existing query param clobbered: page = %q", got)
	}
}

func TestBearer(t *testing.T) {
	p, _ := Build(domain.AuthBearer, json.RawMessage(`{"token":"tok"}`))
	req := newReq(t)
	_ = p.Apply(context.Background(), req)
	if got := req.Header.Get("Authorization"); got != "Bearer tok" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestBasic(t *testing.T) {
	p, _ := Build(domain.AuthBasic, json.RawMessage(`{"username":"u","password":"p"}`))
	req := newReq(t)
	_ = p.Apply(context.Background(), req)
	user, pass, ok := req.BasicAuth()
	if !ok || user != "u" || pass != "p" {
		t.Fatalf("basic auth not applied: %v %v %v", user, pass, ok)
	}
}

func TestCustomHeaders(t *testing.T) {
	p, _ := Build(domain.AuthCustomHeader, json.RawMessage(`{"headers":{"X-Org":"acme","X-Env":"prod"}}`))
	req := newReq(t)
	_ = p.Apply(context.Background(), req)
	if req.Header.Get("X-Org") != "acme" || req.Header.Get("X-Env") != "prod" {
		t.Fatalf("custom headers not applied: %v", req.Header)
	}
}

func TestNoneAndUnknown(t *testing.T) {
	if _, err := Build(domain.AuthNone, nil); err != nil {
		t.Fatalf("none: %v", err)
	}
	if _, err := Build(domain.AuthType("bogus"), nil); err == nil {
		t.Fatal("expected error for unknown auth type")
	}
}

func TestOAuth2ClientCredentialsCachesToken(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.PostForm.Get("grant_type") != "client_credentials" {
			t.Errorf("grant_type = %q", r.PostForm.Get("grant_type"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"abc123","token_type":"Bearer","expires_in":3600}`))
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]any{
		"token_url":     srv.URL,
		"client_id":     "id",
		"client_secret": "secret",
		"scopes":        []string{"read", "write"},
	})
	p, err := Build(domain.AuthOAuth2Client, cfg)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		req := newReq(t)
		if err := p.Apply(context.Background(), req); err != nil {
			t.Fatalf("apply %d: %v", i, err)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer abc123" {
			t.Fatalf("Authorization = %q", got)
		}
	}
	if calls != 1 {
		t.Fatalf("expected token endpoint hit once (cached), got %d", calls)
	}
}

// memTokenStore is an in-memory auth.TokenStore for exercising the
// authorization-code provider without a database.
type memTokenStore struct {
	access, refresh string
	expiresAt       time.Time
	saved           int
}

func (m *memTokenStore) Load(_ context.Context, _ string) (string, string, time.Time, bool, error) {
	if m.access == "" {
		return "", "", time.Time{}, false, nil
	}
	return m.access, m.refresh, m.expiresAt, true, nil
}

func (m *memTokenStore) Save(_ context.Context, _, access, refresh string, expiresAt time.Time) error {
	m.access, m.refresh, m.expiresAt = access, refresh, expiresAt
	m.saved++
	return nil
}

func TestOAuth2AuthCodeExchangeAndApply(t *testing.T) {
	var grants []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		grants = append(grants, r.PostForm.Get("grant_type"))
		if r.PostForm.Get("client_id") != "id" || r.PostForm.Get("client_secret") != "secret" {
			t.Errorf("missing client auth: %v", r.PostForm)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at-1","refresh_token":"rt-1","expires_in":3600}`))
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]any{
		"token_url": srv.URL, "auth_url": "https://idp/auth",
		"client_id": "id", "client_secret": "secret", "pkce": true,
	})
	p, err := Build(domain.AuthOAuth2Authorization, cfg)
	if err != nil {
		t.Fatal(err)
	}
	ac := p.(*OAuth2AuthorizationCode)
	mem := &memTokenStore{}
	ac.SetTokenStore(mem)

	ctx := WithUserID(context.Background(), "user-1")
	if err := ac.ExchangeCode(ctx, "user-1", "the-code", "verifier"); err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if mem.access != "at-1" || mem.refresh != "rt-1" {
		t.Fatalf("token not persisted: %+v", mem)
	}

	req := newReq(t)
	if err := ac.Apply(ctx, req); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer at-1" {
		t.Fatalf("Authorization = %q", got)
	}
	if len(grants) != 1 || grants[0] != "authorization_code" {
		t.Fatalf("grants = %v", grants)
	}
}

func TestOAuth2AuthCodeRequiresUser(t *testing.T) {
	cfg, _ := json.Marshal(map[string]any{"token_url": "https://idp/token", "client_id": "id"})
	p, _ := Build(domain.AuthOAuth2Authorization, cfg)
	// No user id in context → must error rather than send an unauthenticated request.
	if err := p.Apply(context.Background(), newReq(t)); err == nil {
		t.Fatal("expected error when no user identity is present")
	}
}

func TestOAuth2AuthCodeRefreshesExpired(t *testing.T) {
	var grants []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		grants = append(grants, r.PostForm.Get("grant_type"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at-2","expires_in":3600}`))
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]any{"token_url": srv.URL, "client_id": "id"})
	p, _ := Build(domain.AuthOAuth2Authorization, cfg)
	ac := p.(*OAuth2AuthorizationCode)
	// Seed an already-expired token with a refresh token in the store.
	ac.SetTokenStore(&memTokenStore{access: "old", refresh: "rt-old", expiresAt: time.Now().Add(-time.Hour)})

	req := newReq(t)
	if err := ac.Apply(WithUserID(context.Background(), "u"), req); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer at-2" {
		t.Fatalf("Authorization = %q, want refreshed token", got)
	}
	if len(grants) != 1 || grants[0] != "refresh_token" {
		t.Fatalf("grants = %v, want one refresh_token", grants)
	}
}

func TestOAuth2PropagatesEndpointError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]any{"token_url": srv.URL, "client_id": "id", "client_secret": "bad"})
	p, _ := Build(domain.AuthOAuth2Client, cfg)
	if err := p.Apply(context.Background(), newReq(t)); err == nil {
		t.Fatal("expected error from failing token endpoint")
	}
}
