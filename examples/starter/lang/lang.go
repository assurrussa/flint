// Package lang embeds native Laravel Go JSON translation catalogs for the starter.
package lang

import "embed"

//go:embed *.json
var Files embed.FS
