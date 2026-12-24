package panel

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
)

func warehouse(configure func(*flint.Resource[models.Stock])) flint.Module {
	fieldsList := []flint.Field{
		fields.Text("caption", "Caption", fields.Editable(), fields.Required()),
		fields.Integer("warehouse", "Warehouse"),
	}
	conc := flint.Concurrency{RevisionColumn: "version"}
	items := StockResource(
		fieldsList,
		conc,
		configure,
	)
	return flint.Module{
		ID:        "app.inventory",
		Resources: []flint.Registration{items},
	}
}
