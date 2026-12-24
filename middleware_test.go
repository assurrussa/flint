package flint_test

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

type mwContextKey struct{}

func TestModuleAndRouteMiddlewareOrderAndFailClosedAuth(t *testing.T) {
	var trace []string
	var allowed atomic.Bool
	allowed.Store(true)
	var routeAllowed atomic.Bool
	routeAllowed.Store(true)

	cfg := panelConfig()
	cfg.BasePath = "/panel"
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		return flint.Principal{Namespace: "staff", Subject: subject}, subject != "", nil
	}
	cfg.Authorize = func(context.Context, flint.Principal) error {
		if !allowed.Load() {
			return resource.ErrForbidden
		}
		return nil
	}

	mod := flint.Module{
		ID:    "example.mw",
		Pages: []string{"Host/Report"},
		Middleware: []web.Middleware{
			web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				trace = append(trace, "mod.before")
				ctx := context.WithValue(r.Context(), mwContextKey{}, "enriched-by-mod")
				res := next(r.WithContext(ctx))
				res.WithHeader("X-Mod-MW", "1")
				trace = append(trace, "mod.after")
				return res
			}),
		},
		Share: func(r *web.Request, state *flint.PanelState) error {
			if val, ok := r.Context().Value(mwContextKey{}).(string); ok {
				state.Props["mwContext"] = val
			}
			trace = append(trace, "share")
			return nil
		},
		Routes: []flint.Route{
			{
				Method: http.MethodGet,
				Path:   "/report",
				Page:   "Host/Report",
				Authorize: func(*web.Request) error {
					if !routeAllowed.Load() {
						return resource.ErrForbidden
					}
					return nil
				},
				Middleware: []web.Middleware{
					web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
						trace = append(trace, "route.before")
						res := next(r)
						res.WithHeader("X-Route-MW", "1")
						trace = append(trace, "route.after")
						return res
					}),
				},
				Handler: func(r *web.Request) *web.Response {
					trace = append(trace, "handler")
					val, _ := r.Context().Value(mwContextKey{}).(string)
					return inertia.Render("Host/Report", inertia.Props{"handlerCtx": val})
				},
			},
			{
				Method: http.MethodPost,
				Path:   "/report/ping",
				Middleware: []web.Middleware{
					web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
						trace = append(trace, "api.route.before")
						return next(r).WithHeader("X-API-MW", "1")
					}),
				},
				Handler: func(*web.Request) *web.Response {
					trace = append(trace, "api.handler")
					return web.JSON(map[string]any{"ok": true})
				},
			},
		},
	}

	panel := flint.New(cfg, mod)
	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		}),
		Packages: []laravel.Package{panel},
	})

	// 1. Authorized document request: Module.MW -> Route.MW -> Share -> Handler.
	client.WithHeader("X-Test-Subject", "alice").Get("/panel/report").
		AssertOK().
		AssertHeader("X-Mod-MW", "1").
		AssertHeader("X-Route-MW", "1").
		AssertInertia("Host/Report").
		AssertProp("mwContext", "enriched-by-mod").
		AssertProp("handlerCtx", "enriched-by-mod")
	wantTrace := []string{"mod.before", "route.before", "share", "handler", "route.after", "mod.after"}
	if !slices.Equal(trace, wantTrace) {
		t.Fatalf("document trace = %#v, want %#v", trace, wantTrace)
	}

	// 2. Authorized JSON mutation runs Module.MW + Route.MW.
	trace = nil
	client.WithHeader("X-Test-Subject", "alice").
		WithHeader("Accept", "application/json").
		PostJSON("/panel/report/ping", map[string]any{}).
		AssertOK().
		AssertHeader("X-Mod-MW", "1").
		AssertHeader("X-API-MW", "1")
	wantAPITrace := []string{"mod.before", "api.route.before", "api.handler", "mod.after"}
	if !slices.Equal(trace, wantAPITrace) {
		t.Fatalf("api trace = %#v, want %#v", trace, wantAPITrace)
	}

	// 3. Unauthenticated request MUST NOT run middleware.
	trace = nil
	client.WithHeader("Accept", "application/json").Get("/panel/report").AssertStatus(http.StatusUnauthorized)
	if len(trace) != 0 {
		t.Fatalf("unauthenticated request ran middleware: %#v", trace)
	}

	// 4. Panel admission denial MUST NOT run middleware.
	trace = nil
	allowed.Store(false)
	client.WithHeader("X-Test-Subject", "alice").WithHeader("Accept", "application/json").
		Get("/panel/report").AssertStatus(http.StatusForbidden)
	allowed.Store(true)
	if len(trace) != 0 {
		t.Fatalf("panel-denied request ran middleware: %#v", trace)
	}

	// 5. Route.Authorize denial MUST NOT run middleware.
	trace = nil
	routeAllowed.Store(false)
	client.WithHeader("X-Test-Subject", "alice").WithHeader("Accept", "application/json").
		Get("/panel/report").AssertStatus(http.StatusForbidden)
	routeAllowed.Store(true)
	if len(trace) != 0 {
		t.Fatalf("route-denied request ran middleware: %#v", trace)
	}
}

