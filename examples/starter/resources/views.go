// Package resources provides the example's application templates.
package resources

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"time"
)

//go:embed views
var bundled embed.FS

//go:embed favicon.ico
var favicon []byte

// Favicon serves the starter's icon independently of the frontend build.
func Favicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/x-icon")
	http.ServeContent(w, r, "favicon.ico", time.Time{}, bytes.NewReader(favicon))
}

// Views returns the embedded Laravel application views.
func Views() fs.FS {
	views, err := fs.Sub(bundled, "views")
	if err != nil {
		panic(err)
	}

	return views
}
