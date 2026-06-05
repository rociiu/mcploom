# Resources & Prompts

Beyond tools, an MCP server can expose **resources** (read-only data an agent can
fetch) and **prompts** (reusable prompt templates). MCPLoom advertises both on
the workspace MCP endpoint alongside generated tools, so a workspace can be a
complete MCP server, not a tools-only one.

All endpoints are workspace-scoped under
`/api/v1/workspaces/{workspaceID}/...` and require a dashboard session. Changes
take effect on the live MCP endpoint immediately (the runtime is invalidated).

## Resources

A resource is addressable by a URI and returns content when read. Use them for
small, static reference data an agent may want to load into context (catalogs,
enums, policy text, etc.).

### Create

```http
POST /api/v1/workspaces/{workspaceID}/resources
{
  "name": "Supported regions",
  "uri": "mcploom://config/regions",
  "mime_type": "application/json",
  "content": ["us-east-1", "eu-west-1", "ap-south-1"]
}
```

- `uri` is unique per workspace and is what clients pass to `resources/read`.
- `mime_type` defaults to `application/json`.
- `content` is stored as-is and returned on read.

### List / delete

```http
GET    /api/v1/workspaces/{workspaceID}/resources
DELETE /api/v1/workspaces/{workspaceID}/resources/{resourceID}
```

### From an MCP client

```bash
# discover
curl -s $BASE/mcp/$ENDPOINT_ID -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"resources/list","params":{}}'

# read
curl -s $BASE/mcp/$ENDPOINT_ID -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":2,"method":"resources/read",
       "params":{"uri":"mcploom://config/regions"}}'
```

## Prompts

A prompt is a named, reusable message template clients can fetch via
`prompts/get`. Messages have a `role` (`user` | `assistant` | `system`) and
text content; templates may contain <code v-pre>{{.variable}}</code> placeholders rendered at
get-prompt time from the supplied arguments.

### Create

```http
POST /api/v1/workspaces/{workspaceID}/prompts
{
  "name": "summarize_order",
  "description": "Summarize an order for a support agent",
  "messages": [
    { "role": "system", "content": { "text": "You are a concise support assistant." } },
    { "role": "user",   "content": { "text": "Summarize order {{.order_id}} for the customer." } }
  ],
  "args_schema": {
    "type": "object",
    "properties": { "order_id": { "type": "string" } },
    "required": ["order_id"]
  }
}
```

### List / delete

```http
GET    /api/v1/workspaces/{workspaceID}/prompts
DELETE /api/v1/workspaces/{workspaceID}/prompts/{promptID}
```

### From an MCP client

```bash
# discover
curl -s $BASE/mcp/$ENDPOINT_ID -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"prompts/list","params":{}}'

# render with arguments
curl -s $BASE/mcp/$ENDPOINT_ID -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":2,"method":"prompts/get",
       "params":{"name":"summarize_order","arguments":{"order_id":"A-100"}}}'
```

## Notes

- Resources and prompts are workspace-scoped just like tools; cross-tenant access
  is structurally blocked.
- Access control is the same as the rest of the MCP endpoint — see
  [security-model.md](security-model.md) (access keys / OAuth).
- These complement tools; an agent can read resources for context, expand a
  prompt, and call tools, all from one endpoint.
