//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type memberAccount struct {
	ID      int64
	Name    string
	Profile *memberProfile `model:"has_one,foreign_key=account_id"`
}

type memberProfile struct {
	ID        int64
	AccountID int64
	Bio       string
	Published bool
}

type attachable interface {
	attachLabel() string
}

type morphArticle struct {
	ID    int64
	Title string
}

func (a *morphArticle) attachLabel() string { return "article:" + a.Title }

type morphPhoto struct {
	ID      int64
	Caption string
}

func (p *morphPhoto) attachLabel() string { return "photo:" + p.Caption }

type morphNote struct {
	ID             int64
	Body           string
	AttachableType *string    `db:"attachable_type"`
	AttachableID   *int64     `db:"attachable_id"`
	Attachable     attachable `model:"morph_to"`
}

func TestHasOneScopedReadOnlyRelation(t *testing.T) {
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "hasone.sqlite")
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx := client.Context()

	if err := schema.Create(ctx, "member_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "member_profiles", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("account_id")
		table.String("bio")
		table.Boolean("published")
	}); err != nil {
		t.Fatal(err)
	}

	alice := memberAccount{Name: "Alice"}
	bob := memberAccount{Name: "Bob"}
	carol := memberAccount{Name: "Carol"}
	for _, m := range []*memberAccount{&alice, &bob, &carol} {
		if err := model.Create(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := model.Create(ctx, &memberProfile{AccountID: alice.ID, Bio: "Lead Engineer", Published: true}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &memberProfile{AccountID: bob.ID, Bio: "Private Draft", Published: false}); err != nil {
		t.Fatal(err)
	}

	compiled, err := laravelmodel.Compile(resource.Definition[memberAccount]{
		Key:   "accounts",
		Title: "Accounts",
		Fields: []resource.Field{
			fields.Text("name", "Name"),
		},
	}, laravelmodel.Options[memberAccount]{
		Scope:     func(_ context.Context, q *model.Builder[memberAccount]) *model.Builder[memberAccount] { return q },
		Authorize: func(context.Context, resource.Operation, *memberAccount) error { return nil },
		Relations: []laravelmodel.Relation[memberAccount]{
			laravelmodel.HasOne[memberAccount, memberProfile](
				"profile",
				"Profile",
				"profile",
				func(_ context.Context, q *model.Builder[memberProfile]) *model.Builder[memberProfile] {
					return q.WhereEq("published", true)
				},
				func(p memberProfile) string { return p.Bio },
			),
		},
	})
	if err != nil {
		t.Fatalf("Compile HasOne failed: %v", err)
	}

	page, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(page.Records) != 3 {
		t.Fatalf("List = %+v, %v", page, err)
	}
	if got := page.Records[0].Values["profile"]; got != "Lead Engineer" {
		t.Errorf("Alice profile = %#v, want Lead Engineer", got)
	}
	if got := page.Records[1].Values["profile"]; got != nil {
		t.Errorf("Bob unpublished profile = %#v, want nil (filtered by scope)", got)
	}
	if got := page.Records[2].Values["profile"]; got != nil {
		t.Errorf("Carol missing profile = %#v, want nil", got)
	}

	// ReadRecord also loads HasOne cleanly.
	detail, err := compiled.ReadRecord(ctx, page.Records[0].ID)
	if err != nil || detail.Values["profile"] != "Lead Engineer" {
		t.Fatalf("ReadRecord = %+v, %v", detail, err)
	}

	// Editable HasOne must be rejected at compile time.
	if _, err := laravelmodel.Compile(resource.Definition[memberAccount]{
		Key:   "accounts-bad",
		Title: "Accounts",
		Fields: []resource.Field{
			fields.Text("name", "Name"),
		},
	}, laravelmodel.Options[memberAccount]{
		Scope:     func(_ context.Context, q *model.Builder[memberAccount]) *model.Builder[memberAccount] { return q },
		Authorize: func(context.Context, resource.Operation, *memberAccount) error { return nil },
		Relations: []laravelmodel.Relation[memberAccount]{
			laravelmodel.HasOne[memberAccount, memberProfile](
				"profile",
				"Profile",
				"profile",
				func(_ context.Context, q *model.Builder[memberProfile]) *model.Builder[memberProfile] { return q },
				func(p memberProfile) string { return p.Bio },
				fields.Editable(),
			),
		},
	}); err == nil {
		t.Fatal("expected compile error for editable HasOne")
	}
}

func TestMorphToReadOnlyRelation(t *testing.T) {
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "morph.sqlite")
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Morphs:  []any{morphArticle{}, morphPhoto{}},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx := client.Context()

	if err := schema.Create(ctx, "morph_articles", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "morph_photos", func(table *schema.Blueprint) {
		table.ID()
		table.String("caption")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "morph_notes", func(table *schema.Blueprint) {
		table.ID()
		table.String("body")
		table.NullableMorphs("attachable")
	}); err != nil {
		t.Fatal(err)
	}

	article := morphArticle{Title: "Launch"}
	photo := morphPhoto{Caption: "Hero"}
	if err := model.Create(ctx, &article); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &photo); err != nil {
		t.Fatal(err)
	}

	n1 := morphNote{Body: "On article"}
	model.Associate(&n1, &article, "attachable")
	n2 := morphNote{Body: "On photo"}
	model.Associate(&n2, &photo, "attachable")
	n3 := morphNote{Body: "Detached"}
	for _, n := range []*morphNote{&n1, &n2, &n3} {
		if err := model.Create(ctx, n); err != nil {
			t.Fatal(err)
		}
	}

	compiled, err := laravelmodel.Compile(resource.Definition[morphNote]{
		Key:   "notes",
		Title: "Notes",
		Fields: []resource.Field{
			fields.Text("body", "Body"),
		},
	}, laravelmodel.Options[morphNote]{
		Scope:     func(_ context.Context, q *model.Builder[morphNote]) *model.Builder[morphNote] { return q },
		Authorize: func(context.Context, resource.Operation, *morphNote) error { return nil },
		Relations: []laravelmodel.Relation[morphNote]{
			laravelmodel.MorphTo[morphNote](
				"attachable",
				"Target",
				"attachable",
				func(target any) string {
					if a, ok := target.(attachable); ok {
						return a.attachLabel()
					}
					return "unknown"
				},
			),
		},
	})
	if err != nil {
		t.Fatalf("Compile MorphTo failed: %v", err)
	}

	page, err := compiled.List(ctx, resource.Query{})
	if err != nil || len(page.Records) != 3 {
		t.Fatalf("List = %+v, %v", page, err)
	}
	if got := page.Records[0].Values["attachable"]; got != "article:Launch" {
		t.Errorf("n1 attachable = %#v, want article:Launch", got)
	}
	if got := page.Records[1].Values["attachable"]; got != "photo:Hero" {
		t.Errorf("n2 attachable = %#v, want photo:Hero", got)
	}
	if got := page.Records[2].Values["attachable"]; got != nil {
		t.Errorf("n3 attachable = %#v, want nil", got)
	}

	detail, err := compiled.ReadRecord(ctx, page.Records[1].ID)
	if err != nil || detail.Values["attachable"] != "photo:Hero" {
		t.Fatalf("ReadRecord(n2) = %+v, %v", detail, err)
	}

	// Nil label or editable MorphTo must fail at Compile.
	if _, err := laravelmodel.Compile(resource.Definition[morphNote]{
		Key:    "notes-bad",
		Title:  "Notes",
		Fields: []resource.Field{fields.Text("body", "Body")},
	}, laravelmodel.Options[morphNote]{
		Scope:     func(_ context.Context, q *model.Builder[morphNote]) *model.Builder[morphNote] { return q },
		Authorize: func(context.Context, resource.Operation, *morphNote) error { return nil },
		Relations: []laravelmodel.Relation[morphNote]{
			laravelmodel.MorphTo[morphNote]("attachable", "Target", "attachable", nil),
		},
	}); err == nil {
		t.Fatal("expected compile error for MorphTo with nil label")
	}
}
