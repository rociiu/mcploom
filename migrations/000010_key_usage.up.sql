-- Per-key usage analytics: add key_id to tool_invocations so invocations
-- can be attributed to the specific endpoint key used.
ALTER TABLE tool_invocations ADD COLUMN key_id UUID REFERENCES mcp_endpoint_keys(id) ON DELETE SET NULL;
CREATE INDEX idx_invocations_key ON tool_invocations(workspace_id, key_id);