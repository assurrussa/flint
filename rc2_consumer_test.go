package flint_test

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type officeArticle struct {
	ID       int64
	Summary  string
	Revision int64
}

func (officeArticle) TableName() string { return "office_articles" }

func officeArticles(withHints bool) flint.Registration {
	options := []fields.Option{fields.Editable()}
	if withHints {
		options = append(options,
			fields.MaxLength(300, fields.SoftLimit), fields.Counter(),
			fields.Placeholder("Add a summary"), fields.Tooltip("Shown in the article list."),
		)
	}
	return flint.Model(flint.Resource[officeArticle]{
		Key: "articles", Title: "Articles",
		Fields: []flint.Field{
			fields.Textarea("summary", "Summary", options...),
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
	}, flint.ModelOptions[officeArticle]{
		Scope: crud.AllRows[officeArticle],
		Authorize: func(ctx context.Context, op resource.Operation, _ *officeArticle) error {
			staff, ok := flint.PrincipalFrom(ctx)
			if !ok || officeStaff(ctx, staff) != nil {
				return resource.ErrForbidden
			}
			switch op {
			case resource.List, resource.Create, resource.Update:
				return nil
			default:
				return resource.ErrForbidden
			}
		},
	})
}

func officeStaff(_ context.Context, actor flint.Principal) error {
	if actor.Namespace == "laravel" && actor.Subject == "42" {
		return nil
	}
	return resource.ErrForbidden
}

func TestRC2Consumer(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client)+"/default", func(t *testing.T) { checkOfficeForm(t, client, false) })
		t.Run(string(client)+"/hints", func(t *testing.T) { checkOfficeForm(t, client, true) })
	}
}

func checkOfficeForm(t *testing.T, client flint.Client, withHints bool) {
	t.Helper()
	panel := flint.New(flint.Config{
		BasePath: "/office", Client: client, Authorize: officeStaff,
	}, flint.CRUD(officeArticles(withHints)))
	host := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory"}))
	if err := schema.Create(host.Context(), "office_articles", func(table *schema.Blueprint) {
		table.ID()
		table.Text("summary")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}

	const articles = "/office/articles"
	const article = articles + "/1"
	const field = "resource.fields.0."
	host.WithoutRedirects().Get(articles + "/create").AssertRedirect("/login")
	reader, editor := exampleUser("7"), exampleUser("42")
	host.ActingAs(&reader).Get(articles + "/create").AssertStatus(http.StatusForbidden)
	staff := host.ActingAs(&editor)
	staff.PostJSON(articles, map[string]any{"values": map[string]string{"summary": "First draft"}}).AssertOK()
	form := staff.Get(article+"/edit").AssertOK().AssertInertia("Flint/Resources/Form").
		AssertProp(field+"key", "summary").AssertProp(field+"kind", "textarea").
		AssertProp("record.values.summary", "First draft")
	patch := func(text string) map[string]any {
		return map[string]any{"revision": "1", "values": map[string]string{"summary": text}}
	}
	limit := strings.Repeat("Я", 299) + "🚲"
	if withHints {
		form.AssertProp(field+"maxLength", 300).AssertProp(field+"counter", true).
			AssertProp(field+"placeholder", "Add a summary").AssertProp(field+"tooltip", "Shown in the article list.")
		staff.PatchJSON(article, patch(limit+"!")).AssertStatus(http.StatusUnprocessableEntity)
	} else {
		form.AssertPropMissing(field + "maxLength").AssertPropMissing(field + "counter").
			AssertPropMissing(field + "placeholder").AssertPropMissing(field + "tooltip")
		limit += "!"
	}
	staff.PatchJSON(article, patch(limit)).AssertOK()
	staff.Get(article+"/edit").AssertOK().AssertProp("record.values.summary", limit).AssertProp("record.revision", "2")
	host.ActingAs(&reader).Get(article + "/edit").AssertStatus(http.StatusForbidden)
	host.ActingAs(&reader).PatchJSON(article, map[string]any{
		"revision": "2", "values": map[string]string{"summary": "Forbidden"},
	}).AssertStatus(http.StatusForbidden)
}

func TestRC2ConsumerReenable(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			url := "sqlite:" + filepath.Join(t.TempDir(), "office.sqlite")
			for _, phase := range []string{"enabled", "disabled", "restored"} {
				t.Run(phase, func(t *testing.T) {
					cfg := flint.Config{BasePath: "/office", Client: client, Authorize: officeStaff}
					panel := flint.New(cfg, flint.CRUD(officeArticles(phase != "disabled")))
					host := laraveltest.New(t, laravel.Options{
						Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
					}, laraveltest.Env(map[string]string{"DATABASE_URL": url, "SESSION_DRIVER": "memory"}))
					editor := exampleUser("42")
					staff := host.ActingAs(&editor)
					const path = "/office/articles"
					if phase == "enabled" {
						if err := schema.Create(host.Context(), "office_articles", func(table *schema.Blueprint) {
							table.ID()
							table.Text("summary")
							table.BigInteger("revision")
						}); err != nil {
							t.Fatal(err)
						}
						staff.PostJSON(path, map[string]any{"values": map[string]string{"summary": "Saved"}}).AssertOK()
					}
					form := staff.Get(path+"/1/edit").AssertOK().AssertInertia("Flint/Resources/Form").
						AssertProp("record.values.summary", "Saved").AssertProp("record.revision", "1")
					const counter = "resource.fields.0.counter"
					if phase == "disabled" {
						form.AssertPropMissing(counter)
					} else {
						form.AssertProp(counter, true)
					}
				})
			}
		})
	}
}
