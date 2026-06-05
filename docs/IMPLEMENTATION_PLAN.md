# Implementation Plan

**Current status:** the original 10-feature spec is complete, and Milestones A–E
have all shipped — audit logging, resource lifecycle, MCP endpoint enable/disable,
graceful shutdown, CI, rate limiting, SSRF guard, per-endpoint MCP auth, RBAC/
teams, marketing pages, frontend tests, schema-driven Playground + toasts +
mobile nav, pagination, the GraphQL→MCP connector, Prometheus metrics + optional
OTel tracing, and an sqlc adoption scaffold.

A post-launch audit (below) tracked twelve follow-ups (F1–F12); **F1–F6, F11,
F12 are done**. Remaining open items: **F7–F10** (ops/polish) and Go-only CI lint
(web ESLint deferred). See "Post-audit backlog".

The whole suite is green: `gofmt`, `go vet`, `staticcheck`, the full Go unit +
integration suite, and the frontend (typecheck + Vitest + build).

Effort key: **S** ≈ <½ day, **M** ≈ 1–2 days, **L** ≈ 3–5 days.

---

## Milestone A — Finish the 0.1 spec (do first)

Goal: every delivered feature is complete and resources have a full lifecycle.

### A1. Audit logging — completes Feature 8 · **M** · ✅ DONE
- `store`: `InsertAuditLog(ctx, AuditLog)` and `ListAuditLogs(ctx, workspaceID, limit, offset)`.
- Emit events from handlers (best-effort, never blocking): integration created,
  spec imported, auth configured, tool enabled/disabled/renamed, endpoint
  toggled, workspace/member changes. Put the emit in one helper:
  `s.audit(c, action, target, metadata)`.
- `GET /api/v1/workspaces/:workspaceID/audit-logs` (paginated).
- Frontend: an "Activity" card on Settings (or a new tab).
- **Acceptance:** importing a spec writes an audit row; integration test asserts it.

### A2. Resource lifecycle / DELETE · **M** · ✅ DONE (integrations + tools; workspace delete deferred)
- `store`: `DeleteIntegration` (FK-cascades its tools + auth profile),
  `DeleteTool`, optionally `DeleteWorkspace` (owner-only). All workspace-scoped.
- Routes: `DELETE .../integrations/:id`, `DELETE .../tools/:id`. Call
  `runtime.Invalidate(workspaceID)` after.
- Frontend: delete buttons with a confirm dialog on integrations + tool rows.
- **Acceptance:** deleting an integration removes its tools; a cross-tenant
  delete returns 404; new integration test covers it.

### A3. MCP endpoint enable/disable — completes "Publish" · **S** · ✅ DONE
- `store`: `SetEndpointEnabled(ctx, workspaceID, bool)`.
- `PATCH .../endpoint { "enabled": false }`; `runtime.Invalidate` on change.
- Wire the Settings toggle (currently display-only).
- **Acceptance:** disabling makes `/mcp/:endpointID` return 403 (already enforced in
  `handleMCP`); toggling round-trips.

---

## Milestone B — Production hardening

### B1. Graceful shutdown · **S** · ✅ DONE
- `Server.Run` should own an `*http.Server`; on SIGINT/SIGTERM call
  `srv.Shutdown(ctx)` with a timeout, then `store.Close()`. Replace the
  `os.Exit(0)` in `apps/api/main.go`.
- **Acceptance:** SIGTERM drains in-flight requests before exit.

### B2. Rate limiting (wire Redis at last) · **M** · ✅ DONE
- New `internal/ratelimit` package: token-bucket/fixed-window backed by
  `go-redis`, with an in-memory fallback when Redis is unreachable (so the
  self-hosted single-node case needs no Redis).
- Middleware: per-endpoint limit on `/mcp/:endpointID`, per-IP limit on
  `/auth/*`. Config: `MCPLOOM_RATELIMIT_*`.
- **Acceptance:** exceeding the limit returns 429; unit test with the in-memory
  backend; documented in `docs/`.

