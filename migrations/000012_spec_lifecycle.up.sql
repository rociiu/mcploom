-- Spec lifecycle: remember where a spec was imported from so it can be re-synced
-- on demand, and when it was last synced (for drift display).
ALTER TABLE integrations ADD COLUMN spec_url TEXT NOT NULL DEFAULT '';
ALTER TABLE integrations ADD COLUMN spec_synced_at TIMESTAMPTZ;
