package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type initialProduct struct {
	ID     int64
	Name   string
	Note   *string
	Active bool
	Price  int8
	Label  inventoryLabel
	Size   string
	Sizes  db.JSON[[]string]
	Flag   initialFlag
	Title  initialText
	Detail *initialText
}

type initialFlag bool

func (initialFlag) MarshalJSON() ([]byte, error) { return []byte(`"yes"`), nil }

type initialText string

func (initialText) MarshalText() ([]byte, error) { return []byte("formatted"), nil }

func initialProductForm(declared ...resource.Field) (laravelmodel.Compiled, error) {
	return laravelmodel.Compile(resource.Definition[initialProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: declared,
	}, laravelmodel.Options[initialProduct]{
		Scope:     func(_ context.Context, q *model.Builder[initialProduct]) *model.Builder[initialProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *initialProduct) error { return nil },
	})
}

func TestInitialValuesAreCreateFormSuggestions(t *testing.T) {
	t.Parallel()
	keys := []string{"S", "M"}
	sizes := []resource.Choice{{Value: "S", Label: "Small"}, {Value: "M", Label: "Medium"}}
	selected := fields.MultiSelect("sizes", "Sizes", sizes, fields.Editable(), fields.Initial(keys))
	keys[0] = "unavailable"
	compiled, err := initialProductForm(
		fields.Text("name", "Name", fields.Editable(), fields.Initial("New"), fields.Required()),
		fields.Textarea("note", "Note", fields.Editable(), fields.Initial("Notes")),
		fields.Boolean("active", "Active", fields.Editable(), fields.Initial(false)),
		fields.Integer("price", "Price", fields.Editable(), fields.Initial(0)),
		fields.Select("size", "Size", sizes, fields.Editable(), fields.Initial("M")),
		selected,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range compiled.Definition().Fields {
		if field.Initial != nil {
			t.Fatalf("initial value leaked into descriptor of %s", field.Key)
		}
	}
	selected.Initial.Value = []string{"M"}
	want := map[string]any{
		"name": "New", "note": "Notes", "active": false, "price": "0", "size": "M", "sizes": []string{"S", "M"},
	}
	first, err := compiled.Form(t.Context(), "", resource.Create)
	if err != nil || !reflect.DeepEqual(first.Values, want) {
		t.Fatalf("initial form = %+v, %v", first, err)
	}
	first.Values["active"] = true
	if chosen, ok := first.Values["sizes"].([]string); ok {
		chosen[0] = "changed"
	}
	second, err := compiled.CreateForm(t.Context(), map[string]string{"name": "Other"})
	if err != nil || !reflect.DeepEqual(second.Values, want) {
		t.Fatalf("initial form changed between requests: %+v, %v", second, err)
	}
	_, err = compiled.Create(t.Context(), resource.Mutation{})
	var validation *resource.ValidationError
	if !errors.As(err, &validation) || validation.Fields["name"] == "" {
		t.Fatalf("missing name was supplied by the create form: %v", err)
	}
}

func TestInitialValuesUseFormScalarsForNamedTypes(t *testing.T) {
	t.Parallel()
	compiled, err := initialProductForm(
		fields.Boolean("flag", "Flag", fields.Editable(), fields.Initial(true)),
		fields.Text("title", "Title", fields.Editable(), fields.Initial("New")),
		fields.Textarea("detail", "Detail", fields.Editable(), fields.Initial("Notes")),
	)
	if err != nil {
		t.Fatal(err)
	}
	form, err := compiled.Form(t.Context(), "", resource.Create)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(form.Values)
	if err != nil {
		t.Fatal(err)
	}
	var submitted struct {
		Flag   initialFlag  `json:"flag"`
		Title  initialText  `json:"title"`
		Detail *initialText `json:"detail"`
	}
	if err := json.Unmarshal(payload, &submitted); err != nil {
		t.Fatalf("cannot submit initial values %s: %v", payload, err)
	}
	if !submitted.Flag || submitted.Title != "New" || submitted.Detail == nil || *submitted.Detail != "Notes" {
		t.Fatalf("custom encoding changed the initial form values: %s", payload)
	}
}

func TestEmptyInitialMultiSelectIsAnArray(t *testing.T) {
	t.Parallel()
	choices := []resource.Choice{{Value: "M", Label: "Medium"}}
	compiled, err := initialProductForm(
		fields.MultiSelect("sizes", "Sizes", choices, fields.Editable(), fields.Initial([]string(nil))),
	)
	if err != nil {
		t.Fatal(err)
	}
	record, err := compiled.Form(t.Context(), "", resource.Create)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(record.Values)
	if err != nil || string(encoded) != `{"sizes":[]}` {
		t.Fatalf("empty multiselect would submit an invalid value: %s, %v", encoded, err)
	}
}

func TestRejectInvalidInitialValues(t *testing.T) {
	t.Parallel()
	choices := []resource.Choice{{Value: "M", Label: "Medium"}}
	for _, field := range []resource.Field{
		fields.Text("name", "Name", fields.Initial("Read only")),
		fields.Text("name", "Name", fields.Editable(), fields.InitialFromFilter("other")),
		fields.Text("label", "Label", fields.Editable(), fields.Initial(inventoryLabel("New"))),
		fields.RichText("note", "Note", fields.Editable(), fields.Initial("text")),
		fields.Boolean("active", "Active", fields.Editable(), fields.Initial("true")),
		fields.Integer("price", "Price", fields.Editable(), fields.Initial(128)),
		fields.Select("size", "Size", choices, fields.Editable(), fields.Initial("L")),
		fields.MultiSelect("sizes", "Sizes", choices, fields.Editable(), fields.Initial([]string{"M", "M"})),
		fields.File("name", "File", resource.Upload{MaxBytes: 10, MediaTypes: []string{"text/plain"}}, fields.Initial("key")),
	} {
		if _, err := initialProductForm(field); err == nil || !strings.Contains(err.Error(), "initial") {
			t.Errorf("field %s accepted invalid initial value or failed for another reason: %v", field.Key, err)
		}
	}
}

func TestInitialRelationChoiceIsScopedAndRechecked(t *testing.T) {
	ctx := relationDB(t).Context(t.Context())
	scope := func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	}
	def, opts := relatedResource(scope)
	bind := func(option fields.Option) {
		opts.Relations[0] = laravelmodel.BelongsTo[relatedProduct]("category", "Category", "category", scope,
			func(c relatedCategory) string { return c.Name }, fields.Editable(), option)
	}
	bind(fields.Initial(1))
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Fatal("accepted a constant relation ID")
	}
	bind(fields.InitialFromFilter("group"))
	if _, err := laravelmodel.Compile(def, opts); err == nil {
		t.Fatal("accepted an undeclared relation filter")
	}
	opts.Filters = []crud.Option[relatedProduct]{crud.WithFilters(crud.Scope("group", "Group",
		func(q *model.Builder[relatedProduct], id int64) *model.Builder[relatedProduct] {
			return q.WhereEq("category_id", id)
		}))}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		if err := model.Create(ctx, &relatedCategory{Name: "Earlier", Available: true}); err != nil {
			t.Fatal(err)
		}
	}
	last := relatedCategory{Name: "Last", Available: true}
	if err := model.Create(ctx, &last); err != nil {
		t.Fatal(err)
	}
	filters := map[string]string{"group": "51"}
	form, err := compiled.CreateForm(ctx, filters)
	if err != nil || form.Values["category"] != "51" || len(form.Choices["category"]) != 51 ||
		form.Choices["category"][50].Label != last.Name {
		t.Fatalf("scoped choice beyond first 50: %+v, %v", form, err)
	}
	if err := model.Update(ctx, &last, db.Values{"available": false}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"51", "999", "invalid", ""} {
		hidden, err := compiled.CreateForm(ctx, map[string]string{"group": id})
		if err != nil || len(hidden.Values) != 0 || len(hidden.Choices["category"]) != 50 {
			t.Fatalf("unavailable choice %q: %+v, %v", id, hidden, err)
		}
	}
	_, err = compiled.Create(ctx, resource.Mutation{Values: map[string]json.RawMessage{"category": json.RawMessage(`"51"`)}})
	var validation *resource.ValidationError
	if !errors.As(err, &validation) || validation.Fields["category"] == "" {
		t.Fatalf("no validation error after category became unavailable: %v", err)
	}
}

