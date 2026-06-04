# Local Development

## Backend (Go)

```bash
cp .env.example .env
# Set MCPLOOM_MASTER_KEY in .env (prints a key):
make gen-key
# Point MCPLOOM_DATABASE_URL at your local Postgres, e.g.
#   postgres://$(whoami)@localhost:5432/mcploom?sslmode=disable
createdb mcploom
make run        # API on :8080 — auto-loads .env, applies migrations
```

`make run` (and `go run ./apps/api`) auto-load a `.env` from the working
directory when present; real environment variables always take precedence, so
docker-compose and production are unaffected.

Useful targets (`make help` lists all):

```bash
make test               # unit tests, no DB needed
make test-integration   # full flow against Postgres (DB_URL=...)
make vet
make gen-key
```

### Running integration tests

They are skipped unless `MCPLOOM_TEST_DATABASE_URL` is set, and they **drop and
recreate** the schema — point them at a scratch database:

```bash
createdb mcploom_test
MCPLOOM_TEST_DATABASE_URL="postgres://$(whoami)@localhost:5432/mcploom_test?sslmode=disable" \
  go test ./internal/server/ -v
```

## Frontend (Next.js)

```bash
cd apps/web
npm install
npm run dev        # http://localhost:3000
npm test           # Vitest unit/component tests
npm run typecheck  # tsc --noEmit
```

Set `NEXT_PUBLIC_API_URL=http://localhost:8080` (already in `.env.example`).

## Project conventions

- Go packages are dependency-light and cohesive; domain types live in
  `internal/domain` and depend on nothing.
- Every workspace-scoped query includes `workspace_id`.
- Secrets are never logged or returned to clients.
- Frontend API calls go through the typed client in `apps/web/lib/api`.

## Adding a migration

Create `migrations/00000N_name.up.sql` and `.down.sql`. The embedded
auto-migrator picks up new `*.up.sql` files in version order on the next start.

## Adding a source connector (GraphQL, gRPC, …)

Implement `connector.Parser`, register it in `apps/api/main.go`, and add tests.
No other layer changes. See [architecture.md](architecture.md) and
[../ROADMAP.md](../ROADMAP.md).
