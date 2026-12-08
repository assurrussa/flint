package bootstrap

import (
	"context"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/resource/fields"
)

func adminProfileResource() flint.Registration {
	return flint.Model(flint.Resource[models.AdminProfile]{
		Key: "admin-profiles", Title: "Admin profiles",
		Titles: map[string]string{"ru": "Профили администраторов"},
		Fields: []flint.Field{
			fields.Text("user.email", "Host account"),
			fields.Text("title", "Job title", fields.Editable(), fields.Required()),
		},
		Concurrency: flint.Concurrency{RevisionColumn: starterRevisionColumn},
	}, flint.ModelOptions[models.AdminProfile]{
		Authorize: policies.AdminProfile,
		Scope:     demoCatalogScope[models.AdminProfile],
		Relations: []flint.Relation[models.AdminProfile]{
			flint.BelongsTo[models.AdminProfile]("store", "Assigned store", "store", availableAdminProfileStores,
				func(store models.DemoStore) string { return store.Name }, fields.Editable(), fields.Required()),
		},
	})
}

func availableAdminProfileStores(_ context.Context, query *model.Builder[models.DemoStore]) *model.Builder[models.DemoStore] {
	return query.WhereGt("id", 0)
}
