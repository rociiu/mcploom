DROP INDEX IF EXISTS idx_invocations_integration;
ALTER TABLE tool_invocations DROP COLUMN integration_id;
