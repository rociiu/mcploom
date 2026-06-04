# Installation

MCPLoom ships as a Docker stack (recommended) or as a Go binary + Next.js app
you run yourself.

## Option A — Docker (recommended)

Requirements: Docker + Docker Compose.

```bash
git clone https://github.com/mcploom/mcploom.git
cd mcploom
cp .env.example .env
make gen-key            # prints a key; paste into MCPLOOM_MASTER_KEY in .env
docker compose up --build
```

- Dashboard → <http://localhost:3000>
- API + MCP → <http://localhost:8080>

See [docker.md](docker.md) for details and production notes.

## Option B — From source

Requirements: Go 1.25+, Node 22+, PostgreSQL 14+, Redis (optional — used for
rate limiting across replicas; a single node falls back to an in-memory limiter).

```bash
# 1. Configure: copy the example and fill in .env
cp .env.example .env
make gen-key       # prints a key → set MCPLOOM_MASTER_KEY in .env
# Set MCPLOOM_DATABASE_URL in .env, e.g.
#   postgres://mcploom:mcploom@localhost:5432/mcploom?sslmode=disable

# 2. Create the database
createdb mcploom   # or: psql -c 'CREATE DATABASE mcploom;'

# 3. Run the API — it auto-loads .env and applies migrations on startup
go run ./apps/api  # or: make run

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
| `MCPLOOM_MASTER_KEY` | **yes** | 32-byte AES key (hex/base64). `make gen-key`. |
| `MCPLOOM_JWT_SECRET` | prod | Required when `MCPLOOM_ENV=production`. |
| `MCPLOOM_DATABASE_URL` | yes | Postgres DSN. |

All variables and defaults are documented in [`.env.example`](../.env.example).
