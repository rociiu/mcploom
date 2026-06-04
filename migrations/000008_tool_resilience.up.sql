-- Tool resilience: add retry config column.
ALTER TABLE tools ADD COLUMN retry JSONB;