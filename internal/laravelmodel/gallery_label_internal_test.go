package laravelmodel

import (
	"strings"
	"testing"
)

func TestGalleryLabelPreservesWholeCharactersAtByteLimit(t *testing.T) {
	t.Parallel()
	prefix := strings.Repeat("a", galleryLabelMaxBytes-1)
	for _, tc := range []struct{ name, object, want string }{
		{"photos/" + prefix + "b.jpg", "", prefix + "b"},
		{"photos/" + prefix + "я.jpg", "", prefix},
		{"", "media/" + prefix + "📷.jpg", prefix},
		{"фото.png", "", "фото.png"},
	} {
		if got := sanitizeGalleryLabel(tc.name, tc.object); got != tc.want {
			t.Errorf("label %q, want %q", got, tc.want)
		}
	}
}