### B3. SSRF guard for spec fetch · **S** · ✅ DONE
- In `handlers_integrations.fetchSpec`, resolve the host and reject
  private/loopback/link-local/metadata ranges (169.254.0.0/16, 10/8, etc.).
  Add an optional allowlist (`MCPLOOM_SSRF_ALLOW_HOSTS`) for operators who need
  to reach specific internal hosts. Apply the same policy to the executor behind
  a config flag.
- **Acceptance:** fetching `http://169.254.169.254/...` is rejected; test covers
  the IP classifier.

### B4. CI · **S** · ✅ DONE
- `.github/workflows/ci.yml`: `gofmt -l` check, `go vet`, `go test` with a
  Postgres service (`MCPLOOM_TEST_DATABASE_URL`), and `apps/web` typecheck +
  build. Cache Go and npm.
- **Acceptance:** workflow is green on a clean checkout.

---

## Milestone C — Security on the MCP surface + multi-user

### C1. Per-endpoint MCP authentication (ROADMAP 0.2.x) · **M** · ✅ DONE
- Issue hashed API keys per `mcp_endpoint`; require `Authorization` (or a query
  token) on `/mcp/:endpointID`; manage (create/revoke) in the dashboard. Keep an
  "open" mode for trusted self-hosted setups.
- **Acceptance:** missing/invalid key → 401; valid key works; keys are stored
  hashed, shown once.

### C2. Team management / RBAC · **L** · ✅ DONE
- Invite members by email, accept flow, enforce the existing
  `owner|admin|member` roles on destructive ops (delete workspace = owner only).
- **Acceptance:** a `member` cannot delete the workspace or rotate endpoint keys.

---

## Milestone D — Frontend completeness & polish

- **D1 · S · ✅ DONE** — Marketing `/docs` route (shared marketing header/footer;
  `/docs` is a hub linking to the repo docs). (A `/pricing` route was added then
  later removed — MCPLoom is fully open-source self-hosted with no paid tiers.)
- **D2 · M · ✅ DONE** — Vitest + React Testing Library: tests for `lib/api.ts`
  (success / ApiError / auth header) and `SchemaForm` (typed values, required,
  empty); `npm test` wired into CI.
- **D3 · M · ✅ DONE** — Schema-driven Playground forms (Form/Raw JSON toggle),
  a toast system wired into dashboard mutations, and a responsive mobile sidebar
  (drawer + hamburger). (Optimistic tool toggle skipped — toasts cover the
  feedback need.)

---

## Milestone E — Roadmap / scale

- **E1 · S · ✅ DONE** — `limit`/`offset` pagination on list endpoints (tools,
  integrations; audit-logs already paginated), clamped in the store
  (default 100, max 500).
- **E2 · L · ✅ DONE** — **GraphQL → MCP** connector: `internal/graphql` parses
  SDL into tools; a generic `request_template` on tools lets the executor POST
  `{query, variables}` to the GraphQL endpoint. Wizard gained a source-type
  selector. Unit + e2e tested. (Storage/runtime needed only the additive
  request_template column — the seam held.)
- **E3 · M · ✅ DONE** — `internal/observability`: Prometheus metrics at
  `/metrics` (HTTP request count + latency by route/status, tool-invocation
  counter) via gin middleware; optional OpenTelemetry tracing (otelgin +
  OTLP/HTTP exporter, no-op unless `OTEL_EXPORTER_OTLP_ENDPOINT` is set).
