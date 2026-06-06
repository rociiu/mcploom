package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/rociiu/mcploom/internal/config"
	"github.com/rociiu/mcploom/internal/connector"
	"github.com/rociiu/mcploom/internal/graphql"
	"github.com/rociiu/mcploom/internal/mcp"
	"github.com/rociiu/mcploom/internal/openapi"
	"github.com/rociiu/mcploom/internal/secrets"
	"github.com/rociiu/mcploom/internal/store"
)

// testDatabaseURL is read from MCPLOOM_TEST_DATABASE_URL. When unset the
// integration test is skipped so unit-test runs need no database.
func testDatabaseURL() string {
	if v := os.Getenv("MCPLOOM_TEST_DATABASE_URL"); v != "" {
		return v
	}
	return ""
}

// setupServer builds a fully-wired Server against the test database, resetting
// the schema so each run is deterministic. Optional opts mutate the config
// before the server is built (e.g. to enable MCP OAuth).
func setupServer(t *testing.T, opts ...func(*config.Config)) (*httptest.Server, func()) {
	t.Helper()
	dsn := testDatabaseURL()
	if dsn == "" {
		t.Skip("set MCPLOOM_TEST_DATABASE_URL to run integration tests")
	}

	key, _ := secrets.GenerateKey()
	cipher, err := secrets.NewCipherFromString(key)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	st, err := store.New(ctx, dsn, cipher)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	// Clean slate: drop and recreate the public schema so every migration
	// re-applies from scratch. (Dropping the whole schema avoids having to
	// enumerate every table — which silently breaks whenever a migration adds
	// one.)
	if _, err := st.Pool().Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if err := store.Migrate(ctx, st.Pool()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg := &config.Config{
		Env: "test", HTTPAddr: ":0", JWTSecret: "test-secret", JWTTTL: time.Hour,
		PublicBaseURL: "http://mcploom.test", CORSOrigins: []string{"*"},
		UpstreamTimeout: 10 * time.Second,
		// Generous limits so functional tests never trip the limiter; the
		// limiter itself is exercised by dedicated tests.
		RateLimitEnabled: true, AuthRateLimitPerMin: 10000, MCPRateLimitPerMin: 10000,
		// Guard spec-by-URL imports (exercised by TestImportSpecBlocksSSRF).
		SSRFProtectImport: true,
	}
	for _, opt := range opts {
		opt(cfg)
	}
	parsers := connector.NewRegistry()
	parsers.Register(openapi.New())
	parsers.Register(graphql.New())
	exec := mcp.NewExecutor(cfg.UpstreamTimeout)
	rt := mcp.NewRuntime(st, exec)

	srv := New(cfg, st, rt, exec, parsers, nil)
	ts := httptest.NewServer(srv.Handler())
	return ts, func() { ts.Close(); st.Close() }
}

// apiClient is a tiny JSON HTTP helper for the test.
type apiClient struct {
	t     *testing.T
	base  string
	token string
}

func (a *apiClient) do(method, path string, body ...any) map[string]any {
	a.t.Helper()
	var buf bytes.Buffer
	if len(body) > 0 && body[0] != nil {
		_ = json.NewEncoder(&buf).Encode(body[0])
	}
	req, _ := http.NewRequest(method, a.base+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode >= 400 {
		a.t.Fatalf("%s %s -> %d: %v", method, path, resp.StatusCode, out)
	}
	return out
}

func TestEndToEndFlow(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()

	// A fake upstream REST API that MCPLoom will proxy to.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer up-secret" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1","name":"Ada"}`))
	}))
	defer upstream.Close()

	c := &apiClient{t: t, base: ts.URL}

	// 1. Register.
	reg := c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "founder@acme.test", "name": "Founder", "password": "supersecret",
	})
	c.token = reg["token"].(string)

	// 2. Create workspace.
	wsResp := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Acme Inc"})
	ws := wsResp["workspace"].(map[string]any)
	wsID := ws["id"].(string)
	slug := ws["slug"].(string)
	endpoint := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/endpoint", wsID))
	publicID := endpoint["endpoint"].(map[string]any)["public_id"].(string)
	if publicID == "" || publicID == slug {
		t.Fatalf("endpoint public_id = %q, workspace slug = %q", publicID, slug)
	}
	endpointID := endpointPathID(slug, publicID)
	// The endpoint URL is rendered from the configured PublicBaseURL (the
	// externally-visible host), not the ephemeral httptest server host.
	wantURL := "http://mcploom.test/mcp/" + endpointID
	if got := endpoint["url"].(string); got != wantURL {
		t.Fatalf("endpoint url = %q, want %q", got, wantURL)
	}

	// 3. Create an integration pointing at the fake upstream.
	intResp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID), map[string]any{
		"name": "Acme API", "base_url": upstream.URL,
	})
	integration := intResp["integration"].(map[string]any)
	intID := integration["id"].(string)

	// 4. Import an OpenAPI spec (inline). base_url is preserved from creation.
	spec := fmt.Sprintf(`{
      "openapi":"3.0.0",
      "info":{"title":"Acme","version":"1"},
      "servers":[{"url":%q}],
      "paths":{"/users/{userId}":{"get":{"summary":"Get a user",
        "parameters":[{"name":"userId","in":"path","required":true,"schema":{"type":"string"}}],
        "responses":{"200":{"description":"ok"}}}}}
    }`, upstream.URL)
	imp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID),
		map[string]any{"spec": spec})
	if imp["tools_generated"].(float64) != 1 {
		t.Fatalf("expected 1 tool generated, got %v", imp["tools_generated"])
	}

	// 5. Configure outbound auth (encrypted at rest).
	c.do("PUT", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/auth", wsID, intID),
		map[string]any{"type": "bearer", "config": map[string]any{"token": "up-secret"}})

	// 6. List tools and run one.
	toolsResp := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))
	tools := toolsResp["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}
	tool := tools[0].(map[string]any)
	if tool["name"].(string) != "get_users_by_user_id" {
		t.Fatalf("tool name = %v", tool["name"])
	}
	toolID := tool["id"].(string)

	runResp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/tools/%s/run", wsID, toolID),
		map[string]any{"arguments": map[string]any{"userId": "1"}})
	result := runResp["result"].(map[string]any)
	if int(result["status_code"].(float64)) != 200 {
		t.Fatalf("run status = %v (result: %v)", result["status_code"], result)
	}

	// 7. Hit the public MCP endpoint: list tools via JSON-RPC.
	mcpURL := ts.URL + "/mcp/" + endpointID
	listReq := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	req, _ := http.NewRequest("POST", mcpURL, bytes.NewReader([]byte(listReq)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("mcp list: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mcp tools/list status = %d", resp.StatusCode)
	}

	// 8. Analytics should reflect the run-tool invocation.
	an := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/analytics/summary", wsID))
	summary := an["summary"].(map[string]any)
	if summary["total_requests"].(float64) < 1 {
		t.Fatalf("expected >=1 request recorded, got %v", summary["total_requests"])
	}

	// 9. Audit log should record the mutations performed above.
	al := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/audit-logs", wsID))
	logs, _ := al["audit_logs"].([]any)
	if len(logs) == 0 {
		t.Fatal("expected audit log entries, got none")
	}
	actions := map[string]bool{}
	for _, raw := range logs {
		entry := raw.(map[string]any)
		actions[entry["action"].(string)] = true
	}
	for _, want := range []string{"integration.created", "integration.spec_imported", "integration.auth_configured"} {
		if !actions[want] {
			t.Errorf("expected audit action %q, got actions %v", want, actions)
		}
	}
}

