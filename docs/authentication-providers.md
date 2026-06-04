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

## `oauth2_authorization_code`

Performs the OAuth2 **authorization-code** grant (with PKCE) — the *per-end-user*
flow, in contrast to client-credentials (one service token per integration).
Each dashboard user connects their own account and gets their own token;
MCPLoom refreshes it automatically (~30s before expiry) and stores it encrypted.

```json
{
  "type": "oauth2_authorization_code",
  "config": {
    "auth_url": "https://id.example.com/oauth/authorize",
    "token_url": "https://id.example.com/oauth/token",
    "client_id": "abc",
    "client_secret": "secret",
    "redirect_uri": "https://YOUR_HOST/oauth/callback",
    "scopes": ["read", "write"],
    "pkce": true
  }
}
```

`client_secret` is optional for public/PKCE clients. `redirect_uri` must match a
URI registered with the IdP and point at MCPLoom's public callback,
`GET /oauth/callback`.

**Connecting an account.** After configuring this auth type, each user must
authorize once:

1. `POST /api/v1/workspaces/:ws/integrations/:id/oauth/authorize` returns an
   `authorization_url`; redirect the user there. (The dashboard wizard exposes a
   **Connect account** button that does this.)
2. The IdP redirects back to `/oauth/callback`, which exchanges the code and
   stores the token for that user.
3. `GET …/oauth/status` reports `{ "connected": true|false }`;
   `DELETE …/oauth/token` disconnects.

**Limitation.** Because tokens are per-user, this grant only works on
authenticated dashboard tool runs. The unauthenticated public MCP endpoint has
no end-user identity, so tools on an authorization-code integration return an
"authorization required" error there — use client-credentials for
service-to-service MCP access.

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
