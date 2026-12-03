// Package resources provides the example's application templates.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var bundled embed.FS

// Views returns the embedded Laravel application views.
func Views() fs.FS {
	views, err := fs.Sub(bundled, "views")
	if err != nil {
		panic(err)
	}

	return views
}
