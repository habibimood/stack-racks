// Package migrations embeds the goose SQL migrations so the server binary
// can apply them at startup. Migrations are forward-only: never edit one
// that has already been applied.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
