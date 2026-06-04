# MCPLoom Documentation

MCPLoom is a fully open-source, self-hosted service that turns a REST or GraphQL
API into a hosted, multi-tenant MCP endpoint. You run it yourself under the MIT
license — there is no managed or paid edition.

## Start here

- [Getting started](getting-started.md) — bring it up and call a tool in ~5 min.
- [Installation](installation.md) — Docker and from-source.
- [Configuration](configuration.md) — every environment variable.

## Using MCPLoom

- [Creating integrations](creating-integrations.md) — import specs, curate tools,
  re-sync / drift detection.
- [Authentication providers](authentication-providers.md) — outbound auth to
  upstream APIs (API key, Bearer, Basic, OAuth2 client-credentials & per-user
  authorization-code, custom headers).
- [MCP usage](mcp-usage.md) — connect Claude, Cursor, and other MCP clients.
- [Resources & prompts](resources-and-prompts.md) — expose read-only data and
  prompt templates, not just tools.
- [Team management & roles](team-management.md) — invites and RBAC.

## Operating it

- [Docker setup](docker.md) — the compose stack and production notes.
- [Security model](security-model.md) — tenancy, secrets, MCP endpoint auth
  (access keys + OAuth 2.1 protected resource), SSRF.
- [Observability](observability.md) — metrics, tracing, health/readiness probes.

## Contributing & internals

- [Local development](local-development.md) — dev loop and running the tests.
- [Architecture](architecture.md) — how the pieces fit; the connector seam.
- [sqlc](sqlc.md) — the optional type-safe query scaffold.
- [Implementation plan](IMPLEMENTATION_PLAN.md) — historical roadmap & audit.

See also the repo root: [README](../README.md), [ROADMAP](../ROADMAP.md),
[CONTRIBUTING](../CONTRIBUTING.md), [SECURITY](../SECURITY.md),
[CHANGELOG](../CHANGELOG.md).
