// Package migrations holds the SQL schema migrations, embedded for golang-migrate.
package migrations

import "embed"

// FS holds every *.up.sql and *.down.sql file in this folder.
//
//go:embed *.sql
var FS embed.FS