func TestDeleteIntegrationCascadesAndScopes(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	// Owner sets up a workspace with an integration + generated tools.
	owner := &apiClient{t: t, base: base}
	reg := owner.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "owner@del.test", "name": "o", "password": "supersecret",
	})
	owner.token = reg["token"].(string)
	wsID := owner.do("POST", "/api/v1/workspaces", map[string]any{"name": "Del WS"})["workspace"].(map[string]any)["id"].(string)
	intID := owner.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "API", "base_url": upstream.URL})["integration"].(map[string]any)["id"].(string)
	spec := `{"openapi":"3.0.0","info":{"title":"X","version":"1"},"paths":{"/a":{"get":{"responses":{"200":{"description":"ok"}}}},"/b":{"get":{"responses":{"200":{"description":"ok"}}}}}}`
	owner.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID), map[string]any{"spec": spec})

	if got := len(owner.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))["tools"].([]any)); got != 2 {
		t.Fatalf("expected 2 tools before delete, got %d", got)
	}

	// A different tenant must not be able to delete the integration (404).
	other := &apiClient{t: t, base: base}
	other.token = other.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "intruder@del.test", "name": "i", "password": "supersecret",
	})["token"].(string)
	req, _ := http.NewRequest("DELETE", fmt.Sprintf("%s/api/v1/workspaces/%s/integrations/%s", base, wsID, intID), nil)
	req.Header.Set("Authorization", "Bearer "+other.token)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant delete: expected 404, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Owner deletes the integration; its tools are removed by cascade.
	req, _ = http.NewRequest("DELETE", fmt.Sprintf("%s/api/v1/workspaces/%s/integrations/%s", base, wsID, intID), nil)
	req.Header.Set("Authorization", "Bearer "+owner.token)
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	if got := len(owner.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))["tools"].([]any)); got != 0 {
		t.Fatalf("expected 0 tools after integration delete (cascade), got %d", got)
	}
}

