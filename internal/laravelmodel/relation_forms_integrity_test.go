package laravelmodel_test

import (
	"context"
	"errors"
	"strings"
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

func snapshotApp(t *testing.T) context.Context {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	}))
	return app.Context()
}

func TestRelationFormRejectsImplicitPoolWithCustomWriters(t *testing.T) {
	t.Parallel()
	ctx := snapshotApp(t)
	other := relationDB(t)
	lessonTables(t, ctx, "Local")
	lessonTables(t, other.Context(ctx), "Remote")
	for _, conn := range []*db.DB{db.From(ctx), other} {
		if err := model.Create(conn.Context(ctx), &lesson{Name: "Original"}); err != nil {
			t.Fatal(err)
		}
	}
	a := &lessonAccess{panel: db.From(ctx)}
	d, opts := a.registration()
	opts.Scope = func(_ context.Context, q *model.Builder[lesson]) *model.Builder[lesson] { return q.On(other) }
	opts.Create = func(context.Context, *lesson) error { t.Fatal("called foreign create"); return nil }
	opts.Update = func(context.Context, *lesson, db.Values) error { t.Fatal("called foreign update"); return nil }
	check := func(path string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "resource scope must use") {
			t.Errorf("%s did not reject the other database: %v", path, err)
		}
	}
	c, err := laravelmodel.Compile(d, opts)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Form(ctx, "1", resource.Update)
	check("edit", err)
	_, err = c.SearchChoices(ctx, "", resource.Create, "campus", "Remote")
	check("search", err)
	_, err = asCap[laravelmodel.ReactiveResource](t, c).PreviewForm(ctx, "", resource.Mutation{}, nil)
	check("preview", err)

	opts.Relations, opts.Reactive = nil, nil
	c, err = laravelmodel.Compile(d, opts)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Form(ctx, "1", resource.Update)
	check("snapshot edit", err)
	_, err = c.UpdateRecord(ctx, "1", resource.UpdateCommand{Snapshot: strings.Repeat("0", 64)})
	check("snapshot update", err)
	input := lessonInput("[]")
	delete(input.Values, "campus")
	delete(input.Values, "teachers")
	_, err = c.Create(ctx, input)
	check("snapshot create", err)
}

func TestRelationFormHostValidation(t *testing.T) {
	t.Parallel()
	ctx := snapshotApp(t)
	tenant := relationDB(t)
	biz := tenant.Context(ctx)
	lessonTables(t, biz, "East")
	a := &lessonAccess{panel: db.From(ctx), business: tenant}
	d, opts := a.registration()
	reject := func(ctx context.Context, row lesson) (validation.Errors, error) {
		if !db.InTransaction(ctx) || db.From(ctx).Pool() != tenant.Pool() || len(row.Mentors) != 1 {
			t.Fatal("validation must see the selected mentors in the business transaction")
		}
		var problems validation.Errors
		if row.Mentors[0].ID == 2 {
			key := "Mentors"
			if row.ID == 0 {
				key = "teachers"
			}
			problems.Add(key, "Instructor unavailable.")
		}
		return problems, nil
	}
	opts.ValidateCreate, opts.ValidateUpdate = reject, reject
	c, err := laravelmodel.Compile(d, opts)
	if err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		var invalid *resource.ValidationError
		if !errors.As(err, &invalid) || invalid.Fields["teachers"] != "Instructor unavailable." {
			t.Errorf("expected a field-specific validation problem, got %+v", invalid)
		}
	}
	_, err = c.Create(ctx, lessonInput(`["2"]`))
	check(err)
	original, err := c.Create(ctx, lessonInput(`["1"]`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.UpdateRecord(ctx, original.ID, resource.UpdateCommand{
		Snapshot: original.Snapshot, Values: map[string]any{"teachers": []string{"2"}},
	})
	check(err)
	current, err := c.Form(ctx, original.ID, resource.Update)
	if err != nil || current.Snapshot != original.Snapshot || a.calls != 1 {
		t.Fatalf("validation affected persisted links or called AfterWrite: %+v, %v", current, err)
	}
}

type namedSnapshot struct {
	ID       int64
	Title    initialText
	Subtitle *initialText
}

func TestSnapshotComparesStoredScalars(t *testing.T) {
	t.Parallel()
	ctx := snapshotApp(t)
	for _, query := range []string{
		"CREATE TABLE named_snapshots (id INTEGER PRIMARY KEY, title TEXT NOT NULL, subtitle TEXT)",
		"INSERT INTO named_snapshots VALUES (1, 'Original', 'Subtitle')",
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	c, err := laravelmodel.Compile(resource.Definition[namedSnapshot]{
		Key: "named-snapshots", Title: "Names", Concurrency: resource.Concurrency{Snapshot: true},
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Editable()), fields.Text("subtitle", "Subtitle", fields.Editable()),
		},
	}, laravelmodel.Options[namedSnapshot]{
		Scope:     func(_ context.Context, q *model.Builder[namedSnapshot]) *model.Builder[namedSnapshot] { return q },
		Authorize: func(context.Context, resource.Operation, *namedSnapshot) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"title = 'Current'", "subtitle = 'New'"} {
		before, err := c.Form(ctx, "1", resource.Update)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(ctx, "UPDATE named_snapshots SET "+change+" WHERE id=1"); err != nil {
			t.Fatal(err)
		}
		_, err = c.UpdateRecord(ctx, "1", resource.UpdateCommand{
			Snapshot: before.Snapshot,
			Values:   map[string]any{"title": initialText("Stale")},
		})
		var conflict *resource.ConflictError
		if !errors.As(err, &conflict) || conflict.Current.Snapshot == before.Snapshot {
			t.Errorf("a custom marshaler concealed a stored change %q: %v", change, err)
		}
	}
}
