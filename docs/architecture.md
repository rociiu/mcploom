# Architecture

MCPLoom is a single Go process that exposes two HTTP surfaces:

1. **Dashboard API** (`/api/v1/...`) — JSON, authenticated with a JWT session.
2. **MCP endpoint** (`/mcp/{workspace_slug}-{endpoint_id}`) — the public, multi-tenant MCP
   server consumed by agents.

```
                         ┌──────────────────────────────────────────┐
   Browser  ── JWT ─────▶│  Gin HTTP server (internal/server)        │
                         │   • auth + workspace-scoping middleware   │
                         │   • REST handlers (CRUD, import, run)     │
   AI Agent ── MCP ─────▶│   • /mcp/:endpointID → MCP runtime        │
                         └───────────────┬──────────────────────────┘
                                         │
        ┌────────────────────────────────┼─────────────────────────────┐
        ▼                                ▼                              ▼
 connector.Registry              mcp.Runtime (multi-tenant)      store.Store (pgx)
 (openapi.Parser, …)              • per-workspace mcp-go server   • workspace-scoped
        │                          • cache + invalidation          queries
        ▼                                │                          • encrypts auth
 connector.Spec /                        ▼                            via secrets
 ToolBlueprint                    mcp.Executor ──HTTP──▶ Upstream REST API
                                  + auth.AuthProvider (injects credentials)
```

## Layers

| Package | Responsibility | Depends on |
|---------|----------------|------------|
| `domain` | Entities (User, Workspace, Integration, Tool, …) | — |
| `connector` | `Parser` interface + `ToolBlueprint`/`Spec` + registry | `domain` |
| `openapi` | OpenAPI/Swagger parser + tool generation | `connector`, `domain` |
| `graphql` | GraphQL SDL parser → tools (proves the connector seam) | `connector`, `domain` |
| `auth` | Outbound auth strategy providers (6, incl. OAuth2 authorization-code) | `domain` |
| `secrets` | AES-256-GCM encrypt/decrypt | stdlib |
| `mcp` | Executor (tool→HTTP) + multi-tenant runtime (tools, resources, prompts) | `auth`, `domain`, mcp-go |
| `mcpauth` | OAuth 2.1 access-token (JWT/JWKS) verification for the MCP endpoint | `domain`, golang-jwt |
| `ratelimit` | Token-bucket limiter (Redis-backed, in-memory fallback) | stdlib, go-redis |
| `safehttp` | SSRF-guarded HTTP client (blocks private/loopback/metadata IPs) | stdlib |
| `observability` | Prometheus metrics + optional OpenTelemetry tracing | stdlib, otel |
| `store` | Postgres persistence; implements `mcp.ToolSource` | everything above |
| `config` | Env configuration | stdlib |
| `server` | Gin handlers + middleware | everything |

Dependencies point inward: `domain` knows nothing about HTTP or SQL.

## Key design decisions

### One runtime, every tenant
There is no per-customer MCP server. `mcp.Runtime` lazily builds a `mcp-go`
server per workspace from that workspace's enabled tools and caches it. Any
mutation (import, auth change, tool edit, tool/integration delete) calls
`Runtime.Invalidate` so the next request rebuilds with fresh definitions. The
streamable HTTP transport runs in **stateless** mode, so the gateway scales
horizontally.

### Source-agnostic tools
Every upstream type produces the same `connector.ToolBlueprint`. The runtime and
storage never learn what an OpenAPI spec is — they only handle blueprints. This
is the seam that lets GraphQL/gRPC/SOAP/etc. be added later by implementing one
interface (see [ROADMAP.md](../ROADMAP.md)).

### Strategy-pattern auth
`auth.AuthProvider.Apply(ctx, *http.Request)` mutates the outbound request.
OAuth2 client-credentials fetches and caches a service token; OAuth2
authorization-code uses the per-user token (keyed by the caller's identity in
ctx, stored encrypted and refreshed); static strategies just set headers/query.
The executor is agnostic to which one it holds.

Built providers are cached per integration in `store` (keyed by the auth
profile's `updated_at`), so a provider — and its token cache — is reused across
invocations and rebuilt only when the auth config changes. Without this, OAuth2
would re-fetch a token from the IdP on every tool call.

### Tenancy as an invariant
Every store method that touches workspace-owned data takes a `workspaceID` and
filters on it. The dashboard API enforces membership in `requireWorkspace`
middleware. There is intentionally no "get tool by id" without a workspace
filter, so cross-tenant access is structurally hard, not just discouraged.

## Request lifecycle: an MCP tool call

1. Agent `POST /mcp/acme-inc-ab12-7f5c9a2b4e8d1c0a9b6e3d2f` with a `tools/call` JSON-RPC request.
2. `handleMCP` resolves the endpoint URL → workspace, checks the endpoint is enabled, and
   authorizes the caller (per-endpoint API key, or an OAuth 2.1 Bearer JWT
   verified by `mcpauth` when an issuer is configured).
3. `Runtime.HandlerFor` returns the cached `mcp-go` server (building if needed),
   which advertises the workspace's tools, resources, and prompts.
4. The tool handler calls `store.ResolveExecution` → base URL + decrypted auth provider.
5. `Executor.Execute` builds the URL (path/query substitution), JSON body,
   injects auth, performs the call, captures latency.
6. The invocation is recorded for analytics; the response is returned to the agent.
