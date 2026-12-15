package flint_test

import (
	"context"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type htmlCategory struct {
	ID   int64
	Name string
}

func TestHTMLEditorClientCompatibility(t *testing.T) {
	registration := func(editable bool) flint.Registration {
		field := fields.HTML("name", "Name")
		if editable {
			field = fields.HTML("name", "Name", fields.Editable())
		}
		return flint.Model(flint.Resource[htmlCategory]{
			Key: "categories", Title: "Categories", Fields: []flint.Field{field},
			Concurrency: flint.Concurrency{LastWriteWins: editable},
		}, flint.ModelOptions[htmlCategory]{
			Scope: func(_ context.Context, q *model.Builder[htmlCategory]) *model.Builder[htmlCategory] {
				return q
			},
			Authorize: func(context.Context, resource.Operation, *htmlCategory) error { return nil },
		})
	}
	cfg := panelConfig()
	panel := flint.New(cfg, flint.CRUD(registration(true)))
	assertStartupError(t, panel, "field name requires the HTML editor")
	// Older clients can still show read-only HTML as escaped text.
	readonly := flint.New(cfg, flint.CRUD(registration(false)))
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{readonly}})
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		cfg.Client, cfg.ClientFS = client, nil
		embedded := flint.New(cfg, flint.CRUD(registration(true)))
		laraveltest.New(t, laravel.Options{Packages: []laravel.Package{embedded}})
	}
}
