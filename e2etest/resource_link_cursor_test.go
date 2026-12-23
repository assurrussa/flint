package e2etest_test

import (
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

func TestResourceLinkFollowsCursor(t *testing.T) {
	t.Parallel()
	def := reviewResourceDefinition("stream")
	def.Fields[0].Sortable = true
	def.Pagination = datagrid.Pagination{Strategy: datagrid.Cursor, DefaultSize: 1}
	order := resource.Sort{Key: "name", Direction: resource.Ascending}
	handler := func(r *web.Request) *web.Response {
		first, err := flint.From(r).Records().List(r, def.Key, resource.Query{Sort: order})
		if err != nil || first.Navigation.NextCursor == "" {
			t.Errorf("first page cursor = %q, %v", first.Navigation.NextCursor, err)
			return web.Abort(http.StatusInternalServerError)
		}
		base := flint.ResourceLink(def.Key)
		next := first.Navigation.NextCursor
		idOnly := pagination.Cursor{Values: map[string]any{"scope_review_records.id": int64(2)}}.String()
		byTeam := pagination.Cursor{Values: map[string]any{
			"scope_review_records.id": int64(2), "scope_review_records.target_team": "A",
		}}.String()
		assertResourceURL(t, r, base.Cursor(next), "", resource.ErrInvalidQuery)
		assertResourceURL(t, r, base.Sort(order).Cursor(idOnly), "", resource.ErrInvalidQuery)
		assertResourceURL(t, r, base.Sort(order).Cursor(byTeam), "", resource.ErrInvalidQuery)
		href, err := base.Sort(order).Cursor(next).URL(r)
		if err != nil {
			t.Error(err)
			return web.Abort(http.StatusInternalServerError)
		}
		return web.Redirect(href)
	}
	lookup := flint.Module{ID: "test.cursor", Routes: []flint.Route{{Method: http.MethodGet, Path: "/lookup", Handler: handler}}}
	panel := flint.New(panelConfig(), lookup, flint.CRUD(flint.Model(withOptions(def, reviewResourceOptions()))))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "cursor_"))
	execConnectionFixture(t, app.Context(),
		"CREATE TABLE scope_review_records (id INTEGER PRIMARY KEY, target_team TEXT, name TEXT)",
		"INSERT INTO scope_review_records VALUES (1, 'A', 'third'), (2, 'A', 'first'), (3, 'A', 'second')")
	app.Get("/admin/lookup").AssertOK().AssertProp("rows.0.values.name", "second")
}
