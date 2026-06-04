ALTER TABLE tools DROP COLUMN tags;
ALTER TABLE tools DROP COLUMN tool_set;
ALTER TABLE tools DROP COLUMN response_shape;
DROP INDEX idx_tools_tool_set;
DROP INDEX idx_tools_tags;