package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/conduithq/conduit/internal/auth"
	"github.com/conduithq/conduit/internal/domain"
)

func TestExecutePathQueryAndAuth(t *testing.T) {
	var gotAuth, gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("limit")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"42","name":"Rex"}`))
	}))
	defer srv.Close()

	tool := domain.Tool{
		Method:       "GET",
		PathTemplate: "/pets/{petId}",
		ParamLocations: map[string]domain.ParamLocation{
			"petId": domain.ParamPath,
			"limit": domain.ParamQuery,
		},
	}
	provider, _ := auth.Build(domain.AuthBearer, json.RawMessage(`{"token":"secret"}`))

	res, err := NewExecutor(5*time.Second).Execute(context.Background(), Invocation{
		BaseURL: srv.URL,
		Tool:    tool,
		Auth:    provider,
		Args:    map[string]any{"petId": "42", "limit": float64(10)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success() {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if gotPath != "/pets/42" {
		t.Fatalf("path = %q, want /pets/42", gotPath)
	}
	if gotQuery != "10" {
		t.Fatalf("query limit = %q, want 10", gotQuery)
	}
	if gotAuth != "Bearer secret" {
		t.Fatalf("auth header = %q", gotAuth)
	}
	// Secrets must be redacted in the trace returned to the dashboard.
	if res.Request.Header["Authorization"] != "***redacted***" {
		t.Fatalf("expected redacted Authorization in trace, got %q", res.Request.Header["Authorization"])
	}
	var body map[string]any
	if err := json.Unmarshal(res.Body, &body); err != nil {
		t.Fatalf("body not json: %v", err)
	}
	if body["name"] != "Rex" {
		t.Fatalf("body = %v", body)
	}
}

func TestExecutePostBodyFlattened(t *testing.T) {
	var received map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content-type = %q", ct)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &received)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	tool := domain.Tool{
		Method:       "POST",
		PathTemplate: "/pets",
		ParamLocations: map[string]domain.ParamLocation{
			"name": domain.ParamBody,
			"tag":  domain.ParamBody,
		},
	}
	res, err := NewExecutor(0).Execute(context.Background(), Invocation{
		BaseURL: srv.URL,
		Tool:    tool,
		Auth:    auth.NoopAuth{},
		Args:    map[string]any{"name": "Rex", "tag": "good-boy"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if received["name"] != "Rex" || received["tag"] != "good-boy" {
		t.Fatalf("upstream received = %v", received)
	}
}

func TestExecuteHandlesNonJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("plain text not json"))
	}))
	defer srv.Close()

	res, err := NewExecutor(0).Execute(context.Background(), Invocation{
		BaseURL: srv.URL,
		Tool:    domain.Tool{Method: "GET", PathTemplate: "/"},
		Auth:    auth.NoopAuth{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Body != nil {
		t.Fatalf("expected nil JSON body, got %s", res.Body)
	}
	if res.RawBody != "plain text not json" {
		t.Fatalf("raw body = %q", res.RawBody)
	}
}

func TestExecuteBaseURLWithTrailingSlash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/users" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	_, err := NewExecutor(0).Execute(context.Background(), Invocation{
		BaseURL: srv.URL + "/v1/",
		Tool:    domain.Tool{Method: "GET", PathTemplate: "/users"},
		Auth:    auth.NoopAuth{},
	})
	if err != nil {
		t.Fatal(err)
	}
}
