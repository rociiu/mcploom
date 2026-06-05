-- Per-integration analytics: attribute each invocation to its integration so
-- the dashboard can filter analytics by integration. Denormalized (captured at
-- write time) like key_id, so it survives tool deletion and keeps queries fast.
ALTER TABLE tool_invocations ADD COLUMN integration_id UUID REFERENCES integrations(id) ON DELETE SET NULL;
CREATE INDEX idx_invocations_integration ON tool_invocations(workspace_id, integration_id, created_at DESC);

-- Backfill existing rows from the tool they reference (best effort; rows whose
-- tool was already deleted stay NULL and only appear in the unfiltered view).
UPDATE tool_invocations i
   SET integration_id = t.integration_id
  FROM tools t
 WHERE i.tool_id = t.id AND i.integration_id IS NULL;
