# Docker Setup

The stack is defined in [`docker-compose.yml`](../docker-compose.yml) with four
services: `frontend`, `api`, `postgres`, `redis`.

## Start

```bash
cp .env.example .env
make gen-key   # paste into MCPLOOM_MASTER_KEY
docker compose up --build
```

| Service   | Port | Image / build |
|-----------|------|---------------|
| frontend  | 3000 | `deployments/docker/Dockerfile.web` (Next.js standalone) |
| api       | 8080 | `deployments/docker/Dockerfile.api` (Go, distroless-ish alpine) |
| postgres  | 5432 | `postgres:17-alpine` |
| redis     | 6379 | `redis:7-alpine` |

`api` waits for `postgres` and `redis` healthchecks before starting, then runs
migrations automatically.

## Environment

Compose reads `.env`. The important knobs:

- `MCPLOOM_MASTER_KEY` — **must** be set; the API refuses to start without it.
- `MCPLOOM_JWT_SECRET` — set a strong value for any non-local deployment.
- `MCPLOOM_PUBLIC_BASE_URL` — the externally reachable base URL; it's used to
  render the MCP endpoint URL shown to users (e.g. `https://mcploom.example.com`).
- `NEXT_PUBLIC_API_URL` — the URL the browser uses to reach the API.

The `api` service also forwards (with safe defaults) the rate-limit
(`MCPLOOM_RATELIMIT_*`), SSRF (`MCPLOOM_SSRF_*`), MCP-auth
(`MCPLOOM_MCP_REQUIRE_AUTH`), and tracing (`OTEL_EXPORTER_OTLP_ENDPOINT`)
settings — set them in `.env` to override. See [`.env.example`](../.env.example)
for the full list, [security-model.md](security-model.md) for what they do, and
[observability.md](observability.md) for metrics/tracing.

> The Docker build context is trimmed by `.dockerignore` (no `node_modules`,
> `.next`, or `.git`), so image builds stay fast.

## Production notes

- Put a TLS-terminating reverse proxy (Caddy, nginx, Traefik) in front of both
  `frontend` and `api`. Set `MCPLOOM_ENV=production`.
- Use managed Postgres or a backed-up volume; the bundled `postgres` service is
  for development convenience.
- Set `MCPLOOM_CORS_ORIGINS` to your dashboard's real origin.
- Keep `MCPLOOM_MASTER_KEY` in a secrets manager; rotating it requires
  re-encrypting stored auth profiles.

## Building images individually

```bash
docker build -f deployments/docker/Dockerfile.api -t mcploom-api .
docker build -f deployments/docker/Dockerfile.web -t mcploom-web .
```

## Common issues

- **`api` exits immediately** → `MCPLOOM_MASTER_KEY` is empty. Run `make gen-key`.
- **Frontend can't reach API** → check `NEXT_PUBLIC_API_URL` and `MCPLOOM_CORS_ORIGINS`.
- **Migrations fail** → ensure the `postgres` volume isn't from an incompatible
  older schema; `docker compose down -v` resets it (destroys data).
