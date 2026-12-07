package laravelmodel_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type family struct {
	ID      int64
	Visible bool
	Items   []familyItem `model:"has_many,foreign_key=family_id"`
	First   []familyItem `model:"has_many,foreign_key=family_id,scope=FirstItem"`
}

type familyItem struct {
	ID       int64
	FamilyID int64
	Name     string
	Visible  bool
}

func (familyItem) FirstItem(q *model.Builder[familyItem]) *model.Builder[familyItem] {
	return q.OrderBy("id").Limit(1)
}

func familyDB(t *testing.T) *db.DB {
	t.Helper()
	return openFamilyDB(t, "sqlite:"+filepath.Join(t.TempDir(), "family.sqlite"), sqlite.Driver)
}

func openFamilyDB(t *testing.T, dsn string, driver db.Driver) *db.DB {
	t.Helper()
	conn, err := db.Open(db.Config{URL: dsn}, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := conn.Context(t.Context())
	if err := schema.Create(ctx, "families", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("visible")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "family_items", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("family_id")
		table.String("name")
		table.Boolean("visible")
	}); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestHasManyIntersectsNativeRelationAndChildScope(t *testing.T) {
	primary, tenant := familyDB(t), familyDB(t)
	ctx := primary.Context(t.Context())
	for _, conn := range []*db.DB{primary, tenant} {
		for _, visible := range []bool{true, false} {
			if err := model.Create(conn.Context(ctx), &family{Visible: visible}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, row := range []familyItem{
		{FamilyID: 1, Visible: true, Name: "Other connection"},
		{FamilyID: 1, Visible: true, Name: "Visible"},
		{FamilyID: 1, Name: "Hidden"},
		{FamilyID: 2, Name: "Extra"},
		{FamilyID: 1, Name: "Extra"},
	} {
		conn := tenant
		if i == 0 {
			conn = primary
		}
		if err := model.Create(conn.Context(ctx), &row); err != nil {
			t.Fatal(err)
		}
	}
	parentDefinition := resource.Definition[family]{Key: "families", Title: "Families"}
	parent, err := laravelmodel.Compile(parentDefinition, laravelmodel.Options[family]{
		Scope: func(_ context.Context, q *model.Builder[family]) *model.Builder[family] {
			return q.On(tenant).WhereEq("visible", true)
		},
		Authorize: func(context.Context, resource.Operation, *family) error { return nil },
		HasMany:   []laravelmodel.ChildList[family]{laravelmodel.HasMany[family, familyItem]("items", "family-items")},
	})
	if err != nil {
		t.Fatal(err)
	}
	scoped := func(ctx context.Context, q *model.Builder[familyItem]) *model.Builder[familyItem] {
		if db.From(ctx) != primary {
			t.Error("child scope did not retain the request database")
		}
		return q.WhereEq("visible", true).OrWhereEq("name", "Extra")
	}
	definition := resource.Definition[familyItem]{
		Key: "family-items", Title: "Items", Fields: []resource.Field{fields.Text("name", "Name")},
	}
	opts := laravelmodel.Options[familyItem]{
		Scope: scoped,
		Authorize: func(ctx context.Context, op resource.Operation, _ *familyItem) error {
			if db.From(ctx) != primary {
				return resource.ErrForbidden
			}
			if op != resource.List {
				t.Errorf("unexpected mutation policy: %s", op)
			}
			return nil
		},
	}
	read := familyReader(t, parent, definition, opts)
	page, err := read(ctx, "1", resource.Query{})
	if err != nil || len(page.Records) != 2 || page.Total != 2 || page.CanCreate {
		t.Fatalf("unexpected child page: %+v, %v", page, err)
	}
	if page.Records[0].Values["name"] != "Visible" || page.Records[1].Values["name"] != "Extra" {
		t.Fatalf("incorrect related rows: %+v", page.Records)
	}
	_, err = read(ctx, "2", resource.Query{})
	if !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("invisible parent: %v", err)
	}
	opts.Scope = func(ctx context.Context, q *model.Builder[familyItem]) *model.Builder[familyItem] {
		return scoped(ctx, q).On(primary)
	}
	read = familyReader(t, parent, definition, opts)
	_, err = read(ctx, "1", resource.Query{})
	if err == nil {
		t.Fatal("accepted a different child database")
	}
	opts.Scope = scoped
	opts.Authorize = func(context.Context, resource.Operation, *familyItem) error { return resource.ErrForbidden }
	read = familyReader(t, parent, definition, opts)
	_, err = read(ctx, "1", resource.Query{})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("denied child list: %v", err)
	}
}

func TestHasManyNativeLimit(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { checkHasManyNativeLimit(t, familyDB(t)) })
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"postgres", "FLINT_TEST_HAS_MANY_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_HAS_MANY_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			dsn := os.Getenv(fixture.env)
			if dsn == "" {
				t.Skip("requires a disposable database")
			}
			checkHasManyNativeLimit(t, openFamilyDB(t, dsn, fixture.driver))
		})
	}
}

func checkHasManyNativeLimit(t *testing.T, connection *db.DB) {
	t.Helper()
	ctx := connection.Context(t.Context())
	row := family{Visible: true}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"First", "Second"} {
		if err := model.Create(ctx, &familyItem{FamilyID: row.ID, Name: name, Visible: true}); err != nil {
			t.Fatal(err)
		}
	}
	parentDefinition := resource.Definition[family]{Key: "families", Title: "Families"}
	parent, err := laravelmodel.Compile(parentDefinition, laravelmodel.Options[family]{
		Scope:     func(_ context.Context, q *model.Builder[family]) *model.Builder[family] { return q },
		Authorize: func(context.Context, resource.Operation, *family) error { return nil },
		HasMany:   []laravelmodel.ChildList[family]{laravelmodel.HasMany[family, familyItem]("first", "family-items")},
	})
	if err != nil {
		t.Fatal(err)
	}
	definition := resource.Definition[familyItem]{
		Key: "family-items", Title: "Items", Fields: []resource.Field{fields.Text("name", "Name")},
	}
	read := familyReader(t, parent, definition, laravelmodel.Options[familyItem]{
		Scope:     func(_ context.Context, q *model.Builder[familyItem]) *model.Builder[familyItem] { return q },
		Authorize: func(context.Context, resource.Operation, *familyItem) error { return nil },
	})
	page, err := read(ctx, "1", resource.Query{})
	if err != nil || len(page.Records) != 1 || page.Total != 1 || page.Records[0].Values["name"] != "First" {
		t.Fatalf("native limited association: %+v, %v", page, err)
	}
}

func familyReader(
	t *testing.T, parent laravelmodel.Compiled, definition resource.Definition[familyItem], opts laravelmodel.Options[familyItem],
) func(context.Context, string, resource.Query) (resource.Page, error) {
	t.Helper()
	child, err := laravelmodel.Compile(definition, opts)
	if err != nil {
		t.Fatal(err)
	}
	lists, err := parent.RelatedLists(map[string]laravelmodel.Compiled{definition.Key: child})
	if err != nil || len(lists) != 1 {
		t.Fatalf("relation binding: %v, %v", lists, err)
	}
	return lists[0].Read
}
