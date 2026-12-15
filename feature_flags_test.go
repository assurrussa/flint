package flint_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/feature"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type featureUser struct {
	ID   string
	Beta bool
}

func (u featureUser) AuthIdentifier() string  { return u.ID }
func (featureUser) AuthPassword() string      { return "" }
func (featureUser) AuthRememberToken() string { return "" }
func (u *featureUser) FeatureScope() string   { return feature.KeyOf("FeatureUser", u.ID) }

type featureTicket struct {
	ID       int64
	Title    string
	Status   string
	Revision int64
}

var (
	flagGlobalReports = feature.Define("global_reports", func(context.Context, feature.Global) (bool, error) {
		return false, nil
	})
	flagScopedBeta = feature.Define("scoped_beta", func(_ context.Context, user *featureUser) (bool, error) {
		return user != nil && user.Beta, nil
	})
)

func TestFeatureFlagsGateRoutesNavigationWidgetsAndRecordActions(t *testing.T) {
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "features.sqlite")

	betaAction := flint.Action[featureTicket]("escalate", "Escalate").
		Feature("scoped_beta").
		AllowBulk().
		Authorize(func(context.Context, featureTicket) error { return nil }).
		Writes("status").
		Handle(func(context.Context, featureTicket) (map[string]any, error) {
			return map[string]any{"status": "escalated"}, nil
		})

	unregisteredAction := flint.Action[featureTicket]("ghost", "Ghost").
		Feature("unregistered_flag").
		Authorize(func(context.Context, featureTicket) error { return nil }).
		Writes("status").
		Handle(func(context.Context, featureTicket) (map[string]any, error) {
			return map[string]any{"status": "ghost"}, nil
		})

	ticketReg := flint.Model(flint.Resource[featureTicket]{
		Key:         "tickets",
		Title:       "Tickets",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			fields.Text("status", "Status", fields.Editable()),
		},
	}, flint.ModelOptions[featureTicket]{
		Scope:         func(_ context.Context, q *model.Builder[featureTicket]) *model.Builder[featureTicket] { return q },
		Authorize:     func(context.Context, resource.Operation, *featureTicket) error { return nil },
		RecordActions: []flint.RecordAction[featureTicket]{betaAction, unregisteredAction},
	})

	mod := flint.Module{
		ID: "example.features",
		Routes: []flint.Route{
			flint.Route{
				Method:  http.MethodGet,
				Path:    "/reports",
				Feature: "global_reports",
				Handler: func(*web.Request) *web.Response { return web.JSON(map[string]bool{"reports": true}) },
			}.WithNavigation(flint.Navigation{ID: "example.reports", Title: "Reports"}),
			flint.Route{
				Method:  http.MethodGet,
				Path:    "/beta",
				Feature: "scoped_beta",
				Handler: func(*web.Request) *web.Response { return web.JSON(map[string]bool{"beta": true}) },
			}.WithNavigation(flint.Navigation{ID: "example.beta", Title: "Beta"}),
			flint.Route{
				Method:  http.MethodGet,
				Path:    "/ghost-route",
				Feature: "unregistered_flag",
				Handler: func(*web.Request) *web.Response { return web.JSON(map[string]bool{"ghost": true}) },
			}.WithNavigation(flint.Navigation{ID: "example.ghost", Title: "Ghost"}),
		},
		Widgets: []flint.DashboardWidget{
			dashboard.Metric("global-kpi", "Global KPI").Span(4).Feature("global_reports").
				Value(func(*web.Request) (string, error) { return "100", nil }),
			dashboard.Metric("beta-kpi", "Beta KPI").Span(4).Feature("scoped_beta").
				Value(func(*web.Request) (string, error) { return "42", nil }),
			dashboard.Metric("ghost-kpi", "Ghost KPI").Span(4).Feature("unregistered_flag").
				Value(func(*web.Request) (string, error) { return "0", nil }),
		},
	}

	cfg := panelConfig()
	cfg.Authorize = func(context.Context, flint.Principal) error { return nil }
	cfg.FeatureScope = flint.FeatureScopeFor(auth.User[featureUser])
	panel := flint.New(cfg, flint.Dashboard(), flint.Sidebar(), flint.CRUD(ticketReg), mod)

	client := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
		Features: []feature.Definition{flagGlobalReports, flagScopedBeta},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":  dsn,
		"FEATURE_STORE": "memory",
	}))

	if err := schema.Create(client.Context(), "feature_tickets", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.String("status")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	row := featureTicket{Title: "Bug", Status: "open", Revision: 1}
	if err := model.Create(client.Context(), &row); err != nil {
		t.Fatal(err)
	}

	regular := featureUser{ID: "1", Beta: false}
	beta := featureUser{ID: "2", Beta: true}

	// Regular user: global=false, scoped=false, unregistered=false -> all gated items hidden & 404.
	regHome := client.ActingAs(&regular).Get("/admin").AssertOK().AssertInertia("Flint/Dashboard")
	if hasNavID(regHome.Prop[[]flint.NavigationItem]("navigation"), "example.reports") ||
		hasNavID(regHome.Prop[[]flint.NavigationItem]("navigation"), "example.beta") ||
		hasNavID(regHome.Prop[[]flint.NavigationItem]("navigation"), "example.ghost") {
		t.Fatalf("inactive feature nav items leaked to regular user: %+v", regHome.Prop[[]flint.NavigationItem]("navigation"))
	}
	if widgets := regHome.Prop[[]map[string]any]("dashboardWidgets"); len(widgets) != 0 {
		t.Fatalf("inactive feature widgets leaked to regular user: %+v", widgets)
	}
	client.ActingAs(&regular).GetJSON("/admin/reports").AssertStatus(http.StatusNotFound)
	client.ActingAs(&regular).GetJSON("/admin/beta").AssertStatus(http.StatusNotFound)
	client.ActingAs(&regular).GetJSON("/admin/ghost-route").AssertStatus(http.StatusNotFound)
	client.ActingAs(&regular).PostJSON("/admin/tickets/1/actions/escalate", map[string]any{"revision": "1"}).
		AssertStatus(http.StatusNotFound)
	client.ActingAs(&regular).PostJSON("/admin/tickets/actions/escalate", map[string]any{
		"confirmed": true,
		"records":   []map[string]string{{"id": "1", "revision": "1"}},
	}).AssertStatus(http.StatusNotFound)

	// Beta user: scoped_beta is true for beta user, global_reports still false, unregistered still false.
	betaHome := client.ActingAs(&beta).Get("/admin").AssertOK().AssertInertia("Flint/Dashboard")
	betaNav := betaHome.Prop[[]flint.NavigationItem]("navigation")
	if !hasNavID(betaNav, "example.beta") || hasNavID(betaNav, "example.reports") || hasNavID(betaNav, "example.ghost") {
		t.Fatalf("unexpected beta navigation: %+v", betaNav)
	}
	betaWidgets := betaHome.Prop[[]map[string]any]("dashboardWidgets")
	if len(betaWidgets) != 1 || betaWidgets[0]["key"] != "beta-kpi" {
		t.Fatalf("unexpected beta widgets: %+v", betaWidgets)
	}
	client.ActingAs(&beta).GetJSON("/admin/beta").AssertOK().AssertJSONPath("beta", true)
	client.ActingAs(&beta).GetJSON("/admin/reports").AssertStatus(http.StatusNotFound)
	client.ActingAs(&beta).PostJSON("/admin/tickets/1/actions/escalate", map[string]any{"revision": "1"}).AssertOK()
	client.ActingAs(&beta).PostJSON("/admin/tickets/1/actions/ghost", map[string]any{"revision": "2"}).
		AssertStatus(http.StatusNotFound)

	// Activate global flag -> now visible & accessible for regular user too.
	feature.Fake(client.Context(), flagGlobalReports, true)
	client.ActingAs(&regular).GetJSON("/admin/reports").AssertOK().AssertJSONPath("reports", true)
	afterHome := client.ActingAs(&regular).Get("/admin").AssertOK().AssertInertia("Flint/Dashboard")
	if !hasNavID(afterHome.Prop[[]flint.NavigationItem]("navigation"), "example.reports") {
		t.Fatal("expected example.reports in navigation after global flag activation")
	}
	afterWidgets := afterHome.Prop[[]map[string]any]("dashboardWidgets")
	if len(afterWidgets) != 1 || afterWidgets[0]["key"] != "global-kpi" {
		t.Fatalf("expected global-kpi after activation, got %+v", afterWidgets)
	}
}

func hasNavID(items []flint.NavigationItem, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}
