package panel

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
)

func warehouse(configure func(*flint.Resource[models.Stock])) flint.Module {
	items := StockResource(configure,
		fields.Text("caption", "Caption", fields.Editable(), fields.Required()),
		fields.Integer("warehouse", "Warehouse"),
	)
	return InventoryModule(items)
}
