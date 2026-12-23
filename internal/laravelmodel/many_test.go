package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type lesson struct {
	ID       int64
	Name     string
	CampusID *int64
	Campus   *location `model:"belongs_to,foreign_key=campus_id"`
	Mentors  []mentor  `model:"belongs_to_many,table=lesson_staff,parent_column=lesson_id,related_column=mentor_id"`
}

type location struct {
	ID   int64
	Name string
}
type mentor struct {
	ID       int64
	Name     string
	CampusID int64
}

type lessonAccess struct {
	panel, business                              *db.DB
	denyAttach, denyDetach, rollback, switchPool bool
	calls                                        int
}

func (a *lessonAccess) authorize(ctx context.Context, _ resource.Operation, _ *lesson) error {
	if db.From(ctx).Pool() != a.panel.Pool() {
		return errors.New("policy was redirected to the business database")
	}
	return nil
}

func (a *lessonAccess) hook(ctx context.Context, _ resource.Operation, _ lesson) error {
	if db.From(ctx).Pool() != a.business.Pool() || !db.InTransaction(ctx) {
		return errors.New("missing business transaction")
	}
	a.calls++
	if a.rollback {
		return errors.New("rollback after writing all links")
	}
	return nil
}

func (a *lessonAccess) registration() (resource.Definition[lesson], laravelmodel.Options[lesson]) {
	d := resource.Definition[lesson]{
		Key: "lessons", Title: "Lessons", Concurrency: resource.Concurrency{Snapshot: true},
		Fields: []resource.Field{fields.Text("name", "Name", fields.Editable(), fields.Required())},
	}
	campus := laravelmodel.BelongsTo[lesson]("campus", "Campus", "campus",
		func(_ context.Context, q *model.Builder[location]) *model.Builder[location] {
			return q.WhereGt("id", 0)
		},
		func(row location) string { return row.Name }, fields.Editable(), fields.SearchChoicesBy("name"))
	mentors := laravelmodel.BelongsToMany[lesson]("teachers", "Teachers", "mentors",
		func(_ context.Context, q *model.Builder[mentor]) *model.Builder[mentor] {
			return q.WhereNe("name", "Hidden")
		},
		func(row mentor) string { return row.Name }, fields.Editable(), fields.SearchChoicesBy("name")).
		MaxItems(2).
		AllowAttach(func(ctx context.Context, _ lesson, _ mentor) error {
			if a.denyAttach {
				return resource.ErrForbidden
			}
			return a.authorize(ctx, resource.Update, nil)
		}).
		AllowDetach(func(ctx context.Context, _ lesson, _ mentor) error {
			if a.denyDetach {
				return resource.ErrForbidden
			}
			return a.authorize(ctx, resource.Update, nil)
		}).Build()
	rule := laravelmodel.DependentRelation("teachers", []string{"campus"},
		func(_ context.Context, d laravelmodel.Draft[lesson], q *model.Builder[mentor]) *model.Builder[mentor] {
			if a.switchPool {
				return q.On(a.panel)
			}
			return q.WhereEq("campus_id", *d.Current.CampusID).OrWhereEq("name", "Hidden")
		})
	return d, laravelmodel.Options[lesson]{
		Connection: a.business,
		Scope:      func(_ context.Context, q *model.Builder[lesson]) *model.Builder[lesson] { return q },
		Authorize:  a.authorize, AfterWrite: a.hook, Relations: []laravelmodel.Relation[lesson]{campus, mentors},
		Reactive: []laravelmodel.Reaction[lesson]{rule},
	}
}

