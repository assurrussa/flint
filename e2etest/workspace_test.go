package e2etest_test

import (
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestWorkspaceRejectsUnreachableGridOwners(t *testing.T) {
	reports := flint.Page(flint.PageOptions{ID: "reports", Path: "/reports", Component: "Host/Report", Title: "Reports"})
	hidden := flint.Page(flint.PageOptions{ID: "hidden", Path: "/hidden", Component: "Host/Private", Title: "Details", Hidden: true})
	crud := flint.CRUD(navigationResource("products", resource.Navigation{}, nil))
	for _, tc := range []struct{ key, owner string }{
		{"stock", flint.HomeDestination},
		{"stock", hidden.ID},
		{"stock", "unregistered"},
		{"stock", flint.ResourceDestination("products")},
		{"products", reports.ID},
		{"flint.access.administrators", reports.ID},
	} {
		t.Run(tc.key+"-"+tc.owner, func(t *testing.T) {
			workspace := flint.Workspace(flint.WorkspaceOptions{Grids: map[string]string{tc.key: tc.owner}})
			assertStartupError(t, flint.New(panelConfig(), reports, hidden, crud, workspace), "invalid workspace grid")
		})
	}
}

func TestWorkspaceStandaloneGridsShareAuthorizedPage(t *testing.T) {
	t.Parallel()
	allowed := true
	checks := 0
	reports := flint.Page(flint.PageOptions{
		ID: "reports", Path: "/reports", Component: "Host/Report", Title: "Reports",
		Authorize: func(*web.Request) error {
			checks++
			if !allowed {
				return resource.ErrForbidden
			}
			return nil
		},
	})
	grids := map[string]string{"stock": reports.ID, "sales": reports.ID}
	workspace := flint.Workspace(flint.WorkspaceOptions{Grids: grids})
	delete(grids, "stock")
	share := workspace.Share
	workspace.Share = func(r *web.Request, state *flint.PanelState) error {
		before := checks
		err := share(r, state)
		if checks != before {
			t.Errorf("workspace repeated the visible page policy %d times", checks-before)
		}
		return err
	}
	cfg := panelConfig()
	cfg.BasePath = "/office"
	panel := flint.New(cfg, reports, workspace)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "grids_"))
	client.Command("migrate --force").AssertSuccessful()
	const endpoint = "/office/settings/workspace"
	body := map[string]any{"revision": "0", "value": map[string]any{"layout": map[string]string{"density": "compact"}}}
	for _, key := range []string{"grid:stock", "grid:sales"} {
		body["key"] = key
		client.PostJSON(endpoint, body).AssertOK()
	}
	client.Get("/office/reports").AssertOK().
		AssertProp("workspace.entries.grid:stock.revision", "1").
		AssertProp("workspace.entries.grid:sales.revision", "1")
	client.Get("/office").AssertOK().AssertPropMissing("workspace.entries.grid:stock")
	allowed = false
	body["revision"] = "1"
	client.PostJSON(endpoint, body).AssertStatus(http.StatusForbidden)
	client.Get("/office/reports").AssertStatus(http.StatusForbidden)
	allowed = true
	client.Get("/office/reports").AssertOK().AssertProp("workspace.entries.grid:sales.revision", "1")
}
