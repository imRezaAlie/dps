// Package migrations embeds all goose SQL migration files so the binary is
// fully self-contained and can apply migrations at startup without external files.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
