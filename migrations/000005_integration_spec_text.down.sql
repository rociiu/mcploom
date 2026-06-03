ALTER TABLE integrations ALTER COLUMN openapi_spec TYPE JSONB USING openapi_spec::jsonb;
