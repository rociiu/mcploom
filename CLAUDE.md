# CLAUDE.md

This project's agent guidance lives in **[AGENTS.md](AGENTS.md)** — read it first.
It covers commands, repo layout, architecture invariants, non-obvious decisions,
and how to extend the system. This file adds only Claude Code–specific notes.

## TL;DR

Conduit = REST API → hosted multi-tenant **MCP** endpoint. One Go process serves
the dashboard API *and* every workspace's MCP endpoint. Go backend + Next.js 16
frontend. Full details in `AGENTS.md`, `README.md`, and `docs/architecture.md`.

## Fast verification loop

```bash
gofmt -w . && go vet ./... && make test     # backend (no DB)
# touched HTTP/store/runtime? also:
createdb conduit_test 2>/dev/null; \
CONDUIT_TEST_DATABASE_URL="postgres://$(whoami)@localhost:5432/conduit_test?sslmode=disable" go test ./... -count=1
# touched frontend?
cd apps/web && npm run build
```

A local Postgres is available in this environment; `conduit_test` is the scratch
database the integration tests use (they drop/recreate the schema each run).

## Before you finish — checklist

- `gofmt -w .` (the formatter rewrites alignment; always run it so diffs stay clean).
- `make vet` and `make test` green.
- Preserve the invariants in `AGENTS.md` — especially **workspace scoping**,
  **secrets never reaching the client**, and **`runtime.Invalidate` after any
  tool/auth/integration mutation**. `TestCrossTenantIsolation` and
  `TestEndToEndFlow` are the canaries.
- Match surrounding style: dependency-light packages, `domain` imports nothing,
  table-driven tests for parsers/auth providers.

## Things not to "fix" without reason

- The **custom map-based OpenAPI parser** (`internal/openapi`) is deliberate
  (offline-testable, handles 2.0 + 3.x in one path) — not an oversight.
- The **embedded auto-migrator** coexisting with the `golang-migrate` CLI is
  intentional; they track migrations independently.
- Go directive is **1.25** (required by `mcp-go`). Don't downgrade.

## Commit policy

Only commit/push when the user explicitly asks. The repo may have no commits yet;
if asked to commit, branch first (don't commit straight to `main`).
