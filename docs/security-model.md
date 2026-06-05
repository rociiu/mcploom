# Security Model

## Tenancy & isolation

- The **workspace** is the unit of tenancy. Every customer-owned row carries a
  `workspace_id`.
- Dashboard requests pass through `requireAuth` (validates the JWT) and, for
  workspace routes, `requireWorkspace`, which verifies the user is a member of
  the workspace in the URL. Non-members get **404** (not 403) so the existence
  of a workspace is not leaked.
- Store methods are workspace-scoped by construction: lookups include
  `WHERE ... AND workspace_id = $n`. There is no unscoped "get by id".
- Integration tests (`TestCrossTenantIsolation`) assert that one tenant cannot
  read another's resources.

## Secrets

- Outbound auth configuration (API keys, OAuth client secrets, basic-auth
  passwords) is encrypted with **AES-256-GCM** before being written to Postgres
  (`auth_profiles.config_encrypted`).
- The master key comes from `MCPLOOM_MASTER_KEY` (32 bytes, hex or base64).
  Generate one with `make gen-key`. Rotate by re-encrypting; never commit it.
- Decryption happens **only** server-side inside `store.ResolveExecution`.
  The HTTP API exposes the auth *type* but never the config. The frontend never
  receives secrets.
- For performance the decrypted config lives inside an in-memory, server-side
  auth-provider cache (e.g. a held OAuth2 token), rebuilt when the auth profile
  changes and evicted when the integration is deleted. It never leaves the
  process or reaches the database/clients in plaintext.
- Request traces shown in the dashboard **redact** `Authorization`, `Cookie`,
  and `Proxy-Authorization` headers.

## Authentication (dashboard)

- Passwords are hashed with **bcrypt** (default cost).
- Sessions are stateless **JWT** (HS256) signed with `MCPLOOM_JWT_SECRET`,
  required in production. Tokens carry the user id and an expiry (`MCPLOOM_JWT_TTL`).
- Login returns the same error whether the email is unknown or the password is
  wrong, to avoid account enumeration.

## The public MCP endpoint

- `/mcp/{workspace_slug}-{endpoint_id}` is the agent-facing surface; it has no dashboard session.
  The endpoint id suffix is an opaque random token stored as `mcp_endpoints.public_id`;
  the workspace slug prefix is only for readability.
- **Per-endpoint API keys** authenticate requests. Keys are high-entropy random
  tokens; only their SHA-256 hash is stored, and the plaintext is shown once at
  creation. Agents present a key as `Authorization: Bearer <key>` (or `X-MCP-Key`,
  or `?key=`). Keys can be created and revoked per workspace.
- **Open vs enforced:** a workspace with no active keys is *open* (reachable with
  just the endpoint URL) — creating the first key turns enforcement on. Set
  `MCPLOOM_MCP_REQUIRE_AUTH=true` to require a key even when none exist (managed
  posture). A presented key must always validate, so revoked keys are rejected.
- The endpoint's `enabled` flag still gates access independently (`403` when off).

### OAuth 2.1 protected resource (optional)

Set `MCPLOOM_MCP_OAUTH_ISSUER` to make the MCP endpoint an OAuth 2.1 protected
resource (RFC 9728), the model newer MCP clients expect:

- MCPLoom acts as a **resource server**: it accepts `Authorization: Bearer <JWT>`
  access tokens issued by the configured external **authorization server** and
  validates their signature (against the AS's JWKS, discovered from the issuer's
  well-known metadata), issuer, audience (`MCPLOOM_MCP_OAUTH_AUDIENCE`, default
  = `MCPLOOM_PUBLIC_BASE_URL`), and expiry. Symmetric/`none` algorithms are
  rejected; JWKS is cached and refreshed on key rotation.
- A 401 carries a `WWW-Authenticate: Bearer … resource_metadata="…"` challenge
  pointing at `GET /.well-known/oauth-protected-resource/mcp/{workspace_slug}-{endpoint_id}`, whose
  document advertises the authorization server — so a client can discover and
  complete the flow automatically.
- Static endpoint keys keep working alongside OAuth (a credential with two `.`
  separators is treated as a JWT, otherwise as a key), so existing integrations
  are unaffected. MCPLoom is only a resource server — it does not itself issue
  tokens.

## Outbound requests (SSRF)

Spec-by-URL import and tool execution make server-side HTTP calls, so they are a
classic SSRF vector. `internal/safehttp` mitigates this at dial time: it
resolves the target host and refuses any connection whose IP falls in a private,
loopback, link-local (incl. the `169.254.169.254` metadata address), CGNAT,
unspecified, or multicast range. It dials only a vetted IP, which also closes
the DNS-rebinding window, and rejects non-http(s) redirects.

- **Spec import** (`/integrations/:id/import` by URL) is guarded by default
  (`MCPLOOM_SSRF_PROTECT_IMPORT=true`). Self-hosters who need to import from an
  internal URL can disable it or allowlist hosts (`MCPLOOM_SSRF_ALLOW_HOSTS`).
- **Tool execution** is *not* guarded by default, since upstream base URLs may
  legitimately be internal in self-hosted setups; enable with
  `MCPLOOM_SSRF_PROTECT_UPSTREAM=true` for untrusted/managed environments.
- The guard fails closed (the request errors) when a host resolves only to
  blocked addresses.

## Response size limits

- Upstream responses are read with an 8 MiB cap; spec downloads/uploads with a
  16 MiB cap — bounding memory per request.

## Rate limiting

- Requests are rate limited with a fixed-window limiter (`internal/ratelimit`):
  **auth endpoints** (`/api/v1/auth/*`) per client IP, and the **public MCP
  endpoint** (`/mcp/{workspace_slug}-{endpoint_id}`) per endpoint URL. Over-limit
  requests get `429` with a `Retry-After` header.
- Backed by **Redis** when reachable (shared across replicas); falls back to an
  in-process limiter when no Redis is configured — so single-node deployments
  need no Redis.
- Fails **open**: if the limiter backend errors at request time, the request is
  allowed, so a limiter outage can't take down the gateway.
- Tunable via `MCPLOOM_RATELIMIT_ENABLED`, `MCPLOOM_RATELIMIT_AUTH_PER_MIN`,
  `MCPLOOM_RATELIMIT_MCP_PER_MIN`.

## Audit logging

- Security-relevant mutations are recorded per workspace in `audit_logs`
  (workspace/integration/tool create, import, auth-config, delete) with the
  acting user and a timestamp.
- Auth configuration is audited by **type only** — secret values are never
  written to the audit log.
- Writes are best-effort and never block or fail the operation they describe.
- Entries are readable via `GET /api/v1/workspaces/{id}/audit-logs` (scoped to
  members) and surfaced in the dashboard under Settings → Activity.

## Reporting vulnerabilities

See [`SECURITY.md`](../SECURITY.md). Email `security@mcploom.dev` with details;
please do not open public issues for security reports.