func lessonTables(t *testing.T, ctx context.Context, label string) {
	t.Helper()
	for name, fn := range map[string]func(*schema.Blueprint){
		"locations": func(b *schema.Blueprint) { b.ID(); b.String("name") },
		"mentors":   func(b *schema.Blueprint) { b.ID(); b.String("name"); b.BigInteger("campus_id") },
		"lessons":   func(b *schema.Blueprint) { b.ID(); b.String("name"); b.BigInteger("campus_id").Nullable() },
		"lesson_staff": func(b *schema.Blueprint) {
			b.BigInteger("lesson_id")
			b.BigInteger("mentor_id")
			b.Unique("lesson_id", "mentor_id")
		},
	} {
		if err := schema.Create(ctx, name, fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		"INSERT INTO locations (id,name) VALUES (1,'" + label + "'),(2,'West')",
		"INSERT INTO mentors (id,name,campus_id) VALUES (1,'Taylor',1),(2,'Jordan',1),(3,'Hidden',1),(4,'Sam',2)",
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConnectedRelationSnapshot(t *testing.T) {
	resourceDatabases(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
			"DATABASE_URL": "sqlite::memory:", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		}))
		tenant := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}},
			laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
		ctx, biz := app.Context(), tenant.Context()
		lessonTables(t, ctx, "Sentinel")
		lessonTables(t, biz, "East")
		if err := model.Create(ctx, &lesson{Name: "Untouched"}); err != nil {
			t.Fatal(err)
		}
		access := &lessonAccess{panel: db.From(ctx), business: db.From(biz)}
		c, err := laravelmodel.Compile(access.registration())
		if err != nil {
			t.Fatal(err)
		}
		checkLessonSelection(t, ctx, c, access)
		checkLessonConflicts(t, ctx, biz, c, access)
		row, err := model.Find[lesson](ctx, 1)
		if err != nil || row.Name != "Untouched" {
			t.Fatalf("panel row changed: %+v %v", row, err)
		}
	})
}

func lessonInput(raw string) resource.Mutation {
	return resource.Mutation{Values: map[string]json.RawMessage{
		"name": json.RawMessage(`"Design"`), "campus": json.RawMessage(`"1"`), "teachers": json.RawMessage(raw),
	}}
}

func checkLessonSelection(t *testing.T, ctx context.Context, c laravelmodel.Compiled, a *lessonAccess) {
	t.Helper()
	choices, err := c.SearchChoices(ctx, "", resource.Create, "campus", "East")
	if err != nil || len(choices) != 1 || choices[0].Label != "East" {
		t.Fatalf("campus search: %v %v", choices, err)
	}
	react := asCap[laravelmodel.ReactiveResource](t, c)
	preview := lessonInput(`["1"]`)
	delete(preview.Values, "name")
	search := &resource.FormSearch{Field: "teachers", Term: "Taylor"}
	result, err := react.PreviewForm(ctx, "", preview, search)
	if err != nil || len(result.Choices["teachers"]) != 1 {
		t.Fatalf("preview: %+v %v", result, err)
	}
	a.switchPool = true
	if _, err := react.PreviewForm(ctx, "", preview, search); err == nil {
		t.Fatal("preview accepted another pool")
	}
	if _, err := c.Create(ctx, lessonInput(`["1"]`)); err == nil {
		t.Fatal("save accepted another pool")
	}
	a.switchPool = false
	for _, bad := range []string{`["3"]`, `["4"]`, `["1","1"]`, `["2","1","4"]`, `["01"]`, `[1]`, "null"} {
		_, err = c.Create(ctx, lessonInput(bad))
		requireReactionCode(t, err, "teachers", "invalid_choice")
	}
	a.denyAttach = true
	if _, err = c.Create(ctx, lessonInput(`["1"]`)); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("attach denial: %v", err)
	}
	a.denyAttach = false
	saved, err := c.Create(ctx, lessonInput(`["2","1"]`))
	if err != nil || saved.ID != "1" || saved.Snapshot == "" || saved.Revision != "" || a.calls != 1 {
		t.Fatalf("create: %+v %v", saved, err)
	}
	edit, err := c.Form(ctx, "1", resource.Update)
	if err != nil || edit.Snapshot != saved.Snapshot {
		t.Fatalf("edit: %+v %v", edit, err)
	}
	if _, err = react.ReactiveForm(ctx, "1", edit); err != nil {
		t.Fatal(err)
	}
	_, err = c.UpdateRecord(ctx, "1", resource.UpdateCommand{Values: map[string]any{"name": "Missing snapshot"}})
	requireReactionCode(t, err, "_form", "invalid_snapshot")
	same, err := c.UpdateRecord(ctx, "1", resource.UpdateCommand{
		Snapshot: saved.Snapshot, Values: map[string]any{"teachers": []string{"1", "2"}},
	})
	if err != nil || same.Changed || a.calls != 1 {
		t.Fatalf("unchanged selection wrote: %+v %v", same, err)
	}
}

