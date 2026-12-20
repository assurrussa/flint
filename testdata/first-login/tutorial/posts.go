package main

import (
	"context"

	"app/models"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func posts(actions ...flint.RecordAction[models.Post]) flint.Registration {
	return flint.Model(flint.Resource[models.Post]{
		Key: "posts", Title: "Posts",
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required(), fields.Sortable()),
			fields.Boolean("published", "Published", fields.Filterable()),
		},
		Presentation: resource.Presentation{
			Grid: &resource.GridPresentation{SummaryFields: []string{"title", "published"}},
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		SoftDelete:  true,
	}, flint.ModelOptions[models.Post]{
		Scope: func(_ context.Context, query *model.Builder[models.Post]) *model.Builder[models.Post] {
			return query // One editorial team shares this table.
		},
		Authorize:     managePosts,
		RecordActions: actions,
	})
}

func managePosts(ctx context.Context, op resource.Operation, post *models.Post) error {
	if err := authorizeEditor(ctx); err != nil {
		return err
	}
	switch op {
	case resource.List, resource.Create, resource.Update, resource.Restore:
		return nil
	case resource.Delete:
		if post != nil && !post.Published {
			return nil
		}
	}
	return resource.ErrForbidden
}
