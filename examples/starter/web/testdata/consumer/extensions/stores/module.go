// Package stores contributes the store directory to a consumer's panel.
package stores

import (
	"example.test/flint-consumer/models"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func Module(options flint.ModelOptions[models.DemoStore]) flint.Module {
	stores := flint.Model(flint.Resource[models.DemoStore]{
		Key: "stores", Title: "Stores", Fields: []flint.Field{fields.Text("name", "Name")},
		Presentation: resource.Presentation{Grid: &resource.GridPresentation{
			EmptyState: &resource.GridEmptyState{
				Text:         "No stores to show yet",
				Translations: map[string]string{"ru": "Пока нет доступных магазинов"},
			},
		}},
	}.WithOptions(options))

	return flint.Module{ID: "shop.stores", Resources: []flint.Registration{stores}}
}
