// Package auth implements outbound authentication strategies for upstream APIs.
//
// Each strategy implements AuthProvider and knows how to mutate an outgoing
// *http.Request so that the upstream API will accept it. Configuration is
// decoded from the (decrypted) AuthProfile.ConfigJSON payload.
//
// The strategy pattern keeps the MCP runtime ignorant of authentication
// details: it simply asks the registry for a provider and calls Apply.
package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/mcploom/mcploom/internal/domain"
)

// AuthProvider mutates an outgoing request to carry credentials.
//
// Apply receives a context so providers that must perform network I/O (e.g.
// OAuth2 token exchange) can honor cancellation and deadlines. Static providers
// simply ignore it.
type AuthProvider interface {
	Apply(ctx context.Context, req *http.Request) error
}

// Build constructs an AuthProvider from an auth type and its decrypted config.
// The returned provider is safe for concurrent use.
func Build(t domain.AuthType, config json.RawMessage) (AuthProvider, error) {
	switch t {
	case domain.AuthNone, "":
		return NoopAuth{}, nil
	case domain.AuthAPIKey:
		return newFromJSON[APIKeyAuth](config)
	case domain.AuthBearer:
		return newFromJSON[BearerAuth](config)
	case domain.AuthBasic:
		return newFromJSON[BasicAuth](config)
	case domain.AuthCustomHeader:
		return newFromJSON[CustomHeaderAuth](config)
	case domain.AuthOAuth2Client:
		p, err := newFromJSON[*OAuth2ClientCredentials](config)
		if err != nil {
			return nil, err
		}
		if p.client == nil {
			p.client = http.DefaultClient
		}
		return p, nil
	case domain.AuthOAuth2Authorization:
		p, err := newFromJSON[*OAuth2AuthorizationCode](config)
		if err != nil {
			return nil, err
		}
		if p.client == nil {
			p.client = http.DefaultClient
		}
		return p, nil
	default:
		return nil, fmt.Errorf("auth: unsupported auth type %q", t)
	}
}

func newFromJSON[T AuthProvider](config json.RawMessage) (T, error) {
	var v T
	if len(config) == 0 {
		return v, nil
	}
	if err := json.Unmarshal(config, &v); err != nil {
		return v, fmt.Errorf("auth: decode config: %w", err)
	}
	return v, nil
}

// NoopAuth applies no authentication.
type NoopAuth struct{}

func (NoopAuth) Apply(context.Context, *http.Request) error { return nil }

// APIKeyAuth injects an API key into a header or query parameter.
//
//	{"key":"X-API-Key","value":"secret","in":"header"}  // in: header|query
type APIKeyAuth struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	In    string `json:"in"`
}

func (a APIKeyAuth) Apply(_ context.Context, req *http.Request) error {
	if a.Key == "" {
		return fmt.Errorf("auth: api_key requires a non-empty key name")
	}
	switch a.In {
	case "query":
		q := req.URL.Query()
		q.Set(a.Key, a.Value)
		req.URL.RawQuery = q.Encode()
	case "header", "":
		req.Header.Set(a.Key, a.Value)
	default:
		return fmt.Errorf("auth: api_key 'in' must be header or query, got %q", a.In)
	}
	return nil
}

// BearerAuth sets an Authorization: Bearer <token> header.
//
//	{"token":"secret"}
type BearerAuth struct {
	Token string `json:"token"`
}

func (a BearerAuth) Apply(_ context.Context, req *http.Request) error {
	req.Header.Set("Authorization", "Bearer "+a.Token)
	return nil
}

// BasicAuth sets HTTP Basic credentials.
//
//	{"username":"user","password":"pass"}
type BasicAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a BasicAuth) Apply(_ context.Context, req *http.Request) error {
	creds := base64.StdEncoding.EncodeToString([]byte(a.Username + ":" + a.Password))
	req.Header.Set("Authorization", "Basic "+creds)
	return nil
}

// CustomHeaderAuth sets one or more arbitrary headers.
//
//	{"headers":{"X-Org":"acme","X-Token":"secret"}}
type CustomHeaderAuth struct {
	Headers map[string]string `json:"headers"`
}

func (a CustomHeaderAuth) Apply(_ context.Context, req *http.Request) error {
	for k, v := range a.Headers {
		req.Header.Set(k, v)
	}
	return nil
}
