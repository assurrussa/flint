// Package stores contributes the store directory to a consumer's panel.
package stores

import (
	"example.test/flint-consumer/models"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
)

func Module(options flint.ModelOptions[models.DemoStore]) flint.Module {
	stores := flint.Model(flint.Resource[models.DemoStore]{
		Key: "stores", Title: "Stores", Fields: []flint.Field{fields.Text("name", "Name")},
	}, options)

	return flint.Module{ID: "shop.stores", Resources: []flint.Registration{stores}}
}
