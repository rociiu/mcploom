-- Tool curation: select/deselect which operations become MCP tools, group
-- them into tool-sets, and apply response-shaping instructions to control
-- token usage and agent context budget.

-- tags are free-form labels (["users", "admin"]) stored as a text array.
ALTER TABLE tools ADD COLUMN tags TEXT[] NOT NULL DEFAULT '{}';

-- tool_set is a named group label ("core", "admin-only") for filtering tools
-- in the UI and runtime. NULL means ungrouped.
ALTER TABLE tools ADD COLUMN tool_set TEXT;

-- response_shape carries per-tool response shaping instructions:
--   max_tokens  — cap response at N tokens (truncate large JSON arrays)
--   jsonpath    — extract only the matching subtree from the response
--   strip_fields — remove top-level keys from the response object
ALTER TABLE tools ADD COLUMN response_shape JSONB;

-- Index tool_set and tags for fast filtering in list queries.
CREATE INDEX idx_tools_tool_set ON tools(workspace_id, tool_set);
-- GIN indexes the text[] tags directly; workspace scoping rides the btree
-- indexes above. (A composite GIN over workspace_id would require btree_gin.)
CREATE INDEX idx_tools_tags ON tools USING GIN(tags);