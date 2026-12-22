package flint_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestRecordActionConfiguration(t *testing.T) {
	type post struct {
		ID       int64
		Revision int64
		Status   string
	}
	publish := flint.Action[post]("publish", "Publish").
		Authorize(func(context.Context, post) error { return nil }).
		Writes("status").Handle(func(context.Context, post) (map[string]any, error) {
		return map[string]any{"status": "published"}, nil
	})
	def := flint.Resource[post]{
		Key: "posts", Title: "Posts", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.Text("status", "Status")},
	}
	opts := flint.ModelOptions[post]{
		Scope:     func(_ context.Context, q *model.Builder[post]) *model.Builder[post] { return q },
		Authorize: func(context.Context, resource.Operation, *post) error { return nil },
	}
	check := func(want string, actions ...flint.RecordAction[post]) {
		t.Helper()
		opts.Actions = actions
		panel := flint.New(panelConfig(), flint.CRUD(flint.Model(def.WithOptions(opts))))
		assertStartupError(t, panel, want)
	}
	check("duplicate record action", publish, publish)
	archive := flint.Action[post]("archive", "Archive").Primary().
		Authorize(func(context.Context, post) error { return nil }).
		Writes("status").Handle(func(context.Context, post) (map[string]any, error) {
		return map[string]any{"status": "archived"}, nil
	})
	check("only one primary record action", publish.Primary(), archive)
	check("missing record action", nil)
	check("requires AccessConfig", publish.Permission("posts.publish"))
	def.Fields[0] = fields.Text("status", "Status", fields.Badges(map[string]resource.Badge{
		"draft": {Label: "Draft", Tone: "unsupported"},
	}))
	check("invalid status badge", publish)
	def.Fields[0] = fields.Text("status", "Status")
	opts.Update = func(context.Context, *post, db.Values) error { return nil }
	check("native model writer", publish)
	opts.Update = nil
	def.Concurrency = flint.Concurrency{LastWriteWins: true}
	check("require a versioned resource", publish)
}
