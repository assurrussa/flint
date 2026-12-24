package flint_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/dashboard"
)

func TestDecentralizedModuleContributions(t *testing.T) {
	var badgeCalls, widgetCalls, searchCalls atomic.Int64

	alpha := flint.Module{
		ID:    "ext.alpha",
		Pages: []string{"Host/Report"},
		Routes: []flint.Route{
			(flint.Route{
				Method: http.MethodGet, Path: "/alpha", Page: "Host/Report",
			}).WithNavigation(flint.Navigation{ID: "ext.alpha.nav", Title: "Alpha"}),
		},
		Permissions: []string{"alpha.export"},
		Widgets: []dashboard.Widget{
			dashboard.Metric("alpha-count", "Alpha count").Span(4).Value(func(*web.Request) (string, error) {
				widgetCalls.Add(1)
				return "42", nil
			}),
		},
		NavigationBadges: func(_ *web.Request, id string) (flint.NavigationBadge, bool) {
			badgeCalls.Add(1)
			if id == "ext.alpha.nav" {
				return flint.NavigationBadge{Count: 3, Tone: "primary"}, true
			}
			return flint.NavigationBadge{}, false
		},
		SearchProviders: []flint.SearchProvider{
			func(_ *web.Request, query string) ([]flint.SearchItem, error) {
				searchCalls.Add(1)
				return []flint.SearchItem{
					{
						ID:     "alpha:1",
						Title:  "Alpha Invoice " + query,
						Titles: map[string]string{"ru": "Счёт Альфа " + query},
						URL:    "/admin/alpha?q=" + query,
						Group:  "Invoices",
						Groups: map[string]string{"ru": "Счета"},
					},
					// Unsafe URLs must be stripped silently.
					{ID: "bad:js", Title: "XSS", URL: "javascript:alert(1)", Group: "Bad"},
					{ID: "bad:proto", Title: "External", URL: "//evil.test/x", Group: "Bad"},
				}, nil
			},
		},
	}

	beta := flint.Module{
		ID:       "ext.beta",
		Requires: []string{"ext.alpha"},
		Pages:    []string{"Host/Private"},
		Routes: []flint.Route{
			(flint.Route{
				Method: http.MethodGet, Path: "/beta", Page: "Host/Private",
			}).WithNavigation(flint.Navigation{ID: "ext.beta.nav", Title: "Beta"}),
		},
		Permissions: []string{"beta.audit"},
		Widgets: []dashboard.Widget{
			dashboard.Metric("beta-count", "Beta count").Span(4).Value(func(*web.Request) (string, error) {
				widgetCalls.Add(1)
				return "7", nil
			}),
		},
		NavigationBadges: func(_ *web.Request, id string) (flint.NavigationBadge, bool) {
			if id == "ext.beta.nav" {
				return flint.NavigationBadge{Text: "NEW", Tone: "success"}, true
			}
			return flint.NavigationBadge{}, false
		},
		SearchProviders: []flint.SearchProvider{
			func(_ *web.Request, _ string) ([]flint.SearchItem, error) {
				return []flint.SearchItem{
					{Title: "Beta Audit", URL: "/admin/beta", Group: "Audit"},
				}, nil
			},
		},
	}

	// Combine with existing flint.DashboardWidgets helper to verify full coexistence.
	extraWidgets := flint.DashboardWidgets(
		dashboard.Metric("helper-count", "Helper count").Span(4).Value(func(*web.Request) (string, error) {
			return "99", nil
		}),
	)

	// Panel WITHOUT Access still boots cleanly with Module.Permissions!
	panel := flint.New(panelConfig(), flint.Dashboard(), flint.Search(), alpha, beta, extraWidgets)
	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		}),
		Packages: []laravel.Package{panel},
	})

	// Home page receives widgets from alpha, beta, AND DashboardWidgets helper, plus badges and /search/items URL.
	home := client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertSee(`"key":"alpha-count"`).
		AssertSee(`"key":"beta-count"`).
		AssertSee(`"key":"helper-count"`).
		AssertProp("recordNavigation.url", "/admin/search/items")
	badges := home.Prop[map[string]any]("navigationBadges")
	if badges["ext.alpha.nav"] == nil || badges["ext.beta.nav"] == nil {
		t.Fatalf("navigationBadges = %#v, want both ext.alpha.nav and ext.beta.nav", badges)
	}
	if widgetCalls.Load() != 2 || badgeCalls.Load() == 0 {
		t.Fatalf("expected widget and badge calls, got widgets=%d badges=%d", widgetCalls.Load(), badgeCalls.Load())
	}

	// Server-side search merges providers and drops unsafe URLs.
	res := client.WithHeader("Accept", "application/json").Get("/admin/search/items?q=404").AssertOK()
	var payload struct {
		Items []flint.SearchItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("decode search response: %v", err)
	}
	if len(payload.Items) != 2 {
		t.Fatalf("search items = %#v, want 2 safe items", payload.Items)
	}
	if payload.Items[0].Title != "Alpha Invoice 404" || payload.Items[1].Title != "Beta Audit" {
		t.Fatalf("unexpected search items: %#v", payload.Items)
	}
	if searchCalls.Load() != 1 {
		t.Fatalf("searchCalls = %d, want 1", searchCalls.Load())
	}
}

