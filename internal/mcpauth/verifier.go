// Package mcpauth validates OAuth 2.1 access tokens (JWTs) presented to the MCP
// endpoint, turning the endpoint into an RFC 9728 protected resource. MCPLoom
// acts as the resource server: tokens are issued by an external authorization
// server (operator-configured), and this package verifies their signature
// (against the AS's JWKS), issuer, audience, and expiry.
//
// It deliberately implements only what a resource server needs — JWKS discovery
// and JWT validation — not a full authorization server.
package mcpauth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Config configures a Verifier.
type Config struct {
	Issuer   string // OAuth authorization-server issuer URL (no trailing slash)
	Audience string // expected `aud` claim (this resource server's identifier)
	JWKSURL  string // optional explicit JWKS URL; discovered from Issuer when empty
	// HTTPClient fetches discovery + JWKS documents. Defaults to a 10s client.
	HTTPClient *http.Client
}

// Verifier validates access tokens against an authorization server's JWKS.
// It is safe for concurrent use and caches keys, refreshing on an unknown kid.
type Verifier struct {
	issuer   string
	audience string
	jwksURL  string
	client   *http.Client

	mu      sync.RWMutex
	keys    map[string]crypto.PublicKey // kid -> public key
	fetched time.Time
}

// New builds a Verifier. JWKS discovery is lazy (on first verify) so the process
// can start even when the authorization server is temporarily unreachable.
func New(cfg Config) (*Verifier, error) {
	if cfg.Issuer == "" {
		return nil, fmt.Errorf("mcpauth: issuer is required")
	}
	if cfg.Audience == "" {
		return nil, fmt.Errorf("mcpauth: audience is required")
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Verifier{
		issuer:   cfg.Issuer,
		audience: cfg.Audience,
		jwksURL:  cfg.JWKSURL,
		client:   client,
		keys:     map[string]crypto.PublicKey{},
	}, nil
}

// Issuer returns the configured authorization-server issuer.
func (v *Verifier) Issuer() string { return v.issuer }

// minJWKSRefresh throttles JWKS refetches triggered by unknown-kid lookups so a
// stream of bad tokens can't hammer the authorization server.
const minJWKSRefresh = 30 * time.Second

// Verify parses and validates a raw access token, returning its subject claim on
// success. It verifies signature, issuer, audience, and expiry, and rejects
// symmetric/none algorithms.
func (v *Verifier) Verify(ctx context.Context, raw string) (subject string, err error) {
	claims := &jwt.RegisteredClaims{}
	_, err = jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return v.keyForKID(ctx, kid)
	},
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512", "PS256", "PS384", "PS512"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", fmt.Errorf("mcpauth: token rejected: %w", err)
	}
	return claims.Subject, nil
}

// keyForKID returns the public key for a kid, refreshing the JWKS once (rate
// limited) if the kid isn't cached — handling authorization-server key rotation.
func (v *Verifier) keyForKID(ctx context.Context, kid string) (crypto.PublicKey, error) {
	v.mu.RLock()
	key, ok := v.keys[kid]
	stale := time.Since(v.fetched) > minJWKSRefresh
	v.mu.RUnlock()
	if ok {
		return key, nil
	}
	if !stale {
		return nil, fmt.Errorf("mcpauth: unknown signing key %q", kid)
	}
	if err := v.refresh(ctx); err != nil {
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	// A token with no kid is valid when the JWKS holds exactly one key.
	if kid == "" && len(v.keys) == 1 {
		for _, k := range v.keys {
			return k, nil
		}
	}
	return nil, fmt.Errorf("mcpauth: unknown signing key %q", kid)
}

func (v *Verifier) refresh(ctx context.Context) error {
	jwksURL := v.jwksURL
	if jwksURL == "" {
		discovered, err := v.discoverJWKSURL(ctx)
		if err != nil {
			return err
		}
		jwksURL = discovered
	}
	keys, err := v.fetchJWKS(ctx, jwksURL)
	if err != nil {
		return err
	}
	v.mu.Lock()
	v.keys = keys
	v.fetched = time.Now()
	v.jwksURL = jwksURL // cache the discovered URL
	v.mu.Unlock()
	return nil
}

// discoverJWKSURL reads the authorization-server metadata to find jwks_uri,
// trying the OAuth (RFC 8414) then OpenID Connect well-known locations.
func (v *Verifier) discoverJWKSURL(ctx context.Context) (string, error) {
	var lastErr error
	for _, path := range []string{"/.well-known/oauth-authorization-server", "/.well-known/openid-configuration"} {
		var meta struct {
			JWKSURI string `json:"jwks_uri"`
		}
		if err := v.getJSON(ctx, v.issuer+path, &meta); err != nil {
			lastErr = err
			continue
		}
		if meta.JWKSURI != "" {
			return meta.JWKSURI, nil
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("metadata had no jwks_uri")
	}
	return "", fmt.Errorf("mcpauth: discover jwks_uri: %w", lastErr)
}

// jwk is a single JSON Web Key (the subset of fields we support).
type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	N   string `json:"n"`   // RSA modulus
	E   string `json:"e"`   // RSA exponent
	Crv string `json:"crv"` // EC curve
	X   string `json:"x"`   // EC x
	Y   string `json:"y"`   // EC y
}

func (v *Verifier) fetchJWKS(ctx context.Context, url string) (map[string]crypto.PublicKey, error) {
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := v.getJSON(ctx, url, &doc); err != nil {
		return nil, fmt.Errorf("mcpauth: fetch jwks: %w", err)
	}
	out := make(map[string]crypto.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		pub, err := k.publicKey()
		if err != nil {
			continue // skip unsupported keys rather than failing the whole set
		}
		out[k.Kid] = pub
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("mcpauth: jwks contained no usable keys")
	}
	return out, nil
}

func (k jwk) publicKey() (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		n, err := b64uint(k.N)
		if err != nil {
			return nil, err
		}
		e, err := b64uint(k.E)
		if err != nil {
			return nil, err
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
	case "EC":
		curve, err := curveFor(k.Crv)
		if err != nil {
			return nil, err
		}
		x, err := b64uint(k.X)
		if err != nil {
			return nil, err
		}
		y, err := b64uint(k.Y)
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil
	default:
		return nil, fmt.Errorf("unsupported kty %q", k.Kty)
	}
}

func curveFor(crv string) (elliptic.Curve, error) {
	switch crv {
	case "P-256":
		return elliptic.P256(), nil
	case "P-384":
		return elliptic.P384(), nil
	case "P-521":
		return elliptic.P521(), nil
	default:
		return nil, fmt.Errorf("unsupported curve %q", crv)
	}
}

func b64uint(s string) (*big.Int, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return new(big.Int).SetBytes(b), nil
}

func (v *Verifier) getJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s -> %s", url, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
