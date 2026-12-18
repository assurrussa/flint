package panel

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
)

func warehouse(options flint.ModelOptions[models.Stock]) flint.Module {
	items := StockResource(
		[]flint.Field{
			fields.Text("caption", "Caption", fields.Editable(), fields.Required()),
			fields.Integer("warehouse", "Warehouse"),
		},
		flint.Concurrency{RevisionColumn: "version"},
		options,
	)
	return flint.Module{ID: "app.inventory", Resources: []flint.Registration{items}}
}
