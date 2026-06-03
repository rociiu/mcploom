# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project follows
semantic versioning once it reaches 1.0.

## [Unreleased]

### Added
- OpenAPI 3.x / Swagger 2.0 import (file, paste, URL) with automatic tool
  generation and verb-based naming.
- Dynamic, multi-tenant MCP runtime; one process serves every workspace.
- Outbound auth providers: API key, Bearer, Basic, OAuth2 client-credentials,
  custom headers. Secrets encrypted at rest (AES-256-GCM).
- Tool management, API testing ("Run Tool"), and an MCP Playground with
  schema-driven argument forms.
- Analytics (requests, success rate, latency, top tools) and an audit log.
- Workspace-scoped multi-tenant security; team management with owner/admin/member
  roles and token-based invitations.
- Per-endpoint MCP API keys; Redis-backed rate limiting (in-memory fallback);
  SSRF guard for server-side fetches.
- GraphQL → MCP connector (proves the source-connector extension seam).
- Prometheus metrics at `/metrics` and optional OpenTelemetry tracing.
- Docker-first local development; CI (gofmt/vet/test + frontend typecheck/test/build).

### Fixed
- Outbound auth providers are now cached per integration, so OAuth2
  client-credentials tokens are reused across calls instead of re-fetched on
  every invocation.
- `integrations.openapi_spec` stored as TEXT (was JSONB), fixing YAML OpenAPI
  and GraphQL SDL imports.
- List endpoints return `[]` instead of `null` when empty.

[Unreleased]: https://github.com/mcploom/mcploom/commits/main