func TestImportSpecBlocksSSRF(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	c := &apiClient{t: t, base: base}
	c.token = c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "ssrf@test.io", "name": "s", "password": "supersecret",
	})["token"].(string)
	wsID := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "SSRF WS"})["workspace"].(map[string]any)["id"].(string)
	intID := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "API"})["integration"].(map[string]any)["id"].(string)

	// Importing from a loopback/metadata-style URL must be refused by the
	// SSRF guard (manual request since apiClient.do fatals on >= 400).
	for _, badURL := range []string{"http://127.0.0.1:9/openapi.json", "http://169.254.169.254/latest/meta-data"} {
		body, _ := json.Marshal(map[string]any{"url": badURL})
		req, _ := http.NewRequest("POST",
			fmt.Sprintf("%s/api/v1/workspaces/%s/integrations/%s/import", base, wsID, intID),
			bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", badURL, err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("import %s: expected 400, got %d", badURL, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestEndpointEnableDisable(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	c := &apiClient{t: t, base: base}
	c.token = c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "toggle@test.io", "name": "t", "password": "supersecret",
	})["token"].(string)
	ws := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Toggle WS"})["workspace"].(map[string]any)
	wsID := ws["id"].(string)
	slug := ws["slug"].(string)
	publicID := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/endpoint", wsID))["endpoint"].(map[string]any)["public_id"].(string)
	endpointID := endpointPathID(slug, publicID)

	mcpList := func() int {
		req, _ := http.NewRequest("POST", base+"/mcp/"+endpointID,
			bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("mcp list: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// Enabled by default.
	if got := mcpList(); got != http.StatusOK {
		t.Fatalf("enabled endpoint: expected 200, got %d", got)
	}
	req, _ := http.NewRequest("POST", base+"/mcp/wrong-prefix-"+publicID,
		bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("wrong-prefix mcp list: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong-prefix endpoint: expected 404, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Disable -> 403.
	dis := c.do("PATCH", fmt.Sprintf("/api/v1/workspaces/%s/endpoint", wsID), map[string]any{"enabled": false})
	if dis["endpoint"].(map[string]any)["enabled"].(bool) {
		t.Fatal("expected endpoint.enabled=false after disable")
	}
	if got := mcpList(); got != http.StatusForbidden {
		t.Fatalf("disabled endpoint: expected 403, got %d", got)
	}

	// Re-enable -> 200 again.
	c.do("PATCH", fmt.Sprintf("/api/v1/workspaces/%s/endpoint", wsID), map[string]any{"enabled": true})
	if got := mcpList(); got != http.StatusOK {
		t.Fatalf("re-enabled endpoint: expected 200, got %d", got)
	}
}

func TestMCPEndpointKeyAuth(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	c := &apiClient{t: t, base: base}
	c.token = c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "keys@test.io", "name": "k", "password": "supersecret",
	})["token"].(string)
	ws := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Keys WS"})["workspace"].(map[string]any)
	wsID := ws["id"].(string)
	slug := ws["slug"].(string)
	publicID := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/endpoint", wsID))["endpoint"].(map[string]any)["public_id"].(string)
	endpointID := endpointPathID(slug, publicID)

	// mcpStatus issues a tools/list with an optional endpoint key.
	mcpStatus := func(key string) int {
		req, _ := http.NewRequest("POST", base+"/mcp/"+endpointID,
			bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("mcp request: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// Open mode: no keys yet -> reachable without a key.
	if got := mcpStatus(""); got != http.StatusOK {
		t.Fatalf("open mode: expected 200, got %d", got)
	}

	// Create a key -> enforcement turns on.
	created := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/endpoint/keys", wsID), map[string]any{"name": "ci"})
	token := created["token"].(string)
	if token == "" || created["key"].(map[string]any)["prefix"] == "" {
		t.Fatal("expected a token and a key prefix on creation")
	}

	if got := mcpStatus(""); got != http.StatusUnauthorized {
		t.Fatalf("no key after creating one: expected 401, got %d", got)
	}
	if got := mcpStatus("mlk_wrongkey"); got != http.StatusUnauthorized {
		t.Fatalf("wrong key: expected 401, got %d", got)
	}
	if got := mcpStatus(token); got != http.StatusOK {
		t.Fatalf("valid key: expected 200, got %d", got)
	}

	// Revoke the only key -> back to open mode.
	keys := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/endpoint/keys", wsID))["keys"].([]any)
	keyID := keys[0].(map[string]any)["id"].(string)
	req, _ := http.NewRequest("DELETE", fmt.Sprintf("%s/api/v1/workspaces/%s/endpoint/keys/%s", base, wsID, keyID), nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: expected 204, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	if got := mcpStatus(""); got != http.StatusOK {
		t.Fatalf("after revoking last key: expected open mode 200, got %d", got)
	}
	// A presented key must always validate, so the revoked token is now rejected.
	if got := mcpStatus(token); got != http.StatusUnauthorized {
		t.Fatalf("revoked key presented: expected 401, got %d", got)
	}
}

func TestTeamInviteAndRBAC(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	// Owner sets up a workspace.
	owner := &apiClient{t: t, base: base}
	owner.token = owner.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "owner@team.test", "name": "Owner", "password": "supersecret",
	})["token"].(string)
	wsID := owner.do("POST", "/api/v1/workspaces", map[string]any{"name": "Team WS"})["workspace"].(map[string]any)["id"].(string)

	// Invitee registers separately.
	member := &apiClient{t: t, base: base}
	member.token = member.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "member@team.test", "name": "Member", "password": "supersecret",
	})["token"].(string)

	// Owner invites member@team.test as a member.
	inv := owner.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/invitations", wsID),
		map[string]any{"email": "member@team.test", "role": "member"})
	token := inv["token"].(string)
	if token == "" {
		t.Fatal("expected an invitation token")
	}

	// Wrong account can't accept (email mismatch -> 403).
	mismatchStatus := rawStatus(t, base, "POST", "/api/v1/invitations/accept", owner.token,
		map[string]any{"token": token})
	if mismatchStatus != http.StatusForbidden {
		t.Fatalf("email-mismatch accept: expected 403, got %d", mismatchStatus)
	}

	// Invitee accepts.
	accepted := member.do("POST", "/api/v1/invitations/accept", map[string]any{"token": token})
	if accepted["workspace"].(map[string]any)["id"].(string) != wsID {
		t.Fatal("accept did not join the right workspace")
	}

	// Member can now read the workspace's tools (200) ...
	member.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))

	// ... but is blocked (403) from rotating endpoint keys ...
	if got := rawStatus(t, base, "POST", fmt.Sprintf("/api/v1/workspaces/%s/endpoint/keys", wsID), member.token, map[string]any{"name": "x"}); got != http.StatusForbidden {
		t.Fatalf("member creating endpoint key: expected 403, got %d", got)
	}
	// ... and from deleting the workspace (403, owner-only).
	if got := rawStatus(t, base, "DELETE", fmt.Sprintf("/api/v1/workspaces/%s", wsID), member.token, nil); got != http.StatusForbidden {
		t.Fatalf("member deleting workspace: expected 403, got %d", got)
	}

	// Members list shows both users.
	members := owner.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/members", wsID))["members"].([]any)
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(members))
	}

	// Owner can delete the workspace.
	if got := rawStatus(t, base, "DELETE", fmt.Sprintf("/api/v1/workspaces/%s", wsID), owner.token, nil); got != http.StatusNoContent {
		t.Fatalf("owner deleting workspace: expected 204, got %d", got)
	}
}

