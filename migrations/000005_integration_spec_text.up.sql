-- The raw uploaded spec is stored verbatim for reference and may be YAML
-- (OpenAPI) or SDL (GraphQL), neither of which is valid JSON. Store it as TEXT
-- rather than JSONB. (It is never queried as JSON.)
ALTER TABLE integrations ALTER COLUMN openapi_spec TYPE TEXT USING openapi_spec::text;
