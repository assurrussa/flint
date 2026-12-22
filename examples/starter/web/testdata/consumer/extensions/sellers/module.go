// Package sellers contributes the seller directory to a consumer's panel.
package sellers

import (
	"example.test/flint-consumer/models"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
)

func Module(options flint.ModelOptions[models.DemoSeller]) flint.Module {
	sellers := flint.Model(flint.Resource[models.DemoSeller]{
		Key: "sellers", Title: "Sellers", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.Text("name", "Name", fields.Editable())},
	}.WithOptions(options))

	return flint.Module{ID: "shop.sellers", Resources: []flint.Registration{sellers}}
}