// rawStatus performs a request and returns just the status code (for asserting
// error responses without the fatal-on-4xx behavior of apiClient.do).
func rawStatus(t *testing.T, base, method, path, token string, body any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, base+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestGraphQLIntegrationEndToEnd(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	// Fake GraphQL endpoint: verifies it receives {query, variables} and echoes.
	var gotQuery string
	var gotVars map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotQuery, gotVars = req.Query, req.Variables
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"user":{"id":"1","name":"Ada"}}}`))
	}))
	defer upstream.Close()

	c := &apiClient{t: t, base: base}
	c.token = c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "gql@test.io", "name": "g", "password": "supersecret",
	})["token"].(string)
	wsID := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "GQL WS"})["workspace"].(map[string]any)["id"].(string)

	// GraphQL integration: base_url is the GraphQL endpoint.
	intID := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "GQL API", "source_type": "graphql", "base_url": upstream.URL})["integration"].(map[string]any)["id"].(string)

	sdl := `type Query { user(id: ID!): User } type User { id: ID! name: String! }`
	imp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID),
		map[string]any{"spec": sdl})
	if imp["tools_generated"].(float64) < 1 {
		t.Fatalf("expected >=1 tool, got %v", imp["tools_generated"])
	}

	// Find query_user and run it.
	tools := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))["tools"].([]any)
	var toolID string
	for _, raw := range tools {
		tool := raw.(map[string]any)
		if tool["name"] == "query_user" {
			toolID = tool["id"].(string)
		}
	}
	if toolID == "" {
		t.Fatal("query_user tool not generated")
	}

	run := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/tools/%s/run", wsID, toolID),
		map[string]any{"arguments": map[string]any{"id": "1"}})
	result := run["result"].(map[string]any)
	if int(result["status_code"].(float64)) != 200 {
		t.Fatalf("graphql run status = %v", result["status_code"])
	}

	// The executor must have POSTed a GraphQL query with id as a variable.
	if !strings.Contains(gotQuery, "user(id: $id)") {
		t.Fatalf("upstream query = %q", gotQuery)
	}
	if gotVars["id"] != "1" {
		t.Fatalf("upstream variables = %v", gotVars)
	}
	body := result["body"].(map[string]any)
	data := body["data"].(map[string]any)
	user := data["user"].(map[string]any)
	if user["name"] != "Ada" {
		t.Fatalf("graphql response body = %v", body)
	}
}

func TestOAuth2ProviderCachedAcrossCalls(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	var tokenHits int
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenHits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"abc123","token_type":"Bearer","expires_in":3600}`))
	}))
	defer tokenSrv.Close()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer abc123" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	c := &apiClient{t: t, base: base}
	c.token = c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "oauth@test.io", "name": "o", "password": "supersecret",
	})["token"].(string)
	wsID := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "OAuth WS"})["workspace"].(map[string]any)["id"].(string)
	intID := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "API", "base_url": upstream.URL})["integration"].(map[string]any)["id"].(string)

	spec := `{"openapi":"3.0.0","info":{"title":"X","version":"1"},"paths":{"/ping":{"get":{"responses":{"200":{"description":"ok"}}}}}}`
	c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID), map[string]any{"spec": spec})
	c.do("PUT", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/auth", wsID, intID), map[string]any{
		"type":   "oauth2_client_credentials",
		"config": map[string]any{"token_url": tokenSrv.URL, "client_id": "id", "client_secret": "secret"},
	})

	toolID := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))["tools"].([]any)[0].(map[string]any)["id"].(string)

	for i := 0; i < 3; i++ {
		res := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/tools/%s/run", wsID, toolID), map[string]any{})["result"].(map[string]any)
		if int(res["status_code"].(float64)) != 200 {
			t.Fatalf("run %d status = %v", i, res["status_code"])
		}
	}

	// The cached provider must reuse its token: the IdP is hit exactly once.
	if tokenHits != 1 {
		t.Fatalf("expected token endpoint hit once (provider cached), got %d", tokenHits)
	}

	// Changing the auth profile must rebuild the provider (cache version bump).
	c.do("PUT", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/auth", wsID, intID), map[string]any{
		"type":   "oauth2_client_credentials",
		"config": map[string]any{"token_url": tokenSrv.URL, "client_id": "id2", "client_secret": "secret2"},
	})
	c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/tools/%s/run", wsID, toolID), map[string]any{})
	if tokenHits != 2 {
		t.Fatalf("expected a second token fetch after auth change, got %d", tokenHits)
	}
}

