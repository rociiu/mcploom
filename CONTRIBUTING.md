# Contributing to MCPLoom

Thanks for your interest in improving MCPLoom! This project is built to be
maintained by a community for years, so we value clarity and small, reviewable
changes over cleverness.

## Ways to contribute

- **Bug reports** — open an issue with steps to reproduce.
- **Features** — open a discussion or issue first so we can agree on the shape.
- **Docs** — improvements to `docs/` are always welcome.
- **Source connectors** — new upstream types (GraphQL, gRPC, SOAP, …) plug in
  via the `connector.Parser` interface; see [ROADMAP.md](ROADMAP.md).

## Development setup

Prerequisites: Go 1.25+, Node 22+, Docker, and a local Postgres (or use the
docker-compose stack).

```bash
cp .env.example .env
make gen-key            # paste the output into MCPLOOM_MASTER_KEY in .env
docker compose up --build
```

Run the backend directly:

```bash
make run                # API on :8080
make web                # Next.js dev server on :3000
```

## Testing

```bash
make test               # Go unit tests (no database required)
make test-integration   # full HTTP/MCP flow against Postgres
make vet                # go vet
go run honnef.co/go/tools/cmd/staticcheck@v0.7.0 ./...   # static analysis (CI enforces this)
cd apps/web && npm test && npm run typecheck             # frontend
```

Integration tests are skipped unless `MCPLOOM_TEST_DATABASE_URL` is set. They
drop and recreate the schema, so point them at a throwaway database. CI runs all
of the above (gofmt, vet, staticcheck, Go tests, and the web typecheck/test/build).

## Coding guidelines

- **Go**: keep packages cohesive and dependency-light. Every workspace-scoped
  query must include `workspace_id`. Secrets must never be logged or returned
  to clients. Run `gofmt`/`go vet` before pushing.
- **Frontend**: TypeScript, React function components, Tailwind + shadcn/ui.
  Keep API access in the typed client (`apps/web/lib/api`).
- **Commits**: small and focused. Reference the issue you're closing.
- **Tests**: add coverage for new behavior. Parsers and auth providers in
  particular should have table-driven tests.

## Pull request checklist

- [ ] `make test` and `make vet` pass.
- [ ] New behavior has tests.
- [ ] Docs updated if you changed a public surface (API, config, CLI).
- [ ] No secrets, credentials, or `.env` files committed.

## Architecture in one paragraph

The backend is a single Go process that serves both the dashboard API and the
multi-tenant MCP endpoint. Upstream descriptions (OpenAPI today) are parsed by a
`connector.Parser` into source-agnostic tool blueprints, persisted, and served
dynamically by the MCP runtime, which constructs authenticated HTTP requests via
the `auth.AuthProvider` strategy. See [docs/architecture.md](docs/architecture.md).

By participating you agree to abide by our
[Code of Conduct](CODE_OF_CONDUCT.md).