func checkLessonConflicts(t *testing.T, ctx, biz context.Context, c laravelmodel.Compiled, a *lessonAccess) {
	t.Helper()
	current := func(want ...string) resource.Record {
		t.Helper()
		row, err := c.Form(ctx, "1", resource.Update)
		ids, ok := row.Values["teachers"].([]string)
		if err != nil || !ok || !slices.Equal(ids, want) {
			t.Fatalf("teachers: %+v %v, want %v", row, err, want)
		}
		return row
	}
	original := current("1", "2")
	update := func(base resource.Record, values map[string]any) error {
		_, err := c.UpdateRecord(ctx, "1", resource.UpdateCommand{Snapshot: base.Snapshot, Values: values})
		return err
	}
	a.denyDetach = true
	if err := update(original, map[string]any{"teachers": []string{}}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal(err)
	}
	a.denyDetach = false
	a.rollback = true
	if err := update(original, map[string]any{"name": "Rollback", "teachers": []string{"1"}}); err == nil {
		t.Fatal("expected rollback")
	}
	a.rollback = false
	if current("1", "2").Snapshot != original.Snapshot {
		t.Fatal("rollback changed snapshot")
	}
	if err := update(original, map[string]any{"teachers": []string{"2"}}); err != nil {
		t.Fatal(err)
	}
	second := current("2")
	var conflict *resource.ConflictError
	if err := update(original, map[string]any{"name": "Outdated"}); !errors.As(err, &conflict) {
		t.Fatalf("stale links: %v", err)
	}
	if err := update(second, map[string]any{"name": "Current"}); err != nil {
		t.Fatal(err)
	}
	third := current("2")
	if third.Snapshot == second.Snapshot {
		t.Fatal("scalar change did not change the snapshot")
	}
	react := asCap[laravelmodel.ReactiveResource](t, c)
	if _, err := react.PreviewForm(ctx, "1", resource.Mutation{Snapshot: second.Snapshot}, nil); !errors.As(err, &conflict) {
		t.Fatalf("stale preview: %v", err)
	}
	latest := checkConcurrentLessons(t, ctx, c, third)
	if err := update(latest, map[string]any{"campus": nil, "teachers": []string{}}); err != nil {
		t.Fatal(err)
	}
	empty := current()
	if err := update(empty, map[string]any{"name": "Empty"}); err != nil {
		t.Fatal(err)
	}
	empty = current()
	if _, err := db.Exec(biz, "INSERT INTO lesson_staff (lesson_id,mentor_id) VALUES (1,1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Form(ctx, "1", resource.Update); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("membership without its required driver: %v", err)
	}
	if _, err := db.Exec(biz, "UPDATE lessons SET campus_id=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(biz, "UPDATE lesson_staff SET mentor_id=3 WHERE lesson_id=1"); err != nil {
		t.Fatal(err)
	}
	if err := update(empty, map[string]any{"teachers": []string{}}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("invisible membership accepted: %v", err)
	}
	if _, err := c.Form(ctx, "1", resource.Update); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("hidden links: %v", err)
	}
}

