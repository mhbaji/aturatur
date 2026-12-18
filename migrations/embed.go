// Package migrations embeds the numbered .sql schema files.
package migrations

import "embed"

// FS holds every NNNN_name.sql file, applied in filename order.
//
//go:embed *.sql
var FS embed.FS
