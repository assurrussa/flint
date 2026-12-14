package resourcefiles

import (
	"io/fs"
	"path"
	"strings"

	"github.com/assurrussa/flint/resource"
)

// ValidObjectKey restricts a stored key to the file field's configured directory.
func ValidObjectKey(upload *resource.Upload, key string) bool {
	if !fs.ValidPath(key) || key == "." || strings.Contains(key, "\\") {
		return false
	}
	if upload.Mode == resource.TUS || upload.InlineVideo != nil {
		return strings.HasPrefix(key, upload.Directory+"/")
	}
	return upload.Directory == "" || path.Dir(key) == upload.Directory
}
