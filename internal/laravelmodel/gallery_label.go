package laravelmodel

import (
	"path"
	"strings"
)

const galleryLabelMaxBytes = 120

func sanitizeGalleryLabel(filename, objectKey string) string {
	name := strings.TrimSpace(path.Base(strings.ReplaceAll(filename, "\\", "/")))
	if name == "" || name == "." || name == "/" {
		name = path.Base(objectKey)
	}
	if len(name) > galleryLabelMaxBytes {
		name = name[:galleryLabelMaxBytes]
	}
	// The byte limit may split the last UTF-8 character.
	return strings.ToValidUTF8(name, "")
}