- **E4 · M (optional) · ✅ SCAFFOLDED** — sqlc adoption scaffold (`sqlc.yaml`,
  `internal/store/queries/*.sql`, `make sqlc`, `docs/sqlc.md`). Schema is read
  from the up-migrations so it never drifts. The hand-written pgx store remains
  the source of truth; a full migration has no functional gain and is deferred
  (and the `sqlc` binary isn't available in this environment). The scaffold
  makes the documented stack choice a low-risk, incremental option.

---

## Shipped milestones

- **`0.1.1`** — A1+A2+A3+B1+B4: original spec finished (audit, lifecycle, publish
  control), graceful shutdown, CI.
- **`0.2.0`** (security) — B2 rate limiting, B3 SSRF guard, C1 per-endpoint MCP auth.
- **Milestone C2/D/E** — RBAC/teams, frontend polish, pagination, GraphQL connector,
  observability, sqlc scaffold.
- **Audit follow-ups** — F1 (auth provider caching), F2 (.dockerignore), F3 (unit
  tests), F4 (Go staticcheck in CI), F5 (frontend 401 handling), F6 (compose env),
  F11 (SECURITY/CHANGELOG), F12 (README fix).

## Testing expectations for each item
- Backend logic → table-driven unit tests; anything touching HTTP/store/runtime →
  extend the integration suite (`internal/server/server_integration_test.go`).
- Preserve the invariants in `AGENTS.md`: workspace scoping, secrets never
  leaving the server, and `runtime.Invalidate` after any tool/auth/integration/
  endpoint mutation. Keep `TestCrossTenantIsolation` and `TestEndToEndFlow` green.

---

## Post-audit backlog (2026-06-04)

All plan items A–E are complete. A project + docs audit surfaced the following,
prioritized. Nothing here is a regression; these are gaps/hardening.

### P0 — correctness & build
- **F1 · OAuth2 token cache is defeated.** `store.ResolveExecution` calls
  `auth.Build` on *every* invocation (per MCP call and per run-tool), so the
  `OAuth2ClientCredentials` provider — and its token cache — is recreated each
  time, fetching a fresh token from the IdP on every upstream request (latency +
  risk of IdP rate-limiting) and re-decrypting secrets each call. Fix: cache
  built providers keyed by integration id + auth-profile `updated_at` (add the
  column to the read), invalidated on auth change, or use a shared token cache.
  **✅ DONE:** `store` now caches built providers per integration keyed by
  `auth_profiles.updated_at` (self-correcting across replicas; evicted on
  integration delete). Verified by `TestOAuth2ProviderCachedAcrossCalls`
  (one token fetch across 3 calls; re-fetch after an auth change).
- **F2 · No `.dockerignore`.** `Dockerfile.api` does `COPY . .`, so the Go build
  context includes `apps/web/node_modules`, `.next`, and `.git`.
  **✅ DONE:** added `.dockerignore` — build context dropped from ~505 MB to ~1 MB.

### P1 — robustness & ops
- **F3 · ✅ DONE (pure pkgs) — unit tests.** Added table-driven tests for
  `config.Load` (defaults / required errors / env overrides), `domain.Role`
  (rank/AtLeast) + `EndpointKey.Active`, and `connector.Registry`. `internal/store`
  remains covered via the integration suite (store-specific unit tests still a
  nice-to-have but lower value given the e2e coverage).
- **F4 · ✅ DONE (Go) — CI lint.** Added `staticcheck` to the backend CI job
  (verified clean locally). Web ESLint deferred (the build already type-checks;
  flagged as follow-up to avoid a blind eslint setup).
- **F5 · ✅ DONE — global 401 handling.** `lib/api.ts` clears the token and
  redirects to `/login?next=…` on a 401 to an *authenticated* request (login/
  register failures fall through to the thrown error).
- **F6 · ✅ DONE — docker-compose env passthroughs** for rate-limit, SSRF,
  `MCPLOOM_MCP_REQUIRE_AUTH`, and `OTEL_EXPORTER_OTLP_ENDPOINT` (with defaults).
- **F7 · ✅ DONE — liveness vs readiness.** `/livez` (process up, no DB) and
  `/healthz` (pings DB) both exist — ready for k8s probes.

### P2 — product polish & docs
- **F8 · Analytics timeseries is unused.** `analyticsApi.timeseries` exists but no
  chart renders it on the dashboard — render a simple requests/day chart or
  remove the dead client method.
- **F9 · ✅ DONE — Agent (MCP) tool calls now counted in Prometheus.** Added a
  `source` label to `mcploom_tool_invocations_total` (values `"dashboard"` and
  `"mcp"`), and fixed keyID context propagation from Gin to mcp-go so analytics
  correctly attributes MCP calls to the endpoint key used.
- **F10 · ✅ DONE — Frontend lists paginate.** Tools, integrations, audit logs,
  and the Playground tool selector all use `useInfiniteQuery` with "Load more".
- **F11 · ✅ DONE** — added `SECURITY.md` (reporting policy) and `CHANGELOG.md`
  (Keep a Changelog format).
- **F12 · ✅ DONE** — README quickstart now shows three real key-generation
  options (`make gen-key` / `openssl` / Docker `urandom`); placeholder removed.

### P3 — future features (roadmap)
- Per-tool rate limiting & response transformation/field filtering; Webhook →
  MCP; gRPC/SOAP connectors; master-key rotation tooling; SSO/OIDC dashboard
  login. (All shipped in the single self-hosted codebase — MCPLoom has no
  managed/paid edition.)

**Remaining:** F8 (analytics chart — already works; just needs confirmation it
was in scope) and web ESLint (rounds out F4). Then the P3 roadmap features.

---

## Product / feature-completeness audit (2026-06-04)

Question: are the current features enough for a self-hosted REST/GraphQL → MCP
gateway that teams can run in production?

**Goal.** MCPLoom is a **fully open-source, self-hosted** service (MIT). There is
no managed or paid edition; the bar is "good enough to self-host and run in
production," not "commercially competitive SaaS."

**Verdict.** What exists is a credible **OSS v1**: REST + GraphQL → MCP,
multi-tenant runtime, 6 outbound auth strategies, encrypted secrets, RBAC/teams,
rate limiting, SSRF guard, per-endpoint keys, OAuth 2.1 protected resource,
analytics, audit log, metrics. That's enough to self-host and to wrap
**service-to-service** APIs. The gaps below are about wrapping more real-world
user-facing APIs well and rounding out self-hosted ops. By tier:

### Tier 1 — needed to work well on real APIs
- **G1 · Delegated / per-user auth. ✅ DONE.** `oauth2_authorization_code` is now
  wired end to end: provider with PKCE + token refresh (`internal/auth`), per-user
  encrypted token persistence + single-use state round-trip (`oauth_tokens` /
  `oauth_states`, migration 11), and HTTP flow — `POST …/oauth/authorize`,
  public `GET /oauth/callback`, `…/oauth/status`, `…/oauth/token` (disconnect).
  The run-tool path tags the context with the caller's identity so each user's
  token is used; the unauthenticated MCP endpoint errors (no end-user identity).
  Dashboard wizard gained a **Connect account** button. Covered by auth unit
  tests + `TestOAuth2AuthorizationCodeFlow`. Still missing (future): AWS SigV4,
  mTLS, request signing.
- **G2 · Agent-grade tool curation.** A 200-operation spec becomes 200 tools,
  which degrades agent performance and blows the context budget. Need:
  select/deselect which operations become tools, tags / tool-sets, per-parameter
  overrides (defaults, hide, constrain), and **response shaping** (truncate large
  responses, JSONPath projection) to control tokens. (Rename/description editing
  already exists.)
- **G3 · Runtime resilience.** Executor has a timeout only — no retries/backoff
  on idempotent calls, per-tool timeout overrides, response caching, or circuit
  breaking. Agents amplify upstream flakiness.

### Tier 2 — MCP protocol depth & client compatibility
- **G4 · MCP-native auth (OAuth 2.1 protected-resource). ✅ DONE.** When
  `MCPLOOM_MCP_OAUTH_ISSUER` is set, `/mcp/:endpointID` becomes an RFC 9728 protected
  resource: `internal/mcpauth` validates Bearer JWTs against the external
  authorization server's JWKS (signature/iss/aud/exp; symmetric+none rejected;
  JWKS cached + rotation-aware), 401s carry a `resource_metadata` challenge, and
  `/.well-known/oauth-protected-resource/mcp/:endpointID` advertises the AS. Static
  endpoint keys still work side by side. Covered by the `mcpauth` unit tests +
  `TestMCPProtectedResourceOAuth`. (MCPLoom is a resource server, not itself an
  authorization server — issuing tokens would be a separate, larger effort.)
