-- request_template lets a tool carry source-specific instructions for building
-- its outbound request. REST tools leave it NULL (the executor uses
-- method/path/param_locations). GraphQL tools store
-- {"kind":"graphql","document":"query(...){ ... }"} so the executor can POST a
-- {query, variables} body to the GraphQL endpoint.
ALTER TABLE tools ADD COLUMN request_template JSONB;
