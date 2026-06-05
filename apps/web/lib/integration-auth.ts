// Shared auth-provider metadata used by the integration wizard and edit page.

export const authTypes = [
  { value: "none", label: "None" },
  { value: "api_key", label: "API key" },
  { value: "bearer", label: "Bearer token" },
  { value: "basic", label: "Basic auth" },
  { value: "oauth2_client_credentials", label: "OAuth2 client credentials" },
  { value: "oauth2_authorization_code", label: "OAuth2 authorization code (per-user)" },
  { value: "custom_header", label: "Custom headers" },
];

/** authPlaceholder returns an example config JSON for a given auth type. */
export function authPlaceholder(type: string): string {
  switch (type) {
    case "api_key": return '{ "key": "X-API-Key", "value": "…", "in": "header" }';
    case "bearer": return '{ "token": "…" }';
    case "basic": return '{ "username": "…", "password": "…" }';
    case "oauth2_client_credentials": return '{ "token_url": "…", "client_id": "…", "client_secret": "…", "scopes": [] }';
    case "oauth2_authorization_code": return '{ "auth_url": "…", "token_url": "…", "client_id": "…", "client_secret": "…", "redirect_uri": "https://YOUR_HOST/oauth/callback", "scopes": [], "pkce": true }';
    case "custom_header": return '{ "headers": { "X-Org": "acme" } }';
    default: return "{}";
  }
}
