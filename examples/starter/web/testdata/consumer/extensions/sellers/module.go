// Package sellers contributes the seller directory to a consumer's panel.
package sellers

import (
	"example.test/flint-consumer/models"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
)

func Module(configure func(*flint.Resource[models.DemoSeller])) flint.Module {
	res := flint.Resource[models.DemoSeller]{
		Key: "sellers", Title: "Sellers", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.Text("name", "Name", fields.Editable())},
	}
	if configure != nil {
		configure(&res)
	}
	return flint.Module{ID: "shop.sellers", Resources: []flint.Registration{flint.Model(res)}}
}
