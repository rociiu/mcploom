<div align="center">

# MCPLoom

**Turn any REST API into an MCP server you host — no code, one service for every API.**

Upload an OpenAPI spec, configure auth, and get a live Model Context Protocol
endpoint that Claude, Cursor, Codex, and other agents can use immediately.

[![CI](https://github.com/rociiu/mcploom/actions/workflows/ci.yml/badge.svg)](https://github.com/rociiu/mcploom/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.25](https://img.shields.io/badge/go-1.25-00ADD8.svg)](go.mod)
[![PRs welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](CONTRIBUTING.md)

[Website](https://rociiu.github.io/mcploom/) · [Quickstart](#quickstart) · [Architecture](docs/architecture.md) · [Docs](docs/) · [Roadmap](ROADMAP.md) · [Contributing](CONTRIBUTING.md)

</div>

---

```
   REST API  ──▶  MCPLoom  ──▶  Hosted MCP Server  ──▶  Claude / Cursor / Codex / Agents
                 (you are here)
```

MCPLoom is a fully open-source, self-hosted platform in the spirit of the
self-hosted editions of Supabase, Appwrite, and Dokploy. You run it on your own
infrastructure under the MIT license — there is no managed or paid edition, and
your data never leaves your servers. A **single** MCPLoom process serves every
workspace, so there is no per-customer MCP server to deploy.

## Features

- **OpenAPI & GraphQL import** — OpenAPI 3.x / Swagger 2.0 (file, paste, or URL)
  and GraphQL SDL, via a pluggable source-connector seam.
- **Automatic tool generation** — `GET /users` → `get_users`, with input/output schemas.
- **Dynamic multi-tenant runtime** — tool calls are translated to authenticated REST calls at request time.
- **Auth providers** — API key, Bearer, Basic, OAuth2 client-credentials, OAuth2
  authorization-code (per-user, PKCE + refresh), custom headers.
- **Secrets encrypted at rest** — AES-256-GCM; secrets never reach the frontend.
- **Tool curation** — enable/disable, rename, tags/tool-sets, response shaping,
  per-tool retries; structured output schemas.
- **MCP resources & prompts** — expose read-only data and prompt templates, not
  just tools.
- **MCP endpoint auth** — per-endpoint API keys, or OAuth 2.1 protected-resource
  (RFC 9728) validating JWTs from an external authorization server.
- **Spec lifecycle** — drift detection and re-sync that preserves your curation.
- **API testing & Playground** — run tools and inspect request/response/headers/status/latency.
- **Analytics & audit log** — requests/day, success rate, latency, top tools,
  per-key usage; full audit trail.
- **Multi-tenant security** — every query is workspace-scoped; cross-tenant access is blocked.

## Screenshots

![Overview](docs/overview.png)
![Tools](docs/tools.png)

## Quickstart

Requirements: Docker (and Docker Compose).

```bash
git clone https://github.com/rociiu/mcploom.git
cd mcploom
cp .env.example .env

# Generate a 32-byte master encryption key and set it in .env as
# MCPLOOM_MASTER_KEY (any of these works):
make gen-key                                              # if Go is installed
openssl rand -base64 32                                   # or with OpenSSL
docker run --rm golang:1.25-alpine sh -c \
  'head -c32 /dev/urandom | base64'                       # or via Docker only

docker compose up --build
```

Then open:

- Dashboard: <http://localhost:3000>
- API & MCP: <http://localhost:8080>

Create an account → create a workspace → add an integration → import a spec →
configure auth → your MCP endpoint is live at:

```
http://localhost:8080/mcp/<workspace-slug-endpoint-id>
```

### Use it from an agent

Point any MCP client at the streamable-HTTP endpoint. Example (Claude Desktop / Code):

```json
{
  "mcpServers": {
    "my-api": {
      "type": "streamable-http",
      "url": "http://localhost:8080/mcp/acme-inc-ab12-7f5c9a2b4e8d1c0a9b6e3d2f"
    }
  }
}
```

See [docs/mcp-usage.md](docs/mcp-usage.md) for more clients.

## Tech stack

| Layer       | Technology |
|-------------|------------|
| Frontend    | Next.js 16, React, TypeScript, Tailwind, shadcn/ui, TanStack Query, React Hook Form, Zod |
| Backend     | Go 1.25, Gin, PostgreSQL, Redis, [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go) |
| Infra       | Docker, docker-compose |

## Repository layout

```
apps/
  api/         Go entrypoint (dashboard API + MCP endpoint)
  web/         Next.js dashboard
internal/
  config/      env configuration
  connector/   source-parser interface (extension seam for GraphQL/gRPC/…)
  openapi/     OpenAPI 3.x / Swagger 2.0 parser + tool generation
  auth/        outbound auth strategy providers
  secrets/     AES-256-GCM encryption
  mcp/         executor + multi-tenant MCP runtime
  store/       Postgres persistence (workspace-scoped)
  server/      Gin HTTP handlers + middleware
migrations/    golang-migrate SQL + embedded auto-migrator
deployments/   Dockerfiles
docs/          documentation
examples/      sample specs
```

## Documentation

Start with the [documentation index](docs/README.md), or jump in:

- [Getting started](docs/getting-started.md) — run it and call a tool in ~5 min
- [Installation](docs/installation.md) · [Configuration](docs/configuration.md) · [Docker setup](docs/docker.md)
- [Creating integrations](docs/creating-integrations.md) · [MCP usage](docs/mcp-usage.md) · [Resources & prompts](docs/resources-and-prompts.md)
- [Authentication providers](docs/authentication-providers.md) · [Security model](docs/security-model.md) · [Team management & roles](docs/team-management.md)
- [Observability](docs/observability.md) · [Architecture](docs/architecture.md) · [Local development](docs/local-development.md)

## License

[MIT](LICENSE) © The MCPLoom Authors
