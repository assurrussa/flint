package laravelmodel_test

import (
	"context"
	"encoding/json"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestManySelectionClearsEagerLoadedLinksForValidation(t *testing.T) {
	t.Parallel()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	}))
	ctx := app.Context()
	lessonTables(t, ctx, "East")
	access := &lessonAccess{panel: db.From(ctx), business: db.From(ctx)}
	def, opts := access.registration()
	opts.Scope = func(_ context.Context, q *model.Builder[lesson]) *model.Builder[lesson] {
		return q.With("mentors")
	}
	var validated bool
	opts.ValidateUpdate = func(_ context.Context, row lesson) (validation.Errors, error) {
		validated = true
		if row.CampusID != nil || len(row.Mentors) != 0 {
			t.Errorf("validation saw stale links after clearing the campus: %+v", row)
		}
		return nil, nil
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := c.Create(ctx, lessonInput(`["1"]`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := c.UpdateRecord(ctx, saved.ID, resource.UpdateCommand{
		Snapshot: saved.Snapshot, Values: map[string]any{"campus": nil, "teachers": []string{}},
	})
	if err != nil || !validated || !result.Changed {
		t.Fatalf("clear selection: validated=%t, changed=%t, error=%v", validated, result.Changed, err)
	}
	row, err := model.Query[lesson]().With("mentors").Find(ctx, saved.ID)
	if err != nil || row.CampusID != nil || len(row.Mentors) != 0 {
		t.Fatalf("saved lesson: %+v, error=%v", row, err)
	}
}

type teamSession struct {
	ID       int64
	Revision int64
	Teams    []initialTeam `model:"belongs_to_many,table=session_teams,parent_column=session_id,related_column=team_id"`
}

func TestManySelectionInvalidPostgresUUIDPreservesTransaction(t *testing.T) {
	t.Parallel()
	ctx, id := postgresTeamFixture(t)
	teams := laravelmodel.BelongsToMany[teamSession]("teams", "Teams", "teams",
		func(_ context.Context, q *model.Builder[initialTeam]) *model.Builder[initialTeam] {
			return q.WhereEq("active", true)
		}, func(team initialTeam) string { return team.ID }, fields.Editable()).Build()
	c, err := laravelmodel.Compile(resource.Definition[teamSession]{
		Key: "sessions", Title: "Sessions", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Integer("id", "ID")},
	}, laravelmodel.Options[teamSession]{
		Scope:     func(_ context.Context, q *model.Builder[teamSession]) *model.Builder[teamSession] { return q },
		Authorize: func(context.Context, resource.Operation, *teamSession) error { return nil },
		Relations: []laravelmodel.Relation[teamSession]{teams},
	})
	if err != nil {
		t.Fatal(err)
	}
	react := asCap[laravelmodel.ReactiveResource](t, c)
	bad := resource.Mutation{Values: map[string]json.RawMessage{"teams": json.RawMessage(`["not-a-uuid"]`)}}
	check := func(ctx context.Context) error {
		_, err := react.PreviewForm(ctx, "", bad, nil)
		requireReactionCode(t, err, "teams", "invalid_choice")
		_, err = c.Create(ctx, bad)
		requireReactionCode(t, err, "teams", "invalid_choice")
		preview, err := react.PreviewForm(ctx, "", resource.Mutation{}, nil)
		if err != nil || len(preview.Choices["teams"]) != 1 || preview.Choices["teams"][0].Value != id {
			t.Fatalf("valid preview after bad UUID: %+v, error=%v", preview, err)
		}
		return nil
	}
	if err := check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, check); err != nil {
		t.Fatal(err)
	}
}
