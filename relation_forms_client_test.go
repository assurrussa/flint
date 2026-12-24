//go:build !flintfast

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

type workshop struct {
	ID       int64
	Revision int64
	Title    string
	Topics   []topic `model:"belongs_to_many,table=workshop_topics,parent_column=workshop_id,related_column=topic_id"`
}
type topic struct {
	ID   int64
	Name string
}

func TestRelationFormsClientCompatibility(t *testing.T) {
	for _, snapshot := range []bool{true, false} {
		d := flint.Resource[workshop]{Key: "workshops", Title: "Workshops", Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable()),
		}, Concurrency: flint.Concurrency{Snapshot: snapshot}}
		opts := flint.ModelOptions[workshop]{
			Scope:     func(_ context.Context, q *model.Builder[workshop]) *model.Builder[workshop] { return q },
			Authorize: func(context.Context, resource.Operation, *workshop) error { return nil },
		}
		if !snapshot {
			d.Concurrency.RevisionColumn = "revision"
			opts.Relations = []flint.Relation[workshop]{flint.BelongsToMany[workshop]("subjects", "Topics", "topics",
				func(_ context.Context, q *model.Builder[topic]) *model.Builder[topic] { return q },
				func(t topic) string { return t.Name }, fields.Editable()).Build()}
		}
		panel := func(cfg flint.Config) *flint.Panel {
			return flint.New(cfg, flint.CRUD(flint.Model(d.WithOptions(opts))))
		}
		cfg := panelConfig()
		assertStartupError(t, panel(cfg), "requires relation forms")
		for _, client := range []flint.Client{flint.React, flint.Vue} {
			cfg.Client, cfg.ClientFS = client, nil
			laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel(cfg)}})
		}
	}
}
