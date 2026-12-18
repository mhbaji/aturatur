// Package web embeds the static frontend (HTML, CSS, JS) into the binary.
package web

import "embed"

// FS is served at "/" by the HTTP server.
//
//go:embed index.html css js img
var FS embed.FS
