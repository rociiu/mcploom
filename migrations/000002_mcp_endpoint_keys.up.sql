-- Per-endpoint API keys for authenticating calls to the public MCP endpoint.
--
-- Keys are high-entropy random tokens; only their SHA-256 hash is stored. The
-- plaintext is shown to the user exactly once at creation. An endpoint with no
-- active keys is "open" (subject to MCPLOOM_MCP_REQUIRE_AUTH); creating the
-- first key turns on enforcement.

CREATE TABLE mcp_endpoint_keys (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         TEXT NOT NULL DEFAULT '',
    key_prefix   TEXT NOT NULL,            -- non-secret display prefix, e.g. mlk_3f9a1b2c
    key_hash     TEXT NOT NULL UNIQUE,     -- sha256(plaintext), hex
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX idx_endpoint_keys_workspace ON mcp_endpoint_keys(workspace_id);
-- Fast lookup of active keys during MCP request authentication.
CREATE INDEX idx_endpoint_keys_active ON mcp_endpoint_keys(key_hash) WHERE revoked_at IS NULL;
