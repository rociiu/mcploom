# Authentication Providers

MCPLoom injects credentials into every outbound request using a strategy
pattern. Each provider implements:

```go
type AuthProvider interface {
    Apply(ctx context.Context, req *http.Request) error
}
```

Configure a provider per integration via:

```
PUT /api/v1/workspaces/{workspaceID}/integrations/{integrationID}/auth
{ "type": "<type>", "config": { ... } }
```

The `config` object is encrypted at rest. Below are the supported types and
their config shapes.

## `api_key`

Adds an API key as a header or query parameter.

```json
{ "type": "api_key", "config": { "key": "X-API-Key", "value": "secret", "in": "header" } }
```

- `in`: `header` (default) or `query`.

## `bearer`

Sets `Authorization: Bearer <token>`.

```json
{ "type": "bearer", "config": { "token": "secret-token" } }
```

## `basic`

Sets HTTP Basic credentials.

```json
{ "type": "basic", "config": { "username": "user", "password": "pass" } }
```

## `oauth2_client_credentials`

Performs the OAuth2 client-credentials grant, caches the token until ~30s before
expiry, and refreshes automatically.

```json
{
  "type": "oauth2_client_credentials",
  "config": {
    "token_url": "https://id.example.com/oauth/token",
    "client_id": "abc",
    "client_secret": "secret",
    "scopes": ["read", "write"],
    "audience": "https://api.example.com"
  }
}
```

`scopes` and `audience` are optional.

## `custom_header`

Sets one or more arbitrary headers.

```json
{ "type": "custom_header", "config": { "headers": { "X-Org": "acme", "X-Token": "secret" } } }
```

## `none`

No authentication (the default if no profile is configured).

## Adding a new provider

1. Implement `AuthProvider` in `internal/auth`.
2. Add a case to `auth.Build`.
3. Add a table-driven test.

The runtime and executor need no changes — they only hold the interface.
