// Package migrations embeds the SQL migration files so they travel inside the
// compiled binary. Without this, migrations could only ever be applied by
// manually running psql against the database from a checkout of the repo --
// which is exactly how the production Neon database ended up with none of
// them applied.
package migrations

import "embed"

// FS holds every numbered .sql migration in this directory, in name order.
//
//go:embed *.sql
var FS embed.FS
