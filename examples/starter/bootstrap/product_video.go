package bootstrap

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

// ProductVideo supplies the optional example TUS field and its authenticated panel routes.
type ProductVideo struct {
	DemoMessages bool // Target the demo-message Resource instead of products.
	Profile      resource.Upload
	Transport    flint.Module
}

func (v *ProductVideo) enabled(photos, messages bool) bool {
	if v == nil {
		return false
	}
	if v.DemoMessages {
		return messages
	}
	return photos
}
