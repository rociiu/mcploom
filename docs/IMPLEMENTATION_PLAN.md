# Implementation Plan

Status as of the initial commit. The original 10-feature spec is ~95% complete
(Features 1–7, 9, 10 done and tested; Feature 8 partial — `ToolInvocation`
analytics work, `AuditLog` does not). This plan sequences the work to close the
remaining spec gaps, harden for production, and then advance the roadmap.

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
- **Acceptance:** disabling makes `/mcp/:slug` return 403 (already enforced in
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
- Middleware: per-workspace limit on `/mcp/:slug`, per-IP limit on
  `/auth/*`. Config: `MCPLOOM_RATELIMIT_*`.
- **Acceptance:** exceeding the limit returns 429; unit test with the in-memory
  backend; documented in `docs/`.

### B3. SSRF guard for spec fetch · **S** · ✅ DONE
- In `handlers_integrations.fetchSpec`, resolve the host and reject
  private/loopback/link-local/metadata ranges (169.254.0.0/16, 10/8, etc.).
  Add an optional allowlist for the managed edition. Apply the same policy to
  the executor behind a config flag.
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
  token) on `/mcp/:slug`; manage (create/revoke) in the dashboard. Keep an
  "open" mode for trusted self-hosted setups.
- **Acceptance:** missing/invalid key → 401; valid key works; keys are stored
  hashed, shown once.

### C2. Team management / RBAC · **L** · ✅ DONE
- Invite members by email, accept flow, enforce the existing
  `owner|admin|member` roles on destructive ops (delete workspace = owner only).
- **Acceptance:** a `member` cannot delete the workspace or rotate endpoint keys.

---

## Milestone D — Frontend completeness & polish

- **D1 · S · ✅ DONE** — Real `/pricing` and `/docs` routes (shared marketing
  header/footer; `/docs` is a hub linking to the repo docs).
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

## Recommended next sprint

**A1 + A2 + A3 + B1 + B4 — ✅ SHIPPED (`0.1.1`).** Finished the original spec
(audit logging, lifecycle, publish control), made shutdown safe, and added CI.

**`0.2.0` security release — ✅ SHIPPED:** B2 (rate limiting), B3 (SSRF guard),
and C1 (per-endpoint MCP authentication) are all done.

**Next up:** Milestone D (frontend polish: `/pricing` & `/docs` routes, frontend
tests, schema-driven Playground forms), or E2 (GraphQL→MCP connector —
highest-signal roadmap item), or E1 (pagination on list endpoints).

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
- **F7 · Liveness vs readiness.** Single `/healthz` pings the DB. Add a cheap
  `/livez` (process up) and keep DB checks for readiness, for k8s probes.

### P2 — product polish & docs
- **F8 · Analytics timeseries is unused.** `analyticsApi.timeseries` exists but no
  chart renders it on the dashboard — render a simple requests/day chart or
  remove the dead client method.
- **F9 · Agent (MCP) tool calls aren't counted in the Prometheus tool counter.**
  Only dashboard run-tool increments `mcploom_tool_invocations_total`; thread the
  metric into `mcp.Runtime` (it already records to the DB) for true usage.
- **F10 · Frontend lists don't paginate.** Backend supports `limit`/`offset`
  (E1); the UI renders only the first page. Add load-more once tenants grow.
- **F11 · ✅ DONE** — added `SECURITY.md` (reporting policy) and `CHANGELOG.md`
  (Keep a Changelog format).
- **F12 · ✅ DONE** — README quickstart now shows three real key-generation
  options (`make gen-key` / `openssl` / Docker `urandom`); placeholder removed.

### P3 — future features (roadmap)
- Per-tool rate limiting & response transformation/field filtering; Webhook →
  MCP; gRPC/SOAP connectors; master-key rotation tooling; managed-edition
  billing/SSO.

**Suggested next sprint:** F1 + F2 (correctness/build), then F4 + F5 + F6
(CI lint, 401 handling, compose env), then F11 + F12 (quick polish).
