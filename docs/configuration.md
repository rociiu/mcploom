# Configuration

MCPLoom is configured entirely through environment variables, so the same binary
runs identically in local Docker, self-hosted VMs, and Kubernetes. Copy
[`.env.example`](../.env.example) to `.env` and adjust. This page is the
authoritative reference; the loader lives in `internal/config/config.go`.

> MCPLoom is fully open-source and self-hosted — there is no managed edition, so
> every setting below is one you control.

## Core

| Variable | Default | Notes |
|----------|---------|-------|
| `MCPLOOM_ENV` | `development` | `development` or `production`. Production enables Gin release mode and **requires** `MCPLOOM_JWT_SECRET`. |
| `MCPLOOM_HTTP_ADDR` | `:8080` | Listen address for the combined dashboard API + MCP endpoint. |
| `MCPLOOM_PUBLIC_BASE_URL` | `http://localhost:8080` | Externally reachable base URL. Used to render the MCP endpoint URL shown to users and as the default OAuth audience. Trailing slash is trimmed. |

## Secrets

| Variable | Required | Notes |
|----------|----------|-------|
| `MCPLOOM_MASTER_KEY` | **always** | 32-byte AES-256 key, base64 or hex. Encrypts auth profiles + OAuth tokens at rest. Generate with `make gen-key` (or `go run ./apps/api gen-key`). The API refuses to start without it. **Never commit a real key.** |
| `MCPLOOM_JWT_SECRET` | production | HMAC secret for dashboard session JWTs. Required when `MCPLOOM_ENV=production`; in development a known insecure fallback is used so the stack boots. |
| `MCPLOOM_JWT_TTL` | `24h` | Session token lifetime (Go duration, or bare integer seconds). |

> **Rotating `MCPLOOM_MASTER_KEY`** invalidates everything encrypted with the old
> key (auth profiles, OAuth tokens). There is no built-in re-encryption tool yet
> — see the roadmap. Keep the key in a secrets manager.

## Datastores

| Variable | Default | Notes |
|----------|---------|-------|
| `MCPLOOM_DATABASE_URL` | `postgres://mcploom:mcploom@localhost:5432/mcploom?sslmode=disable` | Postgres DSN (pgx). Migrations apply automatically on startup. |
| `MCPLOOM_REDIS_URL` | `redis://localhost:6379/0` | Optional. Backs rate limiting across replicas; if unreachable, an in-memory limiter is used (fine for single-node). |

## HTTP

| Variable | Default | Notes |
|----------|---------|-------|
| `MCPLOOM_CORS_ORIGINS` | `http://localhost:3000` | Comma-separated browser origins allowed to call the dashboard API. Set to your real dashboard origin in production. |
| `MCPLOOM_UPSTREAM_TIMEOUT` | `30s` | Per-call timeout for outbound REST/GraphQL requests to upstream APIs. |

## Rate limiting

| Variable | Default | Notes |
|----------|---------|-------|
| `MCPLOOM_RATELIMIT_ENABLED` | `true` | Master toggle. |
| `MCPLOOM_RATELIMIT_AUTH_PER_MIN` | `20` | Per-client-IP cap on register/login (blunts credential stuffing). |
| `MCPLOOM_RATELIMIT_MCP_PER_MIN` | `120` | Per-endpoint cap on the `/mcp/:endpointID` endpoint. |

## SSRF protection

Server-side fetches (spec-by-URL import, and optionally upstream tool calls) are
a classic SSRF vector. See [security-model.md](security-model.md).

| Variable | Default | Notes |
|----------|---------|-------|
| `MCPLOOM_SSRF_PROTECT_IMPORT` | `true` | Reject spec-URL fetches to private/loopback/link-local/metadata IPs. |
| `MCPLOOM_SSRF_PROTECT_UPSTREAM` | `false` | Apply the same guard to upstream tool calls. Off by default because self-hosted setups often legitimately target internal hosts. |
| `MCPLOOM_SSRF_ALLOW_HOSTS` | _(empty)_ | Comma-separated hostname allowlist that bypasses the guard. |

## MCP endpoint authentication

See [security-model.md](security-model.md#the-public-mcp-endpoint) and
[authentication-providers.md](authentication-providers.md).

| Variable | Default | Notes |
|----------|---------|-------|
| `MCPLOOM_MCP_REQUIRE_AUTH` | `false` | When `true`, every MCP request needs a valid endpoint key even for workspaces with none. When `false`, a workspace with no keys is open (creating the first key turns enforcement on). |
| `MCPLOOM_MCP_OAUTH_ISSUER` | _(empty)_ | Set to make `/mcp/:endpointID` an OAuth 2.1 protected resource (RFC 9728): it accepts Bearer JWTs from this authorization server alongside static keys. Empty disables OAuth. |
| `MCPLOOM_MCP_OAUTH_AUDIENCE` | `MCPLOOM_PUBLIC_BASE_URL` | Expected `aud` claim on presented JWTs. |
| `MCPLOOM_MCP_OAUTH_JWKS_URL` | _(discovered)_ | Override JWKS discovery; otherwise it is read from the issuer's well-known metadata. |

## Observability

| Variable | Default | Notes |
|----------|---------|-------|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | _(empty)_ | OTLP/HTTP endpoint (e.g. `http://otel-collector:4318`) to enable OpenTelemetry tracing. No-op when empty. Prometheus metrics at `/metrics` are always on. See [observability.md](observability.md). |

## Frontend (dashboard)

| Variable | Default | Notes |
|----------|---------|-------|
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | URL the browser uses to reach the API. Baked in at build time. |

## Minimum to run

For a local single-node test you only need a master key and a database:

```bash
MCPLOOM_MASTER_KEY=$(go run ./apps/api gen-key)
MCPLOOM_DATABASE_URL="postgres://$(whoami)@localhost:5432/mcploom?sslmode=disable"
```

Everything else has a working default. For a real deployment also set
`MCPLOOM_ENV=production`, `MCPLOOM_JWT_SECRET`, `MCPLOOM_PUBLIC_BASE_URL`, and
`MCPLOOM_CORS_ORIGINS`.
