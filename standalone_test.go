package flint_test

import (
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/form"
)

func TestStandaloneScreens(t *testing.T) {
	cfg := panelConfig()
	cfg.BasePath, cfg.ClientFS = "/office", nil
	grid := flint.Grid{
		Title: "Notes", EmptyLabel: "No notes", Next: "/notes?page=2",
		Columns: []flint.GridColumn{{Key: "title", Label: "Title"}},
		Links:   []flint.GridAction{{Key: "create", Label: "Create", Path: "/notes/new"}},
		Rows: []flint.GridRow{{
			ID: "3", Values: map[string]any{"title": "Draft"},
			Actions: []flint.GridAction{
				{Key: "edit", Label: "Edit", Path: "/notes/3/edit"},
				{Key: "archive", Label: "Archive", Path: "/notes/3", Method: http.MethodDelete},
			},
		}},
	}
	index := func(r *web.Request) *web.Response { return flint.RenderGrid(r, grid) }
	editor := func(r *web.Request) *web.Response {
		return flint.RenderForm(r, http.MethodPut, "/notes/"+r.PathValue("id"), form.Form{
			Title: "Edit note", Submit: "Save", Fields: []form.Field{form.Text("title", "Title")},
		})
	}
	notes := flint.Module{ID: "notes", Routes: flint.Prefix("/notes",
		flint.Get("/", index).Renders(flint.GridPage).Menu("notes", "Notes"),
		flint.Get("/{id}/edit", editor).Renders(flint.FormPage).Child("notes", "notes.edit", "Edit"),
		flint.Put("/{id}", func(r *web.Request) *web.Response { return web.JSON(r.PathValue("id")) }),
	)}
	extra := flint.Module{ID: "favorites", Routes: []flint.Route{
		flint.Get("/favorites", index).Renders(flint.GridPage),
		flint.Get("/quick/{id}", editor).Renders(flint.FormPage),
	}}
	panel := flint.New(cfg, flint.Sidebar(), flint.Breadcrumbs(), notes, extra)
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	for _, path := range []string{"/office/notes", "/office/favorites"} {
		app.Get(path).AssertOK().AssertInertia(flint.GridPage).AssertPropMissing("resource").
			AssertProp("grid.next", "/office/notes?page=2").AssertProp("grid.links.0.url", "/office/notes/new").
			AssertProp("grid.rows.0.actions.0.url", "/office/notes/3/edit").
			AssertProp("grid.rows.0.actions.1.url", "/office/notes/3").
			AssertProp("navigation.1.id", "notes").AssertPropMissing("navigation.2")
	}
	app.Get("/office/notes/3/edit").AssertOK().AssertInertia(flint.FormPage).AssertPropMissing("resource").
		AssertProp("form.method", "PUT").AssertProp("form.url", "/office/notes/3").AssertProp("form.values.title", "").
		AssertProp("form.back.url", "/office/notes").AssertProp("breadcrumbs.2.id", "notes.edit")
	app.PutJSON("/office/notes/3", struct{}{}).AssertOK()
	app.Get("/admin/notes").AssertNotFound()
}

func TestStandaloneRouteDeclarations(t *testing.T) {
	original := []flint.Route{flint.Post("/", testRoute), flint.Patch("/{id}", testRoute)}
	group := flint.Prefix("/notes", original...)
	if group[0].Path != "/notes" || group[1].Path != "/notes/{id}" || original[0].Path != "/" || original[1].Path != "/{id}" {
		t.Fatal("prefix must preserve the caller's routes and parameters")
	}
	for _, tc := range []struct {
		route flint.Route
		want  string
	}{
		{flint.Prefix("//invalid", original...)[0], "invalid or reserved route"},
		{flint.Prefix("/notes", flint.Get("relative", testRoute))[0], "invalid or reserved route"},
		{flint.Get("/notes", testRoute).Can(""), "nonempty permission"},
		{flint.Post("/notes", testRoute).Renders(flint.GridPage), "GET handler"},
		{flint.Get("/notes", nil).Renders(flint.FormPage), "GET handler"},
		{flint.Get("/notes", testRoute).Renders(flint.FormPage), "requires page"},
		{flint.Get("/notes", testRoute).Renders(flint.GridPage), "requires page"},
	} {
		panel := flint.New(panelConfig(), flint.Module{ID: "notes", Routes: []flint.Route{tc.route}})
		assertStartupError(t, panel, tc.want)
	}
}

func TestStandaloneInvalidTargets(t *testing.T) {
	cfg := panelConfig()
	cfg.ClientFS = nil
	var target string
	panel := flint.New(cfg, flint.Module{ID: "notes", Routes: []flint.Route{
		flint.Get("/new", func(r *web.Request) *web.Response {
			return flint.RenderForm(r, http.MethodPost, target, form.Form{
				Title: "Note", Submit: "Save", Fields: []form.Field{form.Text("title", "Title")},
			})
		}).Renders(flint.FormPage),
		flint.Get("/notes", func(r *web.Request) *web.Response {
			return flint.RenderGrid(r, flint.Grid{
				Title: "Notes", EmptyLabel: "Empty", Columns: []flint.GridColumn{{Key: "title", Label: "Title"}},
				Links: []flint.GridAction{{Key: "new", Label: "Create", Path: target}},
			})
		}).Renders(flint.GridPage),
	}})
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	invalid := []string{"//example.org", "https://example.org", "relative", "/../other", "/%2e%2e/other", "/x#frag", "/%5cfoo"}
	for _, target = range invalid {
		app.Get("/admin/new").AssertStatus(http.StatusInternalServerError)
		app.Get("/admin/notes").AssertStatus(http.StatusInternalServerError)
	}
}