func TestMiddlewareSkippedInRolePreviewAndRejectsNilAtStartup(t *testing.T) {
	var mwCalls atomic.Int64
	who := func(subject string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: subject} }
	owner := who("owner")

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
			Members:    []flint.Principal{owner},
			Superusers: []flint.Principal{owner},
			Roles: []access.Role{
				{ID: "reader", Name: "Reader", Permissions: []string{"reports.view"}},
			},
		}},
	}

	mod := flint.Module{
		ID:    "example.previewmw",
		Pages: []string{"Host/Report"},
		Middleware: []web.Middleware{
			web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				mwCalls.Add(1)
				return next(r)
			}),
		},
		Routes: []flint.Route{
			(flint.Route{
				Method:       http.MethodGet,
				Path:         "/report",
				Page:         "Host/Report",
				Permission:   "reports.view",
				ReadOnlyView: true,
			}).WithNavigation(flint.Navigation{ID: "example.previewmw.report", Title: "Report"}),
		},
	}

	panel := flint.New(cfg, access.Module(accessCfg), flint.RolePreview(), mod)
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

	ownerClient := client.WithHeader("X-Test-Subject", "owner")
	// Direct request executes middleware once.
	ownerClient.Get("/panel/report").AssertOK()
	if mwCalls.Load() != 1 {
		t.Fatalf("direct request mwCalls = %d, want 1", mwCalls.Load())
	}

	// Role preview request MUST NOT execute arbitrary host middleware.
	previewRedirect := ownerClient.WithoutRedirects().Get("/panel/access/preview?role=reader").AssertStatus(http.StatusFound)
	previewBase := previewRedirect.Header.Get("Location")
	ownerClient.Get(previewBase).AssertOK().AssertDontSee("example.previewmw.report")
	ownerClient.Get(previewBase + "/report").AssertNotFound()
	if mwCalls.Load() != 1 {
		t.Fatalf("role preview ran host middleware: mwCalls = %d, want 1", mwCalls.Load())
	}

	t.Run("guarded home", func(t *testing.T) {
		mod.RootPage = "Host/Report"
		mod.Routes = nil
		home := flint.New(cfg, access.Module(accessCfg), flint.RolePreview(), mod)
		app := laraveltest.New(t, laravel.Options{
			Env: config.NewEnv(map[string]string{
				"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			}),
			Packages: []laravel.Package{home},
		})
		if err := home.Access().Start(app.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(home.Access().Stop)
		waitForAccess(t, home)
		viewer := app.WithHeader("X-Test-Subject", "owner")
		viewer.Get("/panel").AssertOK().AssertInertia("Host/Report")
		viewer.Get(previewBase).AssertStatus(http.StatusForbidden).AssertSee("Exit preview").AssertDontSee("Host/Report")
		if mwCalls.Load() != 2 {
			t.Fatal("unmarked home middleware ran during preview")
		}
	})

	// Startup rejects nil middleware on module or route.
	assertStartupError(t, flint.New(panelConfig(), flint.Module{
		ID:         "bad.modmw",
		Middleware: []web.Middleware{nil},
	}), "middleware entry cannot be nil")
	assertStartupError(t, flint.New(panelConfig(), flint.Module{
		ID:         "bad.preview",
		Middleware: []web.Middleware{flint.AllowInPreview(web.MiddlewareFunc(nil))},
	}), "middleware entry cannot be nil")

	assertStartupError(t, flint.New(panelConfig(), flint.Module{
		ID:    "bad.routemw",
		Pages: []string{"Host/Report"},
		Routes: []flint.Route{
			{Method: http.MethodGet, Path: "/report", Page: "Host/Report", Middleware: []web.Middleware{nil}},
		},
	}), "middleware entry cannot be nil")
}
