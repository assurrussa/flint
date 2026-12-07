package bootstrap

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

// ProductVideo supplies the optional TUS field and its authenticated panel routes.
type ProductVideo struct {
	Profile   resource.Upload
	Transport flint.Module
}