type initialTeam struct {
	ID     string
	Active bool
}

type initialMember struct {
	ID     int64
	TeamID string
	Team   *initialTeam `model:"belongs_to"`
}

func initialMemberResource(t *testing.T) laravelmodel.Compiled {
	t.Helper()
	compiled, err := laravelmodel.Compile(resource.Definition[initialMember]{
		Key: "members", Title: "Members", Concurrency: resource.Concurrency{LastWriteWins: true},
	}, laravelmodel.Options[initialMember]{
		Scope:     func(_ context.Context, q *model.Builder[initialMember]) *model.Builder[initialMember] { return q },
		Authorize: func(context.Context, resource.Operation, *initialMember) error { return nil },
		Filters: []crud.Option[initialMember]{crud.WithFilters(crud.Scope("group", "Group",
			func(q *model.Builder[initialMember], key string) *model.Builder[initialMember] {
				return q.WhereEq("team_id", key)
			}))},
		Relations: []laravelmodel.Relation[initialMember]{
			laravelmodel.BelongsTo[initialMember]("team", "Team", "team",
				func(_ context.Context, q *model.Builder[initialTeam]) *model.Builder[initialTeam] {
					return q.WhereEq("active", true)
				}, func(team initialTeam) string { return team.ID }, fields.Editable(), fields.InitialFromFilter("group")),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}

func TestInitialStringChoiceRequiresAnExactKey(t *testing.T) {
	ctx := relationDB(t).Context(t.Context())
	if _, err := db.Exec(ctx, "CREATE TABLE initial_teams (id TEXT PRIMARY KEY COLLATE NOCASE, active INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO initial_teams VALUES ('ABC', 1)"); err != nil {
		t.Fatal(err)
	}
	compiled := initialMemberResource(t)
	for _, key := range []string{"ABC", "abc"} {
		form, err := compiled.CreateForm(ctx, map[string]string{"group": key})
		if err != nil || len(form.Choices["team"]) != 1 || (form.Values["team"] == "ABC") != (key == "ABC") {
			t.Fatalf("selection %q: %+v, %v", key, form, err)
		}
		if _, selected := form.Values["team"]; key == "abc" && selected {
			t.Fatal("selected a key absent from the choices")
		}
	}
}

func postgresTeamFixture(t *testing.T) (context.Context, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	dsn := os.Getenv("FLINT_TEST_RESOURCE_POSTGRES_URL")
	if dsn == "" {
		t.Skip("Set FLINT_TEST_RESOURCE_POSTGRES_URL to a disposable database.")
	}
	database, err := db.Open(db.Config{URL: dsn, MaxConnections: 1}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	ctx := database.Context(t.Context())
	if _, err := db.Exec(ctx, "CREATE TEMP TABLE initial_teams (id uuid PRIMARY KEY, active boolean)"); err != nil {
		t.Fatal(err)
	}
	const id = "5b28cf19-e724-48c3-a647-dedf1ed0e760"
	if _, err := db.Exec(ctx, "INSERT INTO initial_teams VALUES (?, TRUE)", id); err != nil {
		t.Fatal(err)
	}
	return ctx, id
}

func TestInitialStringChoiceIgnoresInvalidPostgresUUID(t *testing.T) {
	ctx, id := postgresTeamFixture(t)
	compiled := initialMemberResource(t)
	check := func(ctx context.Context) error {
		form, err := compiled.CreateForm(ctx, map[string]string{"group": "not-a-uuid"})
		if err != nil {
			return err
		}
		choices := form.Choices["team"]
		if _, selected := form.Values["team"]; selected || len(choices) != 1 || choices[0].Value != id {
			t.Fatalf("invalid UUID should leave all choices available and none selected: %+v", form)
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
