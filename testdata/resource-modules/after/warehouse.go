package panel

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
)

func warehouse(options flint.ModelOptions[models.Stock]) flint.Module {
	items := StockResource(options,
		fields.Text("caption", "Caption", fields.Editable(), fields.Required()),
		fields.Integer("warehouse", "Warehouse"),
	)
	return InventoryModule(items)
}
