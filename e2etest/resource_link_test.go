package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

func TestResourceLink(t *testing.T) {
	t.Parallel()
	const team crud.Key[string] = "team"
	const city crud.Key[int64] = "city"
	const active crud.Key[bool] = "active"
	base := flint.ResourceLink("entries")
	paged := base.PerPage(10).Page(2)
	order := resource.Sort{Key: "name", Direction: resource.Descending}
	actor := flint.Principal{Namespace: "staff", Subject: "42"}
	for _, ctx := range []context.Context{t.Context(), flint.WithPrincipal(t.Context(), actor)} {
		assertResourceURL(t, ctx, base, "", resource.ErrForbidden)
	}
	def := reviewResourceDefinition("entries")
	def.Fields[0].Sortable = true
	def.Pagination = datagrid.Pagination{Sizes: []int{10, 20}}
	options := reviewResourceOptions()
	options.Filters = []crud.Option[scopeReviewRow]{crud.WithFilters(
		crud.Exact[scopeReviewRow]("team"),
		crud.ScopeValue(city, "City", func(int64) func(*model.Builder[scopeReviewRow]) *model.Builder[scopeReviewRow] {
			t.Error("URL construction applied a model scope")
			return nil
		}),
		crud.ScopeToggle(active, "Active", func(q *model.Builder[scopeReviewRow]) *model.Builder[scopeReviewRow] { return q }),
	)}
	var accessErr error
	calls := 0
	options.Authorize = func(_ context.Context, op resource.Operation, _ *scopeReviewRow) error {
		if op == resource.List {
			calls++
		}
		return accessErr
	}
	cursorDef := reviewResourceDefinition("stream")
	cursorDef.Pagination = datagrid.Pagination{Strategy: datagrid.Cursor}
	cursor := pagination.Cursor{Values: map[string]any{"scope_review_records.id": int64(42)}}.String()
	handler := func(r *web.Request) *web.Response {
		before := calls
		if accessErr != nil {
			assertResourceURL(t, r, base, "", accessErr)
			return web.JSON(true)
		}
		for i := range 100 {
			assertResourceURL(t, r, paged.Filters(city.Set(int64(i))), "/office/entries?filter.city="+strconv.Itoa(i)+"&perPage=10", nil)
		}
		if calls-before != 1 {
			t.Errorf("checked one destination %d times", calls-before)
		}
		assertResourceURL(t, r, paged, "/office/entries?page=2&perPage=10", nil)
		assertResourceURL(t, r, paged.Sort(order), "/office/entries?perPage=10&sort=-name", nil)
		assertResourceURL(t, r, paged.PerPage(20), "/office/entries?perPage=20", nil)
		assertResourceURL(t, r, base, "/office/entries", nil)
		assertResourceURL(t, r, base.Filters(active.Set(false), city.Set(0), team.Set("Юг & +#")),
			"/office/entries?filter.active=false&filter.city=0&filter.team="+url.QueryEscape("Юг & +#"), nil)
		assertResourceURL(t, r, flint.ResourceLink("stream").Cursor(cursor), "/office/stream?cursor="+url.QueryEscape(cursor), nil)
		assertResourceURL(t, r, flint.ResourceLink("disabled"), "", resource.ErrNotFound)
		for _, link := range []flint.ResourceListLink{
			{},
			flint.ResourceLink(""), base.Page(0), base.PerPage(3), base.Cursor(cursor),
			flint.ResourceLink("stream").Cursor("!"), flint.ResourceLink("stream").Page(2).Cursor(cursor),
			base.Sort(resource.Sort{Key: "team", Direction: resource.Ascending}), base.Filters(crud.Argument{}),
			base.Filters(city.Set(0)).Filters(city.Set(1)), base.Filters(crud.Key[string]("city").Set("1")),
			base.Filters(crud.Key[string]("other").Set("")), base.Filters(crud.Key[string]("active").Set("true")),
		} {
			assertResourceURL(t, r, link, "", resource.ErrInvalidQuery)
		}
		return web.JSON(true)
	}
	lookup := flint.Module{ID: "test.lookup", Routes: []flint.Route{{Method: http.MethodGet, Path: "/lookup", Handler: handler}}}
	cfg := panelConfig()
	cfg.BasePath = "/office"
	panel := flint.New(cfg, lookup, flint.CRUD(
		flint.Model(withOptions(def, options)),
		flint.Model(withOptions(cursorDef, reviewResourceOptions())),
	))
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	client.GetJSON("/office/lookup").AssertOK()
	accessErr = resource.ErrForbidden
	client.GetJSON("/office/lookup").AssertOK()
	accessErr = errors.New("policy unavailable")
	client.GetJSON("/office/lookup").AssertOK()
}

func assertResourceURL(t *testing.T, ctx context.Context, link flint.ResourceListLink, want string, wantErr error) {
	t.Helper()
	if got, err := link.URL(ctx); got != want || !errors.Is(err, wantErr) {
		t.Errorf("URL(%s) = %q, %v, want %q, %v", link.ResourceKey(), got, err, want, wantErr)
	}
}
