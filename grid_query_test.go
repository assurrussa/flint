//go:build !flintfast

package flint_test

import (
	"net/http"
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/form"
)

func TestGridListSelection(t *testing.T) {
	cfg := panelConfig()
	cfg.BasePath, cfg.ClientFS = "/private/office", nil
	links := []datagrid.PageLink{{URL: "/notes?page=1", Label: "1"}, {}, {Label: "3", Active: true}}
	var selected datagrid.Query
	index := func(r *web.Request) *web.Response {
		grid := flint.Grid{
			Description: "Visible to you", Searchable: true, PageSizes: []int{10, 20},
			Columns: []flint.GridColumn{
				{Key: "title", Label: "Title", Sortable: true}, {Key: "updated", Label: "Updated", Format: "datetime"},
			},
			Filters: []form.Field{
				form.Text("team", "Team"),
				form.Select("stage", "Stage", form.Choice{Value: "review", Label: "Review"}),
			},
			Navigation: datagrid.Navigation{PreviousURL: "/notes?page=2", NextURL: "/notes?page=4", Links: links},
		}
		if err := grid.ReadQuery(r, "/notes?trash=1"); err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		selected = grid.Query
		return flint.RenderGrid(r, grid)
	}
	panel := flint.New(cfg, flint.Module{ID: "notes", Routes: []flint.Route{flint.GetGrid("/notes", index).Menu("notes", "Notes")}})
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	const list = "/private/office/notes"
	const filters = "filter.search=hello+world&filter.stage=review&filter.team=R%26D&perPage=20&sort=-title&trash=1"
	app.Get(list+"?page=3&private=omit&filter.search=+hello+world+&filter.team=R%26D&sort=-title&filter.stage=review&perPage=20").
		AssertOK().AssertInertia(flint.GridPage).AssertPropMissing("resource").AssertPropMissing("grid.query").
		AssertProp("grid.description", "Visible to you").AssertProp("grid.columns.1.format", "datetime").
		AssertProp("grid.selection.url", list+"?"+filters).AssertProp("grid.selection.desc", true).
		AssertProp("grid.selection.filters.team", "R&D").AssertProp("grid.selection.search", "hello world").
		AssertProp("grid.next", list+"?page=4").AssertProp("grid.previous", list+"?page=2").
		AssertProp("grid.numbers.0.url", list+"?page=1").AssertProp("grid.numbers.2.active", true)
	if selected.Page != 3 || selected.PageSize != 20 || selected.Sort != "title" || !selected.Desc ||
		selected.Search != "hello world" || selected.PageURL.String() != "/notes?"+filters ||
		len(selected.Filters) != 2 || links[0].URL != "/notes?page=1" {
		t.Fatalf("unexpected query or modified links: %+v %+v", selected, links)
	}
	app.Get(list).AssertOK().AssertProp("grid.selection.url", list+"?trash=1")
	if selected.Page != 1 || selected.PageSize != 10 {
		t.Fatalf("unexpected defaults: %+v", selected)
	}
	for _, invalid := range []string{
		"filter.stage=forged", "sort=updated", "sort=-", "sort=title&sort=-title",
		"filter.unknown=1", "filter.search=a&filter.search=b", "page=0", "page=100001", "page=1&page=2", "perPage=11", "cursor=a",
	} {
		app.Get(list + "?" + invalid).AssertStatus(http.StatusBadRequest)
	}
}

func TestGridCustomQueryAndNavigation(t *testing.T) {
	cfg := panelConfig()
	cfg.ClientFS = nil
	grid := flint.Grid{
		Title: "Notes", Searchable: true, Columns: []flint.GridColumn{{Key: "title", Label: "Title"}},
		Query: datagrid.Query{Search: "draft", PageURL: &url.URL{Path: "/notes", RawQuery: "scope=me&page=2&cursor=old"}},
	}
	panel := flint.New(cfg, flint.Module{ID: "notes", Routes: []flint.Route{
		flint.GetGrid("/notes", func(r *web.Request) *web.Response {
			return flint.RenderGrid(r, grid)
		}),
	}})
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	const page = "/admin/notes?page=2"
	grid.Navigation.ResetURL = "/notes?page=1"
	app.Get(page).AssertOK().AssertProp("grid.selection.url", "/admin/notes?filter.search=draft&scope=me").
		AssertProp("grid.reset", "/admin/notes?page=1")
	if grid.Query.PageURL.RawQuery != "scope=me&page=2&cursor=old" {
		t.Fatal("the shared URL changed")
	}
	for _, invalid := range []string{"/other?page=1", "/notes?page=2"} {
		grid.Navigation.ResetURL = invalid
		app.Get(page).AssertOK().AssertPropMissing("grid.reset")
	}
	for _, invalid := range []datagrid.Navigation{
		{NextURL: "//host.test"},
		{PreviousURL: "/../escape"},
		{ResetURL: "https://host.test"},
		{Links: []datagrid.PageLink{{URL: "/%2e%2e/x"}}},
	} {
		grid.Navigation = invalid
		app.Get(page).AssertStatus(http.StatusInternalServerError)
	}
	grid.Navigation = datagrid.Navigation{}
	grid.Query.PageURL = nil
	app.Get(page+"&token=private").AssertOK().AssertProp("grid.selection.url", "/admin/notes?filter.search=draft")
	for _, invalid := range []form.Field{
		form.Text("search", "Search"), form.Textarea("stage", "Stage"),
		form.DateTime("day", "Day"), form.Text("actor", "Actor").ReadOnly(),
	} {
		grid.Filters = []form.Field{invalid}
		app.Get(page).AssertStatus(http.StatusInternalServerError)
	}
	grid.Filters = nil
	grid.Columns[0].Format = "html"
	app.Get(page).AssertStatus(http.StatusInternalServerError)
}
