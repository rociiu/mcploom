# Getting Started — run it and call a tool

This is an end-to-end test drive: bring the stack up, import a sample API, and
call a generated tool over MCP. It takes about five minutes and needs only
Docker. For other ways to run MCPLoom see [installation.md](installation.md).

## 1. Start the stack

```bash
git clone https://github.com/mcploom/mcploom.git
cd mcploom
cp .env.example .env

# Set a master key in .env (any one of these):
make gen-key                          # if Go is installed
openssl rand -base64 32               # or with OpenSSL
# paste the output into MCPLOOM_MASTER_KEY=... in .env

docker compose up --build
```

When it's up:

- Dashboard → <http://localhost:3000>
- API + MCP → <http://localhost:8080>

Quick health check:

```bash
curl -s http://localhost:8080/livez    # {"status":"ok"} — process is up
curl -s http://localhost:8080/healthz  # also pings the database
```

## 2. Create an account and workspace

Open the dashboard, **register** (the first account is just a normal user — this
is your self-hosted instance, so there's no signup gate), then **create a
workspace**. Each workspace gets its own MCP endpoint at
`/mcp/<workspace-slug-endpoint-id>`.

## 3. Import the sample API

The repo ships a sample spec at
[`examples/petstore.openapi.yaml`](../examples/petstore.openapi.yaml).

In the dashboard: **New integration** → give it a name → on the spec step choose
**Paste** and paste the file's contents (or **URL** if it's reachable). MCPLoom
parses it and generates one tool per operation (`GET /pets` → `get_pets`, etc.).

Skip the auth step for the sample (the demo API needs none), then **publish**.

> Prefer the API? The same flow is: `POST /api/v1/auth/register` →
> `POST /api/v1/workspaces` → `POST /api/v1/workspaces/{id}/integrations` →
> `POST /api/v1/workspaces/{id}/integrations/{intId}/import` with
> `{"spec": "<yaml>"}`. See [creating-integrations.md](creating-integrations.md).

## 4. Try a tool in the Playground

Open **Playground**, pick a generated tool, fill in the arguments from its
schema, and run it. You'll see the exact upstream request, the response, status,
headers, and latency — the same path an agent gets.

## 5. Call it over MCP

Your endpoint is live. Find the exact URL on the dashboard (Settings), then:

```bash
curl -s http://localhost:8080/mcp/<workspace-slug-endpoint-id> \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

That lists every enabled tool. To call one, use `tools/call` with `name` and
`arguments`. Full client setup (Claude, Cursor, OpenAI Agents) is in
[mcp-usage.md](mcp-usage.md).

## 6. Point an agent at it

Add the endpoint to any MCP client. For Claude Desktop / Claude Code:

```json
{
  "mcpServers": {
    "petstore": {
      "type": "streamable-http",
      "url": "http://localhost:8080/mcp/<workspace-slug-endpoint-id>"
    }
  }
}
```

## Next steps

- Protect the endpoint with an access key or OAuth — [security-model.md](security-model.md).
- Wire real upstream auth — [authentication-providers.md](authentication-providers.md).
- Curate which operations become tools and shape responses —
  [creating-integrations.md](creating-integrations.md).
- Keep a spec current — re-sync & drift detection in
  [creating-integrations.md](creating-integrations.md#drift-detection--re-sync-spec-lifecycle).

## Running the tests

```bash
make test                 # Go unit tests (no database)
make test-integration     # full flow against Postgres (set DB_URL if needed)
cd apps/web && npm test   # frontend unit/component tests
```

See [local-development.md](local-development.md) for the from-source dev loop.