func TestCrossTenantIsolation(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()
	base := ts.URL

	// Two separate accounts.
	mk := func(email string) (*apiClient, string) {
		c := &apiClient{t: t, base: base}
		reg := c.do("POST", "/api/v1/auth/register", map[string]any{
			"email": email, "name": "x", "password": "supersecret",
		})
		c.token = reg["token"].(string)
		ws := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "ws"})["workspace"].(map[string]any)
		return c, ws["id"].(string)
	}
	alice, aliceWS := mk("alice@test.io")
	bob, _ := mk("bob@test.io")

	// Bob must not be able to read Alice's workspace tools (expect 404).
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/v1/workspaces/%s/tools", base, aliceWS), nil)
	req.Header.Set("Authorization", "Bearer "+bob.token)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant access: expected 404, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Alice can (sanity check).
	_ = alice.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", aliceWS))
}

// TestOAuth2AuthorizationCodeFlow exercises the full per-user authorization-code
// flow end to end: authorize → IdP callback → token persisted (encrypted) →
// tool run carries the user's access token to the upstream.
func TestOAuth2AuthorizationCodeFlow(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()

	// Fake IdP token endpoint.
	var lastGrant string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		lastGrant = r.PostForm.Get("grant_type")
		if r.PostForm.Get("code") != "the-code" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"user-at","refresh_token":"user-rt","expires_in":3600}`))
	}))
	defer idp.Close()

	// Fake upstream requires the per-user access token.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer user-at" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	c := &apiClient{t: t, base: ts.URL}
	reg := c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "u@acme.test", "name": "U", "password": "supersecret",
	})
	c.token = reg["token"].(string)
	wsResp := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Acme"})
	wsID := wsResp["workspace"].(map[string]any)["id"].(string)
	intResp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "API", "base_url": upstream.URL})
	intID := intResp["integration"].(map[string]any)["id"].(string)
	spec := fmt.Sprintf(`{"openapi":"3.0.0","info":{"title":"A","version":"1"},
      "servers":[{"url":%q}],
      "paths":{"/me":{"get":{"summary":"me","responses":{"200":{"description":"ok"}}}}}}`, upstream.URL)
	c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID),
		map[string]any{"spec": spec})

	// Configure authorization-code auth pointing at the fake IdP.
	c.do("PUT", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/auth", wsID, intID),
		map[string]any{"type": "oauth2_authorization_code", "config": map[string]any{
			"token_url":    idp.URL,
			"auth_url":     "https://idp.example/authorize",
			"client_id":    "cid",
			"redirect_uri": ts.URL + "/oauth/callback",
			"pkce":         true,
		}})

	// Before connecting, status is disconnected.
	status := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/oauth/status", wsID, intID))
	if status["connected"].(bool) {
		t.Fatal("expected not connected before authorize")
	}

	// 1. Start authorization → get the URL and extract the state.
	authResp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/oauth/authorize", wsID, intID),
		map[string]any{"redirect_to": ts.URL + "/livez"})
	authURL := authResp["authorization_url"].(string)
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	state := u.Query().Get("state")
	if state == "" || u.Query().Get("code_challenge") == "" {
		t.Fatalf("authorization url missing state/PKCE: %s", authURL)
	}

	// 2. Simulate the IdP redirect to the callback (don't follow the redirect).
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	cbResp, err := noRedirect.Get(ts.URL + "/oauth/callback?code=the-code&state=" + state)
	if err != nil {
		t.Fatalf("callback: %v", err)
	}
	cbResp.Body.Close()
	if cbResp.StatusCode != http.StatusFound {
		t.Fatalf("callback status = %d, want 302", cbResp.StatusCode)
	}
	if lastGrant != "authorization_code" {
		t.Fatalf("IdP grant = %q, want authorization_code", lastGrant)
	}

	// 3. Status is now connected.
	status = c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/oauth/status", wsID, intID))
	if !status["connected"].(bool) {
		t.Fatal("expected connected after callback")
	}

	// 4. Running a tool uses the stored per-user token against the upstream.
	toolsResp := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))
	toolID := toolsResp["tools"].([]any)[0].(map[string]any)["id"].(string)
	runResp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/tools/%s/run", wsID, toolID),
		map[string]any{"arguments": map[string]any{}})
	result := runResp["result"].(map[string]any)
	if int(result["status_code"].(float64)) != 200 {
		t.Fatalf("run status = %v (result: %v)", result["status_code"], result)
	}

	// 5. A used state is single-use: replaying the callback fails.
	replay, _ := noRedirect.Get(ts.URL + "/oauth/callback?code=the-code&state=" + state)
	if replay.StatusCode == http.StatusFound {
		t.Fatal("expected replayed state to be rejected")
	}
	replay.Body.Close()

	// 6. Disconnect clears the token.
	c.do("DELETE", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/oauth/token", wsID, intID))
	status = c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/oauth/status", wsID, intID))
	if status["connected"].(bool) {
		t.Fatal("expected disconnected after delete")
	}
}

// TestSpecLifecycleResync covers G10: importing a spec from a URL, previewing
// drift via the diff endpoint, and re-syncing while preserving per-tool curation.
func TestSpecLifecycleResync(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()

	upstream := "https://api.acme.test"
	// v1: get_users + get_users_by_id.
	specV1 := fmt.Sprintf(`{"openapi":"3.0.0","info":{"title":"Acme","version":"1"},
      "servers":[{"url":%q}],
      "paths":{
        "/users":{"get":{"summary":"list users","responses":{"200":{"description":"ok"}}}},
        "/users/{id}":{"get":{"summary":"get user",
          "parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}],
          "responses":{"200":{"description":"ok"}}}}}}`, upstream)
	// v2: get_users description changes, get_users_by_id removed, create_users added.
	specV2 := fmt.Sprintf(`{"openapi":"3.0.0","info":{"title":"Acme","version":"2"},
      "servers":[{"url":%q}],
      "paths":{
        "/users":{
          "get":{"summary":"list all users","responses":{"200":{"description":"ok"}}},
          "post":{"summary":"create user","responses":{"201":{"description":"created"}}}}}}`, upstream)

	c := &apiClient{t: t, base: ts.URL}
	reg := c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "l@acme.test", "name": "L", "password": "supersecret",
	})
	c.token = reg["token"].(string)
	wsID := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Acme"})["workspace"].(map[string]any)["id"].(string)
	intID := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "Acme"})["integration"].(map[string]any)["id"].(string)

	// Import v1 (inline; SSRF guard blocks loopback URL fetches in tests).
	c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID),
		map[string]any{"spec": specV1})

	// Curate a tool: disable get_users and tag it. Re-sync must preserve this.
	toolsResp := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))
	var getUsersID string
	for _, tt := range toolsResp["tools"].([]any) {
		m := tt.(map[string]any)
		if m["name"].(string) == "get_users" {
			getUsersID = m["id"].(string)
		}
	}
	if getUsersID == "" {
		t.Fatal("get_users tool not found after import")
	}
	c.do("PATCH", fmt.Sprintf("/api/v1/workspaces/%s/tools/%s", wsID, getUsersID),
		map[string]any{"enabled": false, "tags": []string{"core"}})

	// Preview the diff against v2 (no mutation).
	diffResp := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/spec/diff", wsID, intID),
		map[string]any{"spec": specV2})
	if !diffResp["has_changes"].(bool) {
		t.Fatal("expected drift to be detected")
	}
	diff := diffResp["diff"].(map[string]any)
	if got := toStrings(diff["added"]); len(got) != 1 || got[0] != "create_users" {
		t.Errorf("added = %v, want [create_users]", got)
	}
	if got := toStrings(diff["removed"]); len(got) != 1 || got[0] != "get_users_by_id" {
		t.Errorf("removed = %v, want [get_users_by_id]", got)
	}

	// The diff must not have changed anything yet.
	if n := len(c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))["tools"].([]any)); n != 2 {
		t.Fatalf("diff mutated tools: count = %d, want 2", n)
	}

	// Re-sync: apply v2.
	c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/spec/resync", wsID, intID),
		map[string]any{"spec": specV2})

	after := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))["tools"].([]any)
	names := map[string]map[string]any{}
	for _, tt := range after {
		m := tt.(map[string]any)
		names[m["name"].(string)] = m
	}
	if _, ok := names["create_users"]; !ok {
		t.Error("create_users missing after resync")
	}
	if _, ok := names["get_users_by_id"]; ok {
		t.Error("get_users_by_id should be removed after resync")
	}
	// Curation preserved: get_users is still disabled and tagged.
	gu, ok := names["get_users"]
	if !ok {
		t.Fatal("get_users missing after resync")
	}
	if gu["enabled"].(bool) {
		t.Error("resync did not preserve disabled state")
	}
	if tags := toStrings(gu["tags"]); len(tags) != 1 || tags[0] != "core" {
		t.Errorf("resync did not preserve tags: %v", tags)
	}
	// Spec-derived field updated: description follows v2.
	if gu["description"].(string) != "list all users" {
		t.Errorf("description = %q, want updated from v2", gu["description"])
	}
}

func toStrings(v any) []string {
	if v == nil {
		return nil
	}
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		out = append(out, x.(string))
	}
	return out
}

// asForTest is a minimal authorization server (discovery + JWKS + signing) for
// exercising the MCP endpoint as an OAuth 2.1 protected resource.
type asForTest struct {
	srv *httptest.Server
	key *rsa.PrivateKey
}

func newASForTest(t *testing.T) *asForTest {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	as := &asForTest{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jwks_uri": as.srv.URL + "/jwks"})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		pub := key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	})
	as.srv = httptest.NewServer(mux)
	t.Cleanup(as.srv.Close)
	return as
}

func (as *asForTest) sign(t *testing.T, aud string) string {
	t.Helper()
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer:    as.srv.URL,
		Subject:   "agent-1",
		Audience:  jwt.ClaimStrings{aud},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
	})
	tok.Header["kid"] = "k1"
	s, err := tok.SignedString(as.key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestMCPProtectedResourceOAuth covers G4: the MCP endpoint accepts OAuth 2.1
// Bearer JWTs from a configured authorization server and advertises RFC 9728
// protected-resource metadata.
func TestMCPProtectedResourceOAuth(t *testing.T) {
	as := newASForTest(t)
	const audience = "http://mcploom.test/mcp"

	ts, cleanup := setupServer(t, func(c *config.Config) {
		c.MCPOAuthIssuer = as.srv.URL
		c.MCPOAuthAudience = audience
	})
	defer cleanup()

	c := &apiClient{t: t, base: ts.URL}
	reg := c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "o@acme.test", "name": "O", "password": "supersecret",
	})
	c.token = reg["token"].(string)
	wsResp := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Acme"})
	wsID := wsResp["workspace"].(map[string]any)["id"].(string)
	slug := wsResp["workspace"].(map[string]any)["slug"].(string)
	publicID := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/endpoint", wsID))["endpoint"].(map[string]any)["public_id"].(string)
	endpointID := endpointPathID(slug, publicID)
	intID := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "API"})["integration"].(map[string]any)["id"].(string)
	c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID),
		map[string]any{"spec": `{"openapi":"3.0.0","info":{"title":"A","version":"1"},
          "servers":[{"url":"https://api.acme.test"}],
          "paths":{"/me":{"get":{"summary":"me","responses":{"200":{"description":"ok"}}}}}}`})

	mcpURL := ts.URL + "/mcp/" + endpointID
	listBody := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	rpc := func(authz string) *http.Response {
		req, _ := http.NewRequest("POST", mcpURL, bytes.NewReader([]byte(listBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if authz != "" {
			req.Header.Set("Authorization", "Bearer "+authz)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("mcp rpc: %v", err)
		}
		return resp
	}

	// 1. No token → 401 with a resource_metadata challenge.
	resp := rpc("")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no-token status = %d, want 401", resp.StatusCode)
	}
	wwwAuth := resp.Header.Get("WWW-Authenticate")
	resp.Body.Close()
	if !strings.Contains(wwwAuth, "resource_metadata=") {
		t.Fatalf("WWW-Authenticate missing resource_metadata: %q", wwwAuth)
	}

	// 2. Protected-resource metadata advertises the authorization server.
	metaResp, err := http.Get(ts.URL + "/.well-known/oauth-protected-resource/mcp/" + endpointID)
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
	}
	_ = json.NewDecoder(metaResp.Body).Decode(&meta)
	metaResp.Body.Close()
	if len(meta.AuthorizationServers) != 1 || meta.AuthorizationServers[0] != as.srv.URL {
		t.Fatalf("authorization_servers = %v, want [%s]", meta.AuthorizationServers, as.srv.URL)
	}

	// 3. Valid OAuth token → 200.
	resp = rpc(as.sign(t, audience))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid-token status = %d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	// 4. Wrong-audience token → 401.
	resp = rpc(as.sign(t, "https://someone-else.test"))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad-audience status = %d, want 401", resp.StatusCode)
	}
	resp.Body.Close()

	// 5. Garbage bearer → 401.
	resp = rpc("not-a-real-token")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("garbage-token status = %d, want 401", resp.StatusCode)
	}
	resp.Body.Close()
}

// TestAnalyticsFilterByIntegration covers per-integration analytics filtering:
// invocations are attributed to their integration and the analytics endpoints
// honor ?integration_id=.
func TestAnalyticsFilterByIntegration(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	c := &apiClient{t: t, base: ts.URL}
	reg := c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "f@acme.test", "name": "F", "password": "supersecret",
	})
	c.token = reg["token"].(string)
	wsID := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Acme"})["workspace"].(map[string]any)["id"].(string)

	// Create two integrations, each with one tool, and run each tool once.
	makeIntegration := func(name, path string) (string, string) {
		intID := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
			map[string]any{"name": name, "base_url": upstream.URL})["integration"].(map[string]any)["id"].(string)
		spec := fmt.Sprintf(`{"openapi":"3.0.0","info":{"title":%q,"version":"1"},
          "servers":[{"url":%q}],
          "paths":{%q:{"get":{"summary":"op","responses":{"200":{"description":"ok"}}}}}}`, name, upstream.URL, path)
		c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/import", wsID, intID),
			map[string]any{"spec": spec})
		return intID, path
	}
	intA, _ := makeIntegration("Alpha", "/alpha")
	intB, _ := makeIntegration("Beta", "/beta")

	// Find tool ids by name and run: Alpha once, Beta twice.
	toolID := func(name string) string {
		tools := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/tools", wsID))["tools"].([]any)
		for _, tt := range tools {
			m := tt.(map[string]any)
			if m["name"].(string) == name {
				return m["id"].(string)
			}
		}
		t.Fatalf("tool %q not found", name)
		return ""
	}
	run := func(id string) {
		c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/tools/%s/run", wsID, id), map[string]any{"arguments": map[string]any{}})
	}
	run(toolID("get_alpha"))
	run(toolID("get_beta"))
	run(toolID("get_beta"))

	total := func(path string) float64 {
		return c.do("GET", path)["summary"].(map[string]any)["total_requests"].(float64)
	}
	base := fmt.Sprintf("/api/v1/workspaces/%s/analytics/summary", wsID)
	if got := total(base); got != 3 {
		t.Fatalf("unfiltered total = %v, want 3", got)
	}
	if got := total(base + "?integration_id=" + intA); got != 1 {
		t.Fatalf("Alpha total = %v, want 1", got)
	}
	if got := total(base + "?integration_id=" + intB); got != 2 {
		t.Fatalf("Beta total = %v, want 2", got)
	}

	// top-tools filtered to Beta returns only Beta's tool.
	topB := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/analytics/top-tools?integration_id=%s", wsID, intB))["top_tools"].([]any)
	if len(topB) != 1 || topB[0].(map[string]any)["tool_name"].(string) != "get_beta" {
		t.Fatalf("Beta top-tools = %v, want [get_beta]", topB)
	}

	// timeseries filtered to Alpha has exactly one request total across its days.
	tsA := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/analytics/timeseries?integration_id=%s", wsID, intA))["timeseries"].([]any)
	var reqs float64
	for _, p := range tsA {
		reqs += p.(map[string]any)["requests"].(float64)
	}
	if reqs != 1 {
		t.Fatalf("Alpha timeseries requests = %v, want 1", reqs)
	}
}

// TestGetAndUpdateIntegration covers the integration edit endpoints.
func TestGetAndUpdateIntegration(t *testing.T) {
	ts, cleanup := setupServer(t)
	defer cleanup()

	c := &apiClient{t: t, base: ts.URL}
	c.token = c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "e@acme.test", "name": "E", "password": "supersecret",
	})["token"].(string)
	wsID := c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Acme"})["workspace"].(map[string]any)["id"].(string)
	intID := c.do("POST", fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsID),
		map[string]any{"name": "Old Name", "base_url": "https://old.test"})["integration"].(map[string]any)["id"].(string)

	// GET single returns the integration + auth_type.
	got := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s", wsID, intID))
	if got["auth_type"].(string) != "none" {
		t.Fatalf("auth_type = %v, want none", got["auth_type"])
	}
	if got["integration"].(map[string]any)["name"].(string) != "Old Name" {
		t.Fatalf("name = %v", got["integration"].(map[string]any)["name"])
	}

	// PATCH name + base_url.
	upd := c.do("PATCH", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s", wsID, intID),
		map[string]any{"name": "New Name", "base_url": "https://new.test"})["integration"].(map[string]any)
	if upd["name"].(string) != "New Name" || upd["base_url"].(string) != "https://new.test" {
		t.Fatalf("update returned %v", upd)
	}

	// Persisted.
	again := c.do("GET", fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s", wsID, intID))["integration"].(map[string]any)
	if again["name"].(string) != "New Name" || again["base_url"].(string) != "https://new.test" {
		t.Fatalf("not persisted: %v", again)
	}

	// Cross-tenant access returns 404 (not 403).
	other := &apiClient{t: t, base: ts.URL}
	other.token = other.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "x@evil.test", "name": "X", "password": "supersecret",
	})["token"].(string)
	otherWS := other.do("POST", "/api/v1/workspaces", map[string]any{"name": "Evil"})["workspace"].(map[string]any)["id"].(string)
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/v1/workspaces/%s/integrations/%s", ts.URL, otherWS, intID), nil)
	req.Header.Set("Authorization", "Bearer "+other.token)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant GET = %d, want 404", resp.StatusCode)
	}
	resp.Body.Close()
}
