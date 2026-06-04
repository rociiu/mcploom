-- OAuth2 authorization-code grant: per-user tokens + short-lived authorization
-- state. The authorization-code flow is per-end-user (unlike client-credentials,
-- which is one service token per integration), so tokens get their own table
-- keyed by (integration_id, user_id) rather than living in the auth profile.

-- oauth_tokens stores the encrypted access/refresh token set for one user on one
-- integration. token_encrypted is AES-256-GCM ciphertext of a JSON blob
-- {access_token, refresh_token} — secrets never sit in plaintext at rest.
CREATE TABLE oauth_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    integration_id  UUID NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_encrypted TEXT NOT NULL,
    expires_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (integration_id, user_id)
);

-- oauth_states bridges the authorize -> callback redirect: it retains the PKCE
-- code_verifier and the originating user/integration so the callback (which the
-- IdP reaches with only ?code=&state=) can complete the exchange. Rows are
-- single-use and expire quickly.
CREATE TABLE oauth_states (
    state           TEXT PRIMARY KEY,
    workspace_id    UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    integration_id  UUID NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_verifier   TEXT NOT NULL DEFAULT '',
    redirect_to     TEXT NOT NULL DEFAULT '',
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_oauth_states_expiry ON oauth_states(expires_at);
