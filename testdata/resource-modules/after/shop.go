package panel

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
)

func shop(configure func(*flint.Resource[models.Product])) flint.Module {
	items := ProductResource(configure,
		fields.Text("title", "Title", fields.Editable(), fields.Required()),
	)
	return InventoryModule(items)
}