- **G5 · Resources & prompts. ✅ DONE.** The MCP server now advertises resources
  (read-only data) and prompt templates alongside tools — full CRUD endpoints,
  `resources/list|read` and `prompts/list|get` over MCP (with `{{.var}}`
  rendering), backed by the `resources`/`prompts` tables (migration 9).
- **G6 · Structured tool output. ✅ DONE.** Tools carry an output schema; the
  runtime returns structured content and honors `isError` semantics.

### Tier 3 — self-hosted org & access management (optional)
- **G8 · SSO/OIDC** dashboard login and org → multi-workspace hierarchy, useful
  for larger self-hosted teams. (SCIM optional.)
- **G9 · Usage analytics per key/tool. ✅ DONE (core).** Key-scoped and per-tool
  usage queries + endpoints and error-spike alert checks shipped; exportable
  reports remain a nice-to-have.
- *(Dropped: billing/metering/plans/quotas — MCPLoom is not a paid product.)*

### Tier 4 — lifecycle & ops
- **G10 · Spec lifecycle. ✅ DONE (core).** On-demand drift detection + re-sync:
  integrations remember their source `spec_url` (migration 12); `POST
  …/spec/diff` previews added/removed/changed tools without mutating;
  `POST …/spec/resync` applies the new spec while **preserving per-tool curation**
  (enabled/tags/tool_set/response_shape/retry) for tools that still exist
  (`store.ResyncTools`, vs the wipe-and-recreate `ReplaceTools` used on first
  import). Dashboard integrations list gained a re-sync button (shown when a
  `spec_url` exists) that previews the diff and confirms before applying. Covered
  by `TestDiffSpec`/`TestJSONEqual` (pure) + `TestSpecLifecycleResync` (e2e,
  asserts curation is preserved). Still future: spec *versioning* history and
  *scheduled* auto re-sync (currently manual/on-demand).
