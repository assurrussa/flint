package laravelmodel_test

import (
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func TestUploadDirectoryMatchesStorageKeyNamespace(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"", "media/product-photos", ".", "../photos", "media/./photos", "media//photos", "media\nphotos"} {
		field := resource.Field{
			Key: "name", Label: "Name", Kind: resource.Text, Create: true, Update: true,
			Upload: &resource.Upload{Directory: path, MaxBytes: 1024, MediaTypes: []string{"image/png"}},
		}
		def, opts := displayResource(field)
		def.Concurrency.LastWriteWins = true
		_, err := laravelmodel.Compile(def, opts)
		valid := path == "" || path == "media/product-photos"
		if (err == nil) != valid || !valid && !strings.Contains(err.Error(), "disk-relative prefix") {
			t.Errorf("directory %q: want valid=%t, got %v", path, valid, err)
		}
	}
}
