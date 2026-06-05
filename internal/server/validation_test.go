package server

import "testing"

func TestNormalizeEmail(t *testing.T) {
	got, ok := normalizeEmail(" User@Example.COM ")
	if !ok || got != "user@example.com" {
		t.Fatalf("normalizeEmail returned %q, %v", got, ok)
	}
	for _, email := range []string{"", "not-an-email", "a@b@example.com", "Name <a@example.com>"} {
		if got, ok := normalizeEmail(email); ok {
			t.Fatalf("normalizeEmail(%q) returned %q, true", email, got)
		}
	}
}

func TestValidHTTPURL(t *testing.T) {
	for _, raw := range []string{"https://api.acme.test/v1", "http://localhost:8080/graphql"} {
		if !validHTTPURL(raw) {
			t.Fatalf("validHTTPURL(%q) = false", raw)
		}
	}
	for _, raw := range []string{"", "/api/v1", "ftp://api.acme.test", "https://"} {
		if validHTTPURL(raw) {
			t.Fatalf("validHTTPURL(%q) = true", raw)
		}
	}
}
