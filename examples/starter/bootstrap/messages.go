package bootstrap

import (
	"context"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func demoMessageResource() flint.Registration {
	return flint.Model(flint.Resource[models.DemoMessage]{
		Key: "demo-messages", Title: "Demo messages",
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []resource.Field{
			fields.Text("subject", "Subject", fields.Editable(), fields.Required(), fields.Searchable()),
			fields.RichText("body", "Message", fields.Editable(), fields.Required()),
		},
	}, flint.ModelOptions[models.DemoMessage]{
		Scope:     demoCatalogScope[models.DemoMessage],
		Authorize: demoMessagePermission,
	})
}

func demoMessagePermission(ctx context.Context, operation resource.Operation, _ *models.DemoMessage) error {
	if _, ok := flint.PrincipalFrom(ctx); ok &&
		(operation == resource.List || operation == resource.Create || operation == resource.Update) {
		return nil // Built-in Flint Access also checks each resource permission.
	}
	return resource.ErrForbidden
}