func checkConcurrentLessons(
	t *testing.T, ctx context.Context, c laravelmodel.Compiled, original resource.Record,
) resource.Record {
	t.Helper()
	type result struct {
		ids []string
		err error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for _, ids := range [][]string{{"1"}, {"1", "2"}} {
		go func() {
			<-start
			_, err := c.UpdateRecord(ctx, original.ID, resource.UpdateCommand{
				Snapshot: original.Snapshot, Values: map[string]any{"teachers": ids},
			})
			results <- result{ids, err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	var conflict *resource.ConflictError
	if first.err != nil || !errors.As(second.err, &conflict) {
		t.Fatalf("concurrent lesson writes: %v / %v", first.err, second.err)
	}
	latest, err := c.Form(ctx, original.ID, resource.Update)
	ids, ok := latest.Values["teachers"].([]string)
	if err != nil || !ok || !slices.Equal(ids, first.ids) || latest.Snapshot != conflict.Current.Snapshot {
		t.Fatalf("expected winning selection %v, got %+v, error %v", first.ids, latest, err)
	}
	return latest
}

func TestSnapshotConfiguration(t *testing.T) {
	t.Parallel()
	a := new(lessonAccess)
	for _, mode := range []resource.Concurrency{{}, {LastWriteWins: true}, {Snapshot: true, LastWriteWins: true}} {
		d, opts := a.registration()
		d.Concurrency = mode
		if _, err := laravelmodel.Compile(d, opts); err == nil {
			t.Errorf("accepted ambiguous mode %+v", mode)
		}
	}
}

func TestRelationFormRejectsNestedSelection(t *testing.T) {
	t.Parallel()
	p := new(basketPolicy)
	d, opts := p.definition()
	selection := laravelmodel.BelongsToMany[basketLine]("mentors", "Mentors", "mentors",
		func(_ context.Context, q *model.Builder[mentor]) *model.Builder[mentor] { return q },
		func(m mentor) string { return m.Name }, fields.Editable()).Build()
	opts.Repeaters = []laravelmodel.Group[basket]{p.lines().Relations(selection)}
	if _, err := laravelmodel.Compile(d, opts); err == nil || !strings.Contains(err.Error(), "parent form") {
		t.Fatalf("expected an unsupported nested selector error, got %v", err)
	}
}

func TestRelationFormRejectsSecondWriter(t *testing.T) {
	t.Parallel()
	resources := articleResources(t, new(editorialAccess))
	policy := func(context.Context, article, articleTag) error { return nil }
	opts := laravelmodel.Options[article]{
		Scope:     func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
		Relations: []laravelmodel.Relation[article]{
			laravelmodel.BelongsToMany[article]("labels", "Labels", "tags",
				func(_ context.Context, q *model.Builder[articleTag]) *model.Builder[articleTag] { return q },
				func(tag articleTag) string { return tag.Label }, fields.Editable()).MinItems(1).AllowAttach(policy).Build(),
		},
		RelationManagers: []laravelmodel.RelationManager[article]{
			laravelmodel.Related[article, articleTag]("tags", "tags").AllowDetach(policy),
		},
	}
	compiled, err := laravelmodel.Compile(resource.Definition[article]{
		Key: "articles", Title: "Articles", Concurrency: resource.Concurrency{Snapshot: true},
		Fields: []resource.Field{fields.Text("name", "Name", fields.Editable())},
	}, opts)
	if err != nil {
		t.Fatal(err)
	}
	resources["articles"] = compiled
	if err = laravelmodel.BindManagers(resources); err == nil {
		t.Fatal("enabled direct detach outside the form policy")
	}
}

func TestRelationFormRejectsForeignCustomWriter(t *testing.T) {
	t.Parallel()
	panel, business := relationDB(t), relationDB(t)
	a := &lessonAccess{panel: panel}
	d, opts := a.registration()
	opts.Scope = func(_ context.Context, q *model.Builder[lesson]) *model.Builder[lesson] { return q.On(business) }
	called := false
	opts.Create = func(context.Context, *lesson) error { called = true; return nil }
	c, err := laravelmodel.Compile(d, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Create(panel.Context(t.Context()), lessonInput(`["1"]`)); err == nil || called {
		t.Fatalf("custom create on another pool: invoked=%t, error=%v", called, err)
	}
}
