# MCP Usage

Once an integration is published, your workspace has a live MCP server at:

```
{MCPLOOM_PUBLIC_BASE_URL}/mcp/{workspace_slug}-{endpoint_id}
```

The path combines the human-readable workspace slug with an opaque random
endpoint suffix. Fetch the exact URL from Settings → MCP endpoint or
`GET /api/v1/workspaces/{workspaceID}/endpoint`.

It speaks MCP over **streamable HTTP** (JSON-RPC 2.0). Every enabled tool in the
workspace is advertised; calling one proxies to the upstream REST API with auth
injected.

## Authentication

If the workspace has created an **access key** (Settings → Access keys), every
request must present it as `Authorization: Bearer <key>` (or `X-MCP-Key: <key>`,
or `?key=<key>`). A workspace with no keys is open. See
[security-model.md](security-model.md#the-public-mcp-endpoint). Add `-H
'Authorization: Bearer <key>'` to the curl examples below when a key is set.

When the operator has enabled OAuth (`MCPLOOM_MCP_OAUTH_ISSUER`), the endpoint is
an OAuth 2.1 protected resource: MCP clients that support it discover the
authorization server from the `WWW-Authenticate` challenge / the
`/.well-known/oauth-protected-resource/mcp/{workspace_slug}-{endpoint_id}` document and present a Bearer
JWT instead of a static key. Both modes work side by side.

## Quick check with curl

List tools:

```bash
curl -s http://localhost:8080/mcp/acme-inc-ab12-7f5c9a2b4e8d1c0a9b6e3d2f \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

Call a tool:

```bash
curl -s http://localhost:8080/mcp/acme-inc-ab12-7f5c9a2b4e8d1c0a9b6e3d2f \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call",
       "params":{"name":"get_users_by_id","arguments":{"id":"123"}}}'
```

## Claude Desktop / Claude Code

```json
{
  "mcpServers": {
    "acme": {
      "type": "streamable-http",
      "url": "http://localhost:8080/mcp/acme-inc-ab12-7f5c9a2b4e8d1c0a9b6e3d2f",
      "headers": { "Authorization": "Bearer mlk_your_key_here" }
    }
  }
}
```

(Omit `headers` if the endpoint has no access keys.)

## Cursor

In `~/.cursor/mcp.json` (or project `.cursor/mcp.json`):

```json
{
  "mcpServers": {
    "acme": {
      "url": "http://localhost:8080/mcp/acme-inc-ab12-7f5c9a2b4e8d1c0a9b6e3d2f",
      "headers": { "Authorization": "Bearer mlk_your_key_here" }
    }
  }
}
```

## OpenAI Agents / other SDKs

Any client that supports MCP streamable HTTP can connect using the endpoint URL.
MCPLoom runs in stateless mode, so no session bootstrap is required beyond the
standard MCP `initialize` handshake the client performs.

## The Playground

The dashboard's **Playground** (`/dashboard/playground`) lists your tools, shows
their JSON schemas, lets you fill arguments, and executes them — displaying the
request, response, headers, status, and latency. It uses the same execution path
as the MCP runtime, so what you see in the Playground is what an agent gets.

## Resources & prompts

The endpoint also serves MCP **resources** (`resources/list`, `resources/read`)
and **prompts** (`prompts/list`, `prompts/get`) when the workspace defines them —
see [resources-and-prompts.md](resources-and-prompts.md).

## Notes

- Disabled tools and disabled endpoints are not served.
- Protect the endpoint with an access key (Settings → Access keys); a workspace
  with no keys is open and reachable with just the endpoint URL.
