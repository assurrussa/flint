package flint_test

import (
	"context"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/profile"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type aliasArticle struct {
	ID       int64  `db:"id,pk"`
	Title    string `db:"title"`
	Status   string `db:"status"`
	Views    int64  `db:"views"`
	Revision int64  `db:"revision"`
}

func (aliasArticle) TableName() string { return "alias_articles" }

func TestErgonomicAliasesDeclareResourceWithTwoImports(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	reg := flint.Model(flint.Resource[aliasArticle]{
		Key:         "articles",
		Title:       "Articles",
		Concurrency: flint.Revision("revision"),
		Scope:       flint.AllRows[aliasArticle],
		Authorize: func(_ context.Context, op flint.ResourceOperation, _ *aliasArticle) error {
			switch op {
			case flint.OpList, flint.OpCreate, flint.OpUpdate, flint.OpDelete:
				return nil
			default:
				return flint.ErrForbidden
			}
		},
		Presentation: flint.Presentation{
			Edit: flint.ModeDrawer,
			Tabs: []resource.FormTab{{
				Key:   "main",
				Title: "Main",
				Sections: []resource.FormSection{{
					Key:     "meta",
					Title:   "Meta",
					Columns: 2,
					Fields:  []string{"title", "status", "views"},
				}},
			}},
			Rules: map[string]resource.FieldRules{
				"views": {VisibleWhen: resource.Equal("status", "published")},
			},
		},
		Fields: fields.Merge(
			[]flint.Field{fields.Integer("id", "ID")},
			fields.EditableFields(
				fields.Text("title", "Title", fields.Required(), fields.ColSpanFull()),
				fields.Select("status", "Status", []flint.Choice{
					{Value: "draft", Label: "Draft"},
					{Value: "published", Label: "Published"},
				}, fields.ColSpan(1)),
				fields.Integer("views", "Views", fields.ColSpan(1), fields.Summarize(resource.SummarySum, resource.SummaryAvg)),
			),
		),
	})

	cfg := panelConfig()
	cfg.Client, cfg.ClientFS = flint.React, nil
	panel := flint.New(cfg, flint.Shell(flint.CRUD(reg))...)
	opts := appearanceAppOptions(t, panel, "alias_")
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	if err := schema.Create(app.Context(), "alias_articles", func(b *schema.Blueprint) {
		b.ID()
		b.String("title")
		b.String("status").Default("draft")
		b.BigInteger("views").Default(0)
		b.BigInteger("revision").Default(1)
	}); err != nil {
		t.Fatal(err)
	}
	app.Get("/admin/articles").AssertOK()
}

func TestProfileFieldsFromFormAdapter(t *testing.T) {
	t.Parallel()

	sec, err := profile.SectionFromForm("work", "Work details",
		form.Text("job_title", "Job title").Placeholder("Staff Engineer").Hint("Shown in team directory"),
		form.Textarea("bio", "Bio"),
		form.Select("dept", "Department", form.Choice{Value: "eng", Label: "Engineering"}),
		form.Checkbox("on_call", "On call"),
		form.Date("started_on", "Started on"),
	)
	if err != nil {
		t.Fatalf("ProfileSectionFromForm failed: %v", err)
	}
	if sec.Key != "work" || len(sec.Fields) != 5 {
		t.Fatalf("unexpected section: %+v", sec)
	}
	if sec.Fields[0].Kind != profile.Text || sec.Fields[0].Placeholder != "Staff Engineer" ||
		sec.Fields[0].Help != "Shown in team directory" {
		t.Fatalf("unexpected text field: %+v", sec.Fields[0])
	}
	if sec.Fields[1].Kind != profile.Textarea ||
		sec.Fields[2].Kind != profile.Select || len(sec.Fields[2].Options) != 1 ||
		sec.Fields[3].Kind != profile.Boolean ||
		sec.Fields[4].Kind != profile.Date {
		t.Fatalf("unexpected converted kinds: %+v", sec.Fields)
	}

	if _, err := profile.FieldFromForm(form.KeyValue("meta", "Meta")); err == nil {
		t.Fatal("expected unsupported form.KeyValue to fail ProfileFieldFromForm")
	}
	if _, err := profile.FieldFromForm(form.Color("accent", "Accent")); err == nil {
		t.Fatal("expected unsupported form.Color inputType to fail ProfileFieldFromForm")
	}
}
