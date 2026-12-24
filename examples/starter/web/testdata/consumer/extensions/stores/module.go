// Package stores contributes the store directory to a consumer's panel.
package stores

import (
	"example.test/flint-consumer/models"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func Module(configure func(*flint.Resource[models.DemoStore])) flint.Module {
	res := flint.Resource[models.DemoStore]{
		Key: "stores", Title: "Stores", Fields: []flint.Field{fields.Text("name", "Name")},
		Presentation: resource.Presentation{Grid: &resource.GridPresentation{
			EmptyState: &resource.GridEmptyState{
				Text:         "No stores to show yet",
				Translations: map[string]string{"ru": "Пока нет доступных магазинов"},
			},
		}},
	}
	if configure != nil {
		configure(&res)
	}
	return flint.Module{ID: "shop.stores", Resources: []flint.Registration{flint.Model(res)}}
}
