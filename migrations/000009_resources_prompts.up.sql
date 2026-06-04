-- Resources and prompts: MCP server can expose read-only data and prompt
-- templates to clients, completing the MCP protocol surface (tools-only → full).
CREATE TABLE resources (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    uri             TEXT NOT NULL,
    mime_type       TEXT NOT NULL DEFAULT 'application/json',
    args_schema     JSONB,
    content         JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, uri)
);
CREATE INDEX idx_resources_workspace ON resources(workspace_id);

CREATE TABLE prompts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    messages        JSONB NOT NULL DEFAULT '[]',
    args_schema     JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name)
);
CREATE INDEX idx_prompts_workspace ON prompts(workspace_id);