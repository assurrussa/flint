package flint_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/form"
)

func TestGridFiltersDateCheckboxAndMultiSelect(t *testing.T) {
	t.Parallel()
	base := flint.Grid{
		Columns: []flint.GridColumn{{Key: "name", Label: "Name"}},
		Filters: []form.Field{
			form.Date("since", "Since"),
			form.Checkbox("active", "Active"),
			form.MultiSelect("tags", "Tags", form.Choice{Value: "go", Label: "Go"}, form.Choice{Value: "vue", Label: "Vue"}),
		},
	}

	runQuery := func(filters map[string]string) error {
		params := url.Values{}
		for k, v := range filters {
			params.Set("filter."+k, v)
		}
		g := base
		req := web.NewRequest(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/items?"+params.Encode(), nil))
		return g.ReadQuery(req, "/items")
	}

	for _, filters := range []map[string]string{
		{"since": "2026-06-15", "active": "true", "tags": "go,vue"},
		{"since": "", "active": "false", "tags": "go"},
		{"since": "", "active": "", "tags": ""},
	} {
		if err := runQuery(filters); err != nil {
			t.Errorf("expected valid filters %+v, got %v", filters, err)
		}
	}

	for _, filters := range []map[string]string{
		{"since": "2026-13-01"},
		{"since": "not-a-date"},
		{"since": "2026-6-1"},
		{"active": "yes"},
		{"tags": "unknown"},
	} {
		if err := runQuery(filters); err == nil {
			t.Errorf("expected invalid filters %+v to be rejected", filters)
		}
	}
}
