package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/tags"
)

type mentorTags struct{ deny bool }

func (c *mentorTags) Authorize(context.Context, tags.Target) (string, error) {
	if c.deny {
		return "", resource.ErrForbidden
	}
	return "campus", nil
}

func (c *mentorTags) Create(ctx context.Context, key tags.Key, label string) (resource.Choice, error) {
	if key.Actor == "" || key.Resource != "lessons" || key.Field != "teachers" || key.Scope != "campus" || !db.InTransaction(ctx) {
		return resource.Choice{}, errors.New("missing scoped transaction")
	}
	if label == "Hidden" {
		return resource.Choice{Value: "3", Label: "Hidden"}, nil
	}
	row := mentor{Name: label, CampusID: 1}
	if err := model.Create(ctx, &row); err != nil {
		return resource.Choice{}, err
	}
	return resource.Choice{Value: strconv.FormatInt(row.ID, 10), Label: label}, nil
}

func TestTagRelationLifecycle(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	}))
	ctx := panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "1"})
	lessonTables(t, ctx, "Campus")
	access := &lessonAccess{panel: db.From(ctx), business: db.From(ctx)}
	definition, options := access.registration()
	options.Reactive = nil
	service := &mentorTags{}
	relation := laravelmodel.BelongsToMany[lesson]("teachers", "Teachers", "mentors",
		func(_ context.Context, q *model.Builder[mentor]) *model.Builder[mentor] {
			return q.WhereNe("name", "Hidden")
		},
		func(row mentor) string { return row.Name }, fields.Editable(), fields.SearchChoicesBy("name")).
		AllowAttach(func(context.Context, lesson, mentor) error {
			if access.denyAttach {
				return resource.ErrForbidden
			}
			return nil
		})
	build := func(m laravelmodel.ManyRelation[lesson, mentor]) laravelmodel.Compiled {
		t.Helper()
		options.Relations[1] = m.Build()
		c, err := laravelmodel.Compile(definition, options)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	onSave := build(relation.CreateOnSaveUsing(service))
	pending := lessonInput(`["~flint:new:Winter"]`)
	preview := asCap[laravelmodel.ReactiveResource](t, onSave)
	draft := resource.Mutation{Values: map[string]json.RawMessage{"teachers": pending.Values["teachers"]}}
	if _, err := preview.PreviewForm(ctx, "", draft, nil); err != nil {
		t.Fatal(err)
	}
	app.AssertDatabaseMissing("mentors", db.Values{"name": "Winter"})
	access.denyAttach = true
	if _, err := onSave.Create(ctx, pending); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("attach denied: %v", err)
	}
	app.AssertDatabaseMissing("mentors", db.Values{"name": "Winter"})
	access.denyAttach = false
	access.rollback = true
	if _, err := onSave.Create(ctx, pending); err == nil {
		t.Fatal("expected failed write hook")
	}
	app.AssertDatabaseMissing("mentors", db.Values{"name": "Winter"})
	access.rollback = false
	if _, err := onSave.Create(ctx, pending); err != nil {
		t.Fatal(err)
	}
	app.AssertDatabaseHas("mentors", db.Values{"name": "Winter"})
	immediate := build(relation.CreateOnEnterUsing(service))
	actions := asCap[laravelmodel.TagResource](t, immediate)
	request := tags.Request{Field: "teachers", Name: "Spring"}
	if _, err := actions.CreateTag(app.Context(), "", request); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("accepted anonymous create", err)
	}
	hidden := tags.Request{Field: "teachers", Name: "Hidden"}
	if _, err := actions.CreateTag(ctx, "", hidden); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("exposed hidden tag", err)
	}
	created, err := actions.CreateTag(ctx, "", request)
	if err != nil || created.Label != "Spring" {
		t.Fatal(created, err)
	}
	service.deny = true
	if _, err = actions.CreateTag(ctx, "", request); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("create permission ignored", err)
	}
	if _, err = onSave.Create(ctx, pending); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("save permission ignored", err)
	}
	ids, err := json.Marshal([]string{created.Value})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = immediate.Create(ctx, lessonInput(string(ids))); err != nil {
		t.Fatalf("existing IDs require only attachment permission: %v", err)
	}
	disabled := asCap[laravelmodel.TagResource](t, build(relation))
	if disabled.HasTags() {
		t.Fatal("unexpected tag route")
	}
	if _, err = disabled.CreateTag(ctx, "", request); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("disabled tag creation succeeded", err)
	}
}