func TestModulePermissionsRCUAndWidgetPermissionAndRolePreviewIsolation(t *testing.T) {
	who := func(subject string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: subject} }
	owner, viewer := who("owner"), who("viewer")

	cfg := panelConfig()
	cfg.BasePath = "/panel"
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		return who(subject), subject != "", nil
	}
	accessCfg := access.Config{
		Headless:        true,
		RefreshInterval: time.Hour,
		Source: &accessFixtureSource{snapshot: access.Snapshot{
			Generation: 1,
			Members:    []flint.Principal{owner, viewer},
			Superusers: []flint.Principal{owner},
			Roles: []access.Role{
				{ID: "viewer", Name: "Viewer", Permissions: []string{"billing.view"}},
			},
			Assignments: []access.Assignment{
				{Principal: viewer, RoleID: "viewer"},
			},
		}},
	}

	var providerCalls atomic.Int64
	billing := flint.Module{
		ID:          "ext.billing",
		Pages:       []string{"Host/Report"},
		Permissions: []string{"billing.view", "billing.refund"},
		HeaderLinks: []flint.HeaderLink{{
			ID: "billing", Destination: "ext.billing.nav", Label: "Billing shortcut",
			Count: func(*web.Request) (int, error) {
				providerCalls.Add(1)
				return 3, nil
			},
		}},
		Widgets: []dashboard.Widget{
			{
				Key:        "billing-public",
				Title:      "Billing View",
				Kind:       dashboard.MetricWidget,
				Span:       6,
				Permission: "billing.view",
				Load: func(*web.Request) (dashboard.WidgetData, error) {
					providerCalls.Add(1)
					return dashboard.WidgetData{Value: "100"}, nil
				},
			},
			{
				Key:        "billing-secret",
				Title:      "Refunds",
				Kind:       dashboard.MetricWidget,
				Span:       6,
				Permission: "billing.refund",
				Load: func(*web.Request) (dashboard.WidgetData, error) {
					providerCalls.Add(1)
					return dashboard.WidgetData{Value: "secret"}, nil
				},
			},
		},
		NavigationBadges: func(*web.Request, string) (flint.NavigationBadge, bool) {
			providerCalls.Add(1)
			return flint.NavigationBadge{Count: 5}, true
		},
		Routes: []flint.Route{
			(flint.Route{
				Method:       http.MethodGet,
				Path:         "/billing",
				Page:         "Host/Report",
				Permission:   "billing.view",
				ReadOnlyView: true,
				Handler: func(r *web.Request) *web.Response {
					canView := flint.CheckPermission(r.Context(), "billing.view") == nil
					canRefund := flint.CheckPermission(r.Context(), "billing.refund") == nil
					unregistered := errors.Is(flint.CheckPermission(r.Context(), "unknown.perm"), flint.ErrOperationUnavailable)
					return web.JSON(map[string]any{
						"canView":      canView,
						"canRefund":    canRefund,
						"unregistered": unregistered,
					})
				},
			}).WithNavigation(flint.Navigation{ID: "ext.billing.nav", Title: "Billing"}),
		},
	}

	panel := flint.New(cfg, flint.Dashboard(), flint.Search(), access.Module(accessCfg), flint.RolePreview(), billing)
	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		}),
		Packages: []laravel.Package{panel},
	})
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatalf("StartAccess failed: %v", err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	// Permissions declared by module and widget are auto-registered in the panel catalog.
	perms := panel.Access().Permissions()
	if !slices.Contains(perms, "billing.view") || !slices.Contains(perms, "billing.refund") {
		t.Fatalf("AccessPermissions = %#v, want billing.view and billing.refund", perms)
	}

	// Viewer sees billing-public widget, NOT billing-secret widget.
	viewerClient := client.WithHeader("X-Test-Subject", "viewer")
	viewerClient.Get("/panel").AssertOK().
		AssertProp("headerLinks.0.url", "/panel/billing").
		AssertProp("headerLinks.0.count", 3).
		AssertSee(`"key":"billing-public"`).
		AssertDontSee(`"key":"billing-secret"`)

	// CheckPermission uses request-bound RCU decision accurately.
	res := viewerClient.WithHeader("Accept", "application/json").Get("/panel/billing").AssertOK()
	var body map[string]bool
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatalf("decode check response: %v", err)
	}
	if !body["canView"] || body["canRefund"] || !body["unregistered"] {
		t.Fatalf("CheckPermission for viewer = %#v, want canView=true canRefund=false unregistered=true", body)
	}

	// Owner in RolePreview for "viewer": CheckPermission narrows to viewer, and host widget/badge providers do NOT run!
	ownerClient := client.WithHeader("X-Test-Subject", "owner")
	previewRedirect := ownerClient.WithoutRedirects().Get("/panel/access/preview?role=viewer").AssertStatus(http.StatusFound)
	previewBase := previewRedirect.Header.Get("Location")

	beforePreview := providerCalls.Load()
	ownerClient.Get(previewBase).AssertOK().
		AssertDontSee("Billing shortcut").
		AssertDontSee(`"key":"billing-public"`).
		AssertDontSee(`"navigationBadges"`)
	if providerCalls.Load() != beforePreview {
		t.Fatalf("RolePreview executed host widget/badge providers: before=%d after=%d", beforePreview, providerCalls.Load())
	}

	// CheckPermission inside RolePreview reflects the narrowed role (owner does NOT have billing.refund in viewer preview).
	previewRes := ownerClient.WithHeader("Accept", "application/json").Get(previewBase + "/billing").AssertOK()
	if err := json.Unmarshal([]byte(previewRes.Body), &body); err != nil {
		t.Fatalf("decode preview check response: %v", err)
	}
	if !body["canView"] || body["canRefund"] {
		t.Fatalf("CheckPermission in RolePreview = %#v, want canView=true canRefund=false", body)
	}
}