- **G11 · Compliance/ops:** automated backups, master-key rotation, data
  export/delete (GDPR), Helm chart / k8s manifests, audit-log export & retention.

**Recommended focus to reach "enough":**
- *Core job (mostly done):* **G1** (authorization-code auth), **G2** (tool
  curation), **G3** (resilience), **G6** (structured output) — all shipped.
- *Self-hosted ops & teams:* **G11** (backups, key rotation, GDPR export, Helm)
  and optionally **G8** (SSO/OIDC + orgs) round out a production self-host.

---

## Open-source readiness (2026-06-04)

Audited the repo as an OSS project. Community-health text files already existed
(LICENSE/MIT, README, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, CHANGELOG,
ROADMAP, AGENTS).

**Added this pass:**
- `.github/ISSUE_TEMPLATE/` (bug + feature YAML forms + `config.yml` routing
  security to the policy and questions to Discussions), `PULL_REQUEST_TEMPLATE.md`,
  `CODEOWNERS` (placeholder team).
- `.github/dependabot.yml` (gomod, npm, github-actions, docker — weekly, grouped).
- `.editorconfig`, `.gitattributes` (LF normalization + generated-file marks),
  `apps/web/.nvmrc` + `engines.node>=22`, `SUPPORT.md`.
- README badges (CI, license, Go, PRs-welcome).

**Still recommended (deferred):**
- **Release automation** — tag → build + publish container images (GHCR) and
  binaries (e.g. GoReleaser). Needs registry secrets; left as a follow-up.
- **Web ESLint config** — pairs with F4 (Go staticcheck already in CI).
- Replace `CODEOWNERS`/badge org placeholders (`mcploom/…`) with the real repo;
  enable branch protection requiring the CI check.
- Optional: `FUNDING.yml`, `GOVERNANCE.md`/`MAINTAINERS`, README screenshots/GIF,
  and publishing the dashboard API as an OpenAPI doc.
