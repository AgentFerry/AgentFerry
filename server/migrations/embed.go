// Package migrations holds the server's schema, embedded so the binary
// applies it itself on first start (store.PG.Migrate).
package migrations

import "embed"

// FS is the SQL, file by file, applied in name order.
//
//go:embed *.sql
var FS embed.FS
