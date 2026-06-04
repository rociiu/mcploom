# MCPLoom Roadmap

MCPLoom is a **fully open-source, self-hosted** service (MIT). There is no
managed or paid edition on the roadmap — every feature below ships in the one
codebase you run yourself.

This roadmap is directional, not a commitment. The guiding principle: **adding a
new upstream source type should never require refactoring storage, the MCP
runtime, or the dashboard.** That is enforced by the `connector.Parser`
interface — every source type translates its native description into the same
`connector.ToolBlueprint` shape.

## Now (0.1.x) — shipped

- [x] OpenAPI 3.x and Swagger 2.0 import (file, paste, URL)
- [x] Automatic tool generation with verb-based naming
- [x] Dynamic, multi-tenant MCP runtime (no per-tenant servers)
- [x] Auth providers: API key, Bearer, Basic, OAuth2 client credentials, custom headers
- [x] AES-256-GCM secrets encryption at rest
- [x] Tool management (enable/disable/rename/edit/preview)
- [x] API testing ("Run Tool") with full request/response trace
- [x] Analytics: requests, success rate, latency, top tools
- [x] Workspace-scoped multi-tenant security
- [x] Docker-first local development

## Next (0.2.x)

- [x] MCP endpoint auth (per-endpoint API keys)
- [x] Rate limiting (Redis-backed, per-IP auth + per-workspace MCP)
- [x] SSRF guard for server-side fetches
- [x] Audit log + UI
- [x] Resource deletion (integrations, tools) & endpoint enable/disable
- [x] Team management & RBAC (invites, roles, owner/admin/member)
- [x] OAuth2 authorization-code (per-user) outbound auth with PKCE + token refresh
- [x] MCP endpoint OAuth 2.1 protected-resource (RFC 9728) — Bearer JWT
      validation against an external authorization server + metadata discovery
- [ ] Per-tool rate limiting & response transformation / field filtering
- [ ] Pagination helpers for list endpoints
- [ ] Webhook → MCP (expose webhooks as callable tools + event streams)

## Later

- [x] **GraphQL → MCP** — `connector.Parser` for GraphQL SDL; Query/Mutation
      fields become tools, arguments become variables, executed as {query,
      variables} POSTs. (Proves the connector seam: no runtime/storage changes.)
- [ ] **gRPC → MCP** — parse `.proto`/reflection; RPCs become tools.
- [ ] **SOAP → MCP** — parse WSDL; operations become tools.
- [ ] **Database → MCP** — curated SQL queries / views exposed as read tools.
- [x] Spec lifecycle: drift detection (`spec/diff`) + on-demand re-sync
      (`spec/resync`) that preserves per-tool curation
- [ ] Tool versioning & change review before publish (history + scheduled re-sync)
- [ ] SSO/OIDC dashboard login + multi-workspace organizations (self-hosted)
- [x] OpenTelemetry tracing across the gateway (optional OTLP exporter)
- [ ] Ops: automated backups, master-key rotation, GDPR data export/delete,
      Helm chart / k8s manifests

## How source connectors plug in

```go
// 1. Implement the interface.
type GraphQLParser struct{}
func (GraphQLParser) SourceType() domain.SourceType { return domain.SourceGraphQL }
func (GraphQLParser) Parse(ctx context.Context, raw []byte) (*connector.Spec, error) { ... }

// 2. Register it at startup (apps/api/main.go).
parsers.Register(graphql.New())
```

No other layer changes. The runtime already knows how to advertise and execute
any `ToolBlueprint`.
