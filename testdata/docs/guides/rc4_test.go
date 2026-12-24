package guides_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/testdata/docs/guides"
)

func TestRC4GuideExamples(t *testing.T) {
	t.Parallel()

	panel := flint.New(flint.Config{
		Client:    flint.React,
		Authorize: admitAll,
	}, flint.Shell(
		flint.CRUD(
			guides.RC4OrderResource(guides.RC4OrderPolicy()),
			guides.RC4OperationsResource(),
		),
		flint.DashboardWidgets(guides.RC4DashboardWidgets()...),
	)...)
	app := newTestApp(t, panel, "rc4.sqlite")
	if err := flint.DashboardWidgets(guides.RC4DashboardWidgets()...).Validate(); err != nil {
		t.Fatalf("RC4 dashboard widgets validation failed: %v", err)
	}
	_ = app

	grid := guides.RC4FilterGrid()
	req := web.NewRequest(httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/admin/report?filter.issued_on=2026-06-15&filter.locked=true&filter.status=draft,paid",
		nil,
	))
	if err := grid.ReadQuery(req, "/report"); err != nil {
		t.Fatalf("RC4 filter grid ReadQuery failed: %v", err)
	}
	if grid.Query.Filters["issued_on"] != "2026-06-15" ||
		grid.Query.Filters["locked"] != "true" ||
		grid.Query.Filters["status"] != "draft,paid" {
		t.Fatalf("unexpected parsed grid filters: %+v", grid.Query.Filters)
	}
}