func TestModuleContributionsStartupValidation(t *testing.T) {
	// Duplicate widget key across two separate modules fails startup.
	w := dashboard.Metric("dup-key", "Dup").Span(4).Value(func(*web.Request) (string, error) { return "1", nil })
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Dashboard(),
		flint.Module{ID: "ext.one", Widgets: []dashboard.Widget{w}},
		flint.Module{ID: "ext.two", Widgets: []dashboard.Widget{w}},
	), `duplicate dashboard widget key "dup-key"`)

	// Module.Widgets without flint.Dashboard() fails startup.
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Module{ID: "ext.nodash", Widgets: []dashboard.Widget{w}},
	), "require flint.dashboard")

	// Invalid permission format fails startup even without Access.
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Module{ID: "ext.badperm", Permissions: []string{"NOT VALID!!"}},
	), "invalid permission")

	// Widget.Permission without AccessConfig fails closed at startup.
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Dashboard(),
		flint.Module{
			ID: "ext.widgetperm",
			Widgets: []dashboard.Widget{
				{
					Key: "gated", Title: "Gated", Kind: dashboard.MetricWidget, Span: 4, Permission: "billing.view",
					Load: func(*web.Request) (dashboard.WidgetData, error) { return dashboard.WidgetData{Value: "1"}, nil },
				},
			},
		},
	), `widget permission "billing.view" requires AccessConfig`)

	// Nil SearchProvider fails startup.
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Search(),
		flint.Module{ID: "ext.nilsearch", SearchProviders: []flint.SearchProvider{nil}},
	), "search provider cannot be nil")
}
