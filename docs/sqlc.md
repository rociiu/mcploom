# sqlc (type-safe queries)

The persistence layer in `internal/store` is currently **hand-written pgx** — it
is the source of truth, fully tested, and what the app uses today.

This repo also ships a [sqlc](https://sqlc.dev) scaffold so queries can be
migrated to generated, type-safe Go **incrementally**, without a big-bang
rewrite:

- `sqlc.yaml` — config (pgx/v5 driver). Schema is read from the golang-migrate
  *up* files in order, so it never drifts from the real schema.
- `internal/store/queries/*.sql` — annotated queries (a representative starting
  set: users, workspaces, tools).
- `make sqlc` — runs `sqlc generate` into `internal/store/db` (gitignored until
  adopted).

## Generating

```bash
# install sqlc (https://docs.sqlc.dev/en/latest/overview/install.html), then:
make sqlc
```

## Adoption path

1. Add queries to `internal/store/queries`.
2. `make sqlc` to generate `internal/store/db`.
3. Have `store.Store` delegate to the generated `*db.Queries` method-by-method,
   keeping the exported `Store` API stable so handlers and the runtime are
   untouched.
4. Migrate one table/area at a time; the hand-written and generated paths can
   coexist during the transition.

This is intentionally **not** a completed migration — it has no functional
benefit on its own, and the hand-written store is already covered by the unit
and integration suites. The scaffold simply makes the documented stack choice
(sqlc) a first-class, low-risk option for contributors.

When adding a migration, append its `*.up.sql` to the `schema:` list in
`sqlc.yaml`.
