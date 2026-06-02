// Package migrations embeds Conduit's SQL migration files so the API server can
// apply them automatically on startup (convenient for `docker compose up`).
//
// The same files are consumed by the golang-migrate CLI for environments that
// prefer to manage migrations out-of-band (see the Makefile and docs).
package migrations

import "embed"

// FS holds every *.sql migration file.
//
//go:embed *.sql
var FS embed.FS
