# Creating Integrations

An **integration** wraps one upstream API and produces a set of MCP tools. The
dashboard walks you through a four-step wizard; this page documents the same
flow via the API.

All routes are workspace-scoped and require a `Bearer <jwt>` from login.

## Step 1 — Create the integration

```http
POST /api/v1/workspaces/{workspaceID}/integrations
{ "name": "Acme API", "base_url": "https://api.acme.com", "source_type": "rest" }
```

`base_url` is optional — if your spec declares a server URL, MCPLoom uses it.
`source_type` defaults to `rest`.

### GraphQL integrations

Set `source_type: "graphql"` and point `base_url` at the GraphQL endpoint. In
step 2, provide a GraphQL **SDL** schema instead of OpenAPI. Each `Query`/
`Mutation` field becomes a tool (`query_<field>` / `mutation_<field>`); arguments
become tool inputs and are sent as GraphQL variables. MCPLoom generates the
operation document (with a bounded default selection set) and the runtime POSTs
`{query, variables}` to your endpoint. See `examples/petstore.graphql`.

## Step 2 — Import the spec (and generate tools)

Provide the spec inline, by URL, or as a file upload.

```http
POST /api/v1/workspaces/{workspaceID}/integrations/{integrationID}/import
{ "spec": "<openapi json or yaml>" }
```

```http
POST .../import
{ "url": "https://api.acme.com/openapi.json" }
```

> URL imports are SSRF-guarded by default: URLs resolving to private, loopback,
> link-local, or cloud-metadata addresses are rejected. See
> [security-model.md](security-model.md#outbound-requests-ssrf).

```bash
curl -F file=@openapi.yaml \
  -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/workspaces/$WS/integrations/$INT/import
```

Response:

```json
{ "title": "Acme", "base_url": "https://api.acme.com",
  "tools_generated": 12, "tool_names": ["get_users", "create_users", ...] }
```

Tool names follow these rules:

| Method | Prefix   | `GET /users` → |
|--------|----------|----------------|
| GET    | `get_`   | `get_users` |
| POST   | `create_`| `create_users` |
| PUT    | `update_`| `update_users` |
| PATCH  | `patch_` | `patch_users` |
| DELETE | `delete_`| `delete_users` |

Path parameters append `_by_<param>` (e.g. `GET /users/{id}` → `get_users_by_id`).

## Step 3 — Configure authentication

See [authentication-providers.md](authentication-providers.md).

```http
PUT .../integrations/{integrationID}/auth
{ "type": "bearer", "config": { "token": "..." } }
```

## Step 4 — Publish

The MCP endpoint is provisioned and enabled when the workspace is created, so as
soon as tools exist they are live at:

```
{MCPLOOM_PUBLIC_BASE_URL}/mcp/{workspace_slug}-{endpoint_id}
```

Fetch the exact URL with:

```http
GET /api/v1/workspaces/{workspaceID}/endpoint
```

You can take the endpoint offline at any time (Settings → MCP endpoint, or the
API below) without deleting your tools — while disabled, agent requests to
`/mcp/{workspace_slug}-{endpoint_id}` are rejected with `403`:

```http
PATCH /api/v1/workspaces/{workspaceID}/endpoint
{ "enabled": false }
```

## Managing tools

- `GET    .../tools` — list
- `GET    .../tools/{toolID}` — detail (includes input/output schema)
- `PATCH  .../tools/{toolID}` — `{ "enabled": false }`, `{ "name": "..." }`, `{ "description": "..." }`
- `POST   .../tools/{toolID}/run` — `{ "arguments": { ... } }` (returns request/response/headers/status/latency)
- `DELETE .../tools/{toolID}` — remove a single tool (`204 No Content`)

Editing, disabling, or deleting a tool immediately updates the live MCP server.

## Deleting an integration

```http
DELETE /api/v1/workspaces/{workspaceID}/integrations/{integrationID}
```

Returns `204 No Content`. Deleting an integration cascades: its generated tools
and stored auth profile are removed too, and the workspace's MCP server is
refreshed. A delete scoped to a workspace you don't belong to returns `404`.

## Re-importing

Re-running import (`POST .../import`) replaces the integration's tools with the
freshly generated set (in a single transaction), so iterating on a spec is safe.
**Note:** plain re-import resets per-tool curation (enable/disable, tags,
response shaping). To update an existing integration in place, prefer re-sync.

## Drift detection & re-sync (spec lifecycle)

When you imported by URL, the integration remembers that source so you can keep
it current without re-doing the wizard.

Preview what would change, without mutating anything:

```http
POST /api/v1/workspaces/{workspaceID}/integrations/{integrationID}/spec/diff
{ }                       # re-fetches the stored spec_url; or pass {"url":…} / {"spec":…}
→ { "has_changes": true,
    "diff": { "added": [...], "removed": [...],
              "changed": [{"name":"get_user","changes":["path","description"]}],
              "unchanged": 12 } }
```

Apply the new spec, **preserving per-tool curation** (enabled flag, tags,
tool_set, response_shape, retry) for tools that still exist; tools missing from
the new spec are removed and genuinely new ones are added:

```http
POST /api/v1/workspaces/{workspaceID}/integrations/{integrationID}/spec/resync
→ { "diff": { ... } }     # the diff that was applied; runtime is invalidated
```

The dashboard Integrations list shows a re-sync button for any integration with
a stored `spec_url`; it previews the diff and asks for confirmation first.

## Activity / audit log

Every mutation above is recorded in the workspace audit log
(`integration.created`, `integration.spec_imported`, `integration.spec_resynced`,
`integration.auth_configured`, `integration.oauth_disconnected`,
`integration.deleted`, `tool.updated`, `tool.deleted`, `endpoint.updated`,
`workspace.created`):

```http
GET /api/v1/workspaces/{workspaceID}/audit-logs?limit=50&offset=0
```

The dashboard surfaces this under Settings → Activity. Auth configuration is
logged by *type* only — secret values are never recorded.
