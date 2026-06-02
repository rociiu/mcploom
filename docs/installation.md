# Installation

Conduit ships as a Docker stack (recommended) or as a Go binary + Next.js app
you run yourself.

## Option A — Docker (recommended)

Requirements: Docker + Docker Compose.

```bash
git clone https://github.com/conduithq/conduit.git
cd conduit
cp .env.example .env
make gen-key            # prints a key; paste into CONDUIT_MASTER_KEY in .env
docker compose up --build
```

- Dashboard → <http://localhost:3000>
- API + MCP → <http://localhost:8080>

See [docker.md](docker.md) for details and production notes.

## Option B — From source

Requirements: Go 1.25+, Node 22+, PostgreSQL 14+, Redis (optional in 0.1.x).

```bash
# 1. Configure
cp .env.example .env
export $(grep -v '^#' .env | xargs)
export CONDUIT_MASTER_KEY=$(go run ./apps/api gen-key)
export CONDUIT_DATABASE_URL="postgres://conduit:conduit@localhost:5432/conduit?sslmode=disable"

# 2. Create the database
createdb conduit   # or: psql -c 'CREATE DATABASE conduit;'

# 3. Run the API (migrations apply automatically on startup)
go run ./apps/api

# 4. Run the dashboard
cd apps/web && npm install && npm run dev
```

## Migrations

The API applies embedded migrations on startup. To manage them out-of-band with
the [golang-migrate](https://github.com/golang-migrate/migrate) CLI instead:

```bash
make migrate-up
make migrate-down
```

(Pick one strategy per deployment — the two trackers are independent.)

## Required configuration

| Variable | Required | Notes |
|----------|----------|-------|
| `CONDUIT_MASTER_KEY` | **yes** | 32-byte AES key (hex/base64). `make gen-key`. |
| `CONDUIT_JWT_SECRET` | prod | Required when `CONDUIT_ENV=production`. |
| `CONDUIT_DATABASE_URL` | yes | Postgres DSN. |

All variables and defaults are documented in [`.env.example`](../.env.example).
