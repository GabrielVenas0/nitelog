// Package schema embeds the goose migrations so the API can apply them at startup.
package schema

import "embed"

//go:embed *.sql
var FS embed.FS
