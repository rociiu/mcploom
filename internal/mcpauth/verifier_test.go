package mcpauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// fakeAS stands up an authorization server: discovery doc + JWKS, and signs
// tokens with a generated RSA key.
type fakeAS struct {
	srv  *httptest.Server
	key  *rsa.PrivateKey
	kid  string
	jwks int // count of JWKS fetches, to assert caching
}

func newFakeAS(t *testing.T) *fakeAS {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	as := &fakeAS{key: key, kid: "test-key-1"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jwks_uri": as.srv.URL + "/jwks"})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		as.jwks++
		pub := key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA",
			"kid": as.kid,
			"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	})
	as.srv = httptest.NewServer(mux)
	t.Cleanup(as.srv.Close)
	return as
}

func (as *fakeAS) token(t *testing.T, claims jwt.RegisteredClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = as.kid
	signed, err := tok.SignedString(as.key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func newVerifier(t *testing.T, as *fakeAS) *Verifier {
	t.Helper()
	v, err := New(Config{Issuer: as.srv.URL, Audience: "https://mcploom.test/mcp/acme"})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func validClaims(iss string) jwt.RegisteredClaims {
	now := time.Now()
	return jwt.RegisteredClaims{
		Issuer:    iss,
		Subject:   "user-123",
		Audience:  jwt.ClaimStrings{"https://mcploom.test/mcp/acme"},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
	}
}

func TestVerifyValidToken(t *testing.T) {
	as := newFakeAS(t)
	v := newVerifier(t, as)
	tok := as.token(t, validClaims(as.srv.URL))

	sub, err := v.Verify(context.Background(), tok)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if sub != "user-123" {
		t.Fatalf("subject = %q, want user-123", sub)
	}

	// Second verify reuses cached JWKS (no second fetch).
	if _, err := v.Verify(context.Background(), tok); err != nil {
		t.Fatalf("verify 2: %v", err)
	}
	if as.jwks != 1 {
		t.Fatalf("JWKS fetched %d times, want 1 (cached)", as.jwks)
	}
}

func TestVerifyRejectsBadAudience(t *testing.T) {
	as := newFakeAS(t)
	v := newVerifier(t, as)
	c := validClaims(as.srv.URL)
	c.Audience = jwt.ClaimStrings{"https://evil.test"}
	if _, err := v.Verify(context.Background(), as.token(t, c)); err == nil {
		t.Fatal("expected audience mismatch to fail")
	}
}

func TestVerifyRejectsBadIssuer(t *testing.T) {
	as := newFakeAS(t)
	v := newVerifier(t, as)
	c := validClaims("https://other-issuer.test")
	if _, err := v.Verify(context.Background(), as.token(t, c)); err == nil {
		t.Fatal("expected issuer mismatch to fail")
	}
}

func TestVerifyRejectsExpired(t *testing.T) {
	as := newFakeAS(t)
	v := newVerifier(t, as)
	c := validClaims(as.srv.URL)
	c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	if _, err := v.Verify(context.Background(), as.token(t, c)); err == nil {
		t.Fatal("expected expired token to fail")
	}
}

func TestVerifyRejectsNoneAlg(t *testing.T) {
	as := newFakeAS(t)
	v := newVerifier(t, as)
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, validClaims(as.srv.URL))
	signed, _ := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := v.Verify(context.Background(), signed); err == nil {
		t.Fatal("expected 'none' algorithm to be rejected")
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	as := newFakeAS(t)
	v := newVerifier(t, as)
	// Sign with a different key but advertise the known kid.
	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, validClaims(as.srv.URL))
	tok.Header["kid"] = as.kid
	signed, _ := tok.SignedString(otherKey)
	if _, err := v.Verify(context.Background(), signed); err == nil {
		t.Fatal("expected signature mismatch to fail")
	}
}

func TestVerifyWithExplicitJWKSURL(t *testing.T) {
	as := newFakeAS(t)
	v, err := New(Config{Issuer: as.srv.URL, Audience: "https://mcploom.test/mcp/acme", JWKSURL: as.srv.URL + "/jwks"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(context.Background(), as.token(t, validClaims(as.srv.URL))); err != nil {
		t.Fatalf("verify with explicit jwks: %v", err)
	}
}
