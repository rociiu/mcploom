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
  OAuth2 authorization-code (per-user, PKCE + token refresh), custom headers.
  Secrets encrypted at rest (AES-256-GCM).
- MCP endpoint can act as an OAuth 2.1 protected resource (RFC 9728): validates
  Bearer JWTs against an external authorization server and advertises
  protected-resource metadata, alongside static endpoint keys.
- Spec lifecycle: on-demand drift detection (`spec/diff`) and re-sync
  (`spec/resync`) that preserves per-tool curation.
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

### Changed
- Added an **integration edit page** (`/dashboard/integrations/[id]`): edit name
  and base URL, reconfigure auth (incl. OAuth connect/disconnect), re-sync or
  re-import the spec, and delete — backed by new `GET`/`PATCH` integration
  endpoints. The list now links to it via an edit action.
- Reworked the **integrations list** into searchable, expandable cards: each
  shows its source type, base URL, tool count (total/enabled), and last-synced
  time, and expands to list its tools inline — instead of a single flat row.
- Overview analytics can now be **filtered by integration** (a selector on the
  dashboard; `?integration_id=` on the summary/timeseries/top-tools endpoints).
  Invocations are attributed to their integration at write time. Also fixed
  `key_id` not being persisted on invocations, which had left per-key analytics
  empty.
- Redesigned workspace creation: a proper sidebar **workspace switcher** (dropdown
  with active indicator), a focused **create-workspace modal** with a live MCP
  endpoint preview, and a full-screen **first-run onboarding** for new users —
  replacing the easy-to-miss inline sidebar form. Adds a reusable `Dialog`
  primitive.
- Repositioned as a **fully open-source, self-hosted** service (MIT) with no
  managed or paid edition. Removed the `/pricing` page and pricing/waitlist
  references; marketing and docs now reflect self-hosting only.

### Fixed
- Tool-curation migration created a GIN index on a `uuid` column (rejected by
  Postgres), which blocked the schema from applying; and the tools query failed
  to scan a NULL `tool_set`. Both fixed so a clean checkout migrates and the
  integration suite passes.
- Outbound auth providers are now cached per integration, so OAuth2
  client-credentials tokens are reused across calls instead of re-fetched on
  every invocation.
- `integrations.openapi_spec` stored as TEXT (was JSONB), fixing YAML OpenAPI
  and GraphQL SDL imports.
- List endpoints return `[]` instead of `null` when empty.

[Unreleased]: https://github.com/mcploom/mcploom/commits/main
