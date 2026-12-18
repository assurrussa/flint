package panel

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/testdata/resource-modules/models"
)

func shop(options flint.ModelOptions[models.Product]) flint.Module {
	items := ProductResource(
		[]flint.Field{fields.Text("title", "Title", fields.Editable(), fields.Required())},
		flint.Concurrency{RevisionColumn: "revision"},
		options,
	)
	return flint.Module{ID: "app.inventory", Resources: []flint.Registration{items}}
}
