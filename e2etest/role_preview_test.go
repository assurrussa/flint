package e2etest_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

func TestRolePreviewRequiresGlobalGrantWithoutCatalogueManagement(t *testing.T) {
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			cfg := panelConfig()
			cfg.Client, cfg.ClientFS, cfg.BasePath = frontend, nil, "/panel"
			who := func(subject string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: subject} }
			owner, auditor, scoped, basic := who("owner"), who("auditor"), who("scoped"), who("basic")
			cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
				subject := r.Header.Get("X-Test-Subject")
				return who(subject), subject != "", nil
			}
			var denyPreview atomic.Bool
			accessCfg := flint.AccessConfig{
				RefreshInterval: time.Hour,
				Permissions:     []string{"reports.view", "reports.delegated", "reports.export"},
				Policies: &flint.AccessPolicies{
					ByPermission: map[string]flint.BusinessAccessPolicy{
						flint.AccessPreview: func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
							if denyPreview.Load() {
								return flint.AccessDecision{Mode: flint.AccessDeny}, nil
							}
							return flint.AccessDecision{Mode: flint.AccessAll}, nil
						},
						"reports.delegated": func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
							t.Error("preview must not run this host policy")
							return flint.AccessDecision{}, nil
						},
					},
				},
				Source: &accessFixtureSource{snapshot: flint.AccessSnapshot{
					Generation: 2, Members: []flint.Principal{owner, auditor, scoped, basic},
					Superusers: []flint.Principal{owner},
					Roles: []flint.AccessRole{
						{ID: "auditor", Name: "Auditor", Permissions: []string{flint.AccessPreview, "reports.view"}},
						{ID: "report-reader", Name: "Report reader", Permissions: []string{"reports.view", "reports.delegated", "retired.view"}},
					},
					Assignments: []flint.AccessAssignment{
						{Principal: auditor, RoleID: "auditor"},
						{Principal: scoped, RoleID: "auditor", Scope: flint.ScopeRef{Kind: "project", ID: "42"}},
					},
				}},
			}
			var diagnoses atomic.Int64
			cfg.DiagnoseError = func(*web.Request, flint.Failure) (flint.Diagnostic, error) {
				diagnoses.Add(1)
				return flint.Diagnostic{Code: "host", Reason: "owner-only detail"}, nil
			}
			var reads, saves atomic.Int64
			var panel *flint.Panel
			reports := flint.Module{
				ID: "example.reports", Pages: []string{"Flint/Dashboard"},
				Navigation: []flint.Navigation{
					{ID: "example.reports", Path: "/reports", Title: "Reports"},
					{ID: "example.privileged", Path: "/live-only", Title: "Live only"},
				},
				Routes: []flint.Route{
					flint.Route{
						Method: http.MethodGet, Path: "/reports", Page: "Flint/Dashboard", Destination: "example.reports",
						ReadOnlyView: true, Permission: "reports.view", Handler: func(r *web.Request) *web.Response {
							reads.Add(1)
							if r.Route().Name != "reports.index" {
								t.Errorf("expected the original route name, got %q", r.Route().Name)
							}
							if _, err := panel.Access().Read(r.Context()); !errors.Is(err, resource.ErrForbidden) {
								t.Errorf("host callback bypassed the preview catalogue restriction: %v", err)
							}
							who, _ := flint.PrincipalFrom(r.Context())
							canExport := panel.Access().Check(r.Context(), "reports.export") == nil
							return inertia.Render("Flint/Dashboard", inertia.Props{
								"result": "real report", "viewer": who.Subject, "canExport": canExport,
								"saveUrl":   flint.PanelMutationURL(r, "/reports"),
								"reportUrl": flint.To(r, "reports.index").URL(),
								"writeUrl":  flint.To(r, "reports.store").URL(),
							})
						},
					}.Name("reports.index"),
					{
						Method: http.MethodGet, Path: "/missing-report", ReadOnlyView: true, Permission: "reports.view",
						Authorize: func(*web.Request) error { return resource.ErrNotFound },
						Handler:   func(*web.Request) *web.Response { return web.NoContent() },
					},
					{
						Method: http.MethodGet, Path: "/failing-report", ReadOnlyView: true, Permission: "reports.view",
						Handler: func(*web.Request) *web.Response { return web.Fail(errors.New("fixture failure")) },
					},
					flint.Post("/reports", func(*web.Request) *web.Response {
						saves.Add(1)
						return web.NoContent()
					}).Name("reports.store"),
					{Method: http.MethodGet, Path: "/live-only", Page: "Flint/Dashboard", Destination: "example.privileged"},
				},
				Share: func(r *web.Request, state *flint.PanelState) error {
					state.Props["saveUrl"] = flint.PanelMutationURL(r, "/reports")
					state.Props["privateHostFixture"] = "never in preview"
					return nil
				},
			}
			panel = flint.New(cfg, flint.Access(accessCfg), flint.RolePreview(),
				flint.NotificationCenter(), reports, previewGuardedRoutes())
			opts := appearanceAppOptions(t, panel, "preview_")
			opts.Routes.Web = func(router *routing.Router, _ *config.Config) {
				router.Get("/panel/{remaining...}", func(*web.Request) *web.Response { return web.Text("host catch-all") })
			}
			client := laraveltest.New(t, opts)
			client.Command("migrate --force").AssertSuccessful()
			if err := panel.Access().Start(client.Context()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(panel.Access().Stop)
			waitForAccess(t, panel)
			source, ok := accessCfg.Source.(*accessFixtureSource)
			if !ok {
				t.Fatal("missing counted access fixture")
			}
			publishedLoads := source.loads.Load()
			const path = "/panel/access/preview"
			client.WithHeader("X-Test-Subject", "owner").GetJSON(path).AssertOK().AssertJSONPath("roles.1.id", "report-reader")
			as := "report-reader"
			viewer := client.WithHeader("X-Test-Subject", "auditor")
			encode := base64.RawURLEncoding.EncodeToString
			root := path + "/view/" + as + "/" + encode([]byte("/panel/reports"))
			checkPreviewGuards(viewer, root)
			viewer.GetJSON(path+"?role="+as).AssertOK().AssertJSONPath("role.id", as)
			viewer.Get(path + "?role=" + as + "&return_to=%2Fpanel%2Freports").AssertRedirect(root)
			viewer.Get("/panel").AssertOK().AssertSee("notificationCenter").AssertSee(`"saveUrl":"/panel/reports"`)
			viewer.GetJSON("/panel/missing-report").AssertStatus(http.StatusNotFound)
			viewer.GetJSON(root + "/missing-report").AssertStatus(http.StatusNotFound)
			viewer.GetJSON(root + "/notifications/items").AssertStatus(http.StatusNotFound)
			viewer.PostJSON(root+"/notifications/read-all", nil).AssertStatus(http.StatusForbidden)
			viewer.Get(root + "/reports").AssertOK().AssertDontSee("notificationCenter").
				AssertSee(`"reportUrl":"` + root + `/reports"`).AssertSee(`"writeUrl":""`).
				AssertSee(`"saveUrl":""`).AssertSee("real report").AssertSee(`"viewer":"auditor"`).
				AssertSee("Role preview: Report reader").AssertSee(`"canExport":false`).AssertDontSee("never in preview")
			client.WithHeader("X-Test-Subject", "owner").Get(root + "/reports").AssertOK()
			viewer.Get(root + "/access").AssertStatus(http.StatusForbidden)
			viewer.Get(root + "/live-only").AssertStatus(http.StatusNotFound).AssertDontSee("host catch-all")
			viewer.Get(root + "/failing-report").AssertStatus(http.StatusInternalServerError).
				AssertSee("Exit preview").AssertDontSee("owner-only detail")
			if diagnoses.Load() != 0 {
				t.Fatal("preview called the live diagnostic policy")
			}
			viewer.PostJSON(root+"/reports", nil).AssertStatus(http.StatusForbidden)
			viewer.PostJSON(root, nil).AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "basic").Get(root + "/reports").AssertStatus(http.StatusForbidden)
			forbiddenTarget := path + "/view/" + as + "/" + encode([]byte("https://outside.invalid"))
			viewer.Get(forbiddenTarget + "/reports").AssertOK().AssertSee(`"linkUrl":"/panel"`)
			if reads.Load() != 3 || saves.Load() != 0 {
				t.Fatalf("real handler calls: reads=%d, writes=%d", reads.Load(), saves.Load())
			}

			denyPreview.Store(true)
			client.WithHeader("X-Test-Subject", "owner").Get(root + "/reports").AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "owner").GetJSON(path).AssertStatus(http.StatusForbidden)
			denyPreview.Store(false)

			if got := source.loads.Load(); got != publishedLoads {
				t.Fatalf("preview touched the access source: before=%d after=%d", publishedLoads, got)
			}
			client.WithHeader("X-Test-Subject", "auditor").GetJSON("/panel/access").AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "auditor").GetJSON(path + "?role=unknown").AssertStatus(http.StatusNotFound)
			client.WithHeader("X-Test-Subject", "scoped").GetJSON(path).AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "basic").GetJSON(path).AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "owner").GetJSON("/admin/access/preview").AssertStatus(http.StatusNotFound)
		})
	}
}

func checkPreviewGuards(viewer *laraveltest.Client, root string) {
	project := viewer.WithHeader("X-Project", "42")
	allowed := project.WithHeader("X-Record", "3")
	for _, base := range []string{"/panel", root} {
		viewer.GetJSON(base + "/disabled").AssertStatus(http.StatusNotFound)
		viewer.GetJSON(base + "/protected").AssertStatus(http.StatusForbidden)
		project.GetJSON(base + "/protected").AssertStatus(http.StatusNotFound)
		allowed.GetJSON(base+"/protected").AssertOK().AssertJSONPath("record", "3")
	}
	allowed.GetJSON("/panel/unmarked").AssertOK()
	allowed.GetJSON(root + "/unmarked").AssertNotFound()
}

func previewGuardedRoutes() flint.Module {
	// An opted-in route still requires both host guards, in declaration order.
	project := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		if r.Header.Get("X-Project") != "42" {
			return web.Abort(http.StatusForbidden)
		}
		return next(r)
	})
	record := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		if r.Header.Get("X-Record") != "3" {
			return web.Abort(http.StatusNotFound)
		}
		return next(r)
	})
	handler := func(*web.Request) *web.Response { return web.JSON(map[string]string{"record": "3"}) }
	return flint.Module{
		ID: "example.guards", Middleware: []web.Middleware{flint.AllowInPreview(project)},
		Routes: []flint.Route{
			{Method: http.MethodGet, Path: "/disabled", Feature: "disabled", Handler: handler, ReadOnlyView: true},
			{
				Method: http.MethodGet, Path: "/protected", Handler: handler, ReadOnlyView: true,
				Middleware: []web.Middleware{flint.AllowInPreview(record)},
			},
			{Method: http.MethodGet, Path: "/unmarked", Handler: handler, ReadOnlyView: true, Middleware: []web.Middleware{record}},
		},
	}
}

func TestRolePreviewRetainsViewerRecordScopeAndBlocksCRUDWrites(t *testing.T) {
	t.Parallel()
	t.Run("sqlite", func(t *testing.T) {
		t.Parallel()
		runPreviewScopedCRUD(t, "", nil)
	})
	for _, engine := range []struct {
		name   string
		env    string
		driver db.Driver
	}{
		{"postgres", "FLINT_TEST_PREVIEW_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_PREVIEW_MYSQL_URL", mysql.Driver},
	} {
		t.Run(engine.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(engine.env)
			if dsn == "" {
				t.Skip("Set " + engine.env + " to an empty disposable database.")
			}
			runPreviewScopedCRUD(t, dsn, engine.driver)
		})
	}
}

func runPreviewScopedCRUD(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	actor := flint.Principal{Namespace: "staff", Subject: "anna"}
	snapshot := reviewScopedSnapshot(actor)
	snapshot.Roles = append(snapshot.Roles,
		flint.AccessRole{ID: "preview", Name: "Previewer", Permissions: []string{flint.AccessPreview}},
		flint.AccessRole{ID: "catalog-editor", Name: "Catalog editor", Permissions: []string{
			flint.ResourcePermission("scoped", resource.List), flint.ResourcePermission("scoped", resource.Update),
			flint.ResourcePermission("scoped", resource.Delete),
		}},
	)
	snapshot.Assignments = append(snapshot.Assignments,
		flint.AccessAssignment{Principal: actor, RoleID: "preview"},
		flint.AccessAssignment{Principal: actor, RoleID: "catalog-editor", Scope: flint.ScopeRef{Kind: "crm.team", ID: "A"}},
	)
	source := &previewSwitchingSource{}
	source.current.Store(&snapshot)
	detail := flint.Module{ID: "example.detail", Routes: []flint.Route{{
		Method: http.MethodGet, Path: "/detail", ReadOnlyView: true,
		Handler: func(r *web.Request) *web.Response {
			record, err := flint.From(r.Context()).Records().Read(r.Context(), "scoped", "1")
			if errors.Is(err, resource.ErrForbidden) {
				return web.Abort(http.StatusForbidden)
			}
			if err != nil {
				return web.Fail(err)
			}
			href, err := flint.ResourceLink("scoped").URL(r)
			if err != nil {
				return web.Fail(err)
			}
			return web.JSON(map[string]any{"name": record.Values["name"], "link": href})
		},
	}}}
	writes := 0
	scoped := reviewScopedOptions(t, &writes)
	resolve := scoped.AccessScopes
	scoped.AccessScopes = func(ctx context.Context, row scopeReviewRow) ([]flint.ScopeRef, error) {
		// For the last two rows the resolved team disagrees with the SQL predicate.
		if row.ID == 3 || row.ID == 4 {
			row.Target.Team = row.Name
		}
		return resolve(ctx, row)
	}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
	}, flint.Access(flint.AccessConfig{Headless: true, Source: source, RefreshInterval: time.Hour}),
		flint.RolePreview(), detail, flint.CRUD(flint.Model(reviewResourceDefinition("scoped").WithOptions(scoped))))
	options := appearanceAppOptions(t, panel, "preview_")
	if dsn != "" {
		options.Env = options.Env.With(map[string]string{"DATABASE_URL": dsn})
		options.Drivers = []db.Driver{driver}
	}
	client := laraveltest.New(t, options)
	ctx := client.Context()
	for _, query := range []string{
		"CREATE TABLE scope_review_records (id INTEGER PRIMARY KEY, target_team TEXT, name TEXT)",
		"INSERT INTO scope_review_records (id, target_team, name) VALUES (1, 'A', 'visible row'), (2, 'B', 'excluded row')",
	} {
		if _, err := db.From(ctx).Pool().ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if err := panel.Access().Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	view := func(role string) string {
		return "/admin/access/preview/view/" + role + "/" + base64.RawURLEncoding.EncodeToString([]byte("/admin"))
	}
	client.GetJSON(view("reader")+"/detail").AssertOK().AssertJSONPath("name", "visible row").
		AssertJSONPath("link", view("reader")+"/scoped")
	client.GetJSON(view("editor") + "/detail").AssertStatus(http.StatusForbidden)
	base := view("catalog-editor")
	client.Get("/admin/scoped").AssertOK().AssertSee(`"deleteUrl":"/admin/scoped/1"`)
	client.Get("/admin/scoped/1/edit").AssertOK().
		AssertSee(`"submitUrl":"/admin/scoped/1"`).AssertSee(`"deleteUrl":"/admin/scoped/1"`)
	client.Get(base + "/scoped").AssertOK().AssertSee("Flint/Resources/Index").
		AssertSee("visible row").AssertDontSee("excluded row").AssertDontSee(`"deleteUrl":`)
	client.Get(base + "/scoped/1/edit").AssertOK().AssertSee("Flint/Resources/Form").
		AssertDontSee(`"readOnly":`).AssertDontSee(`"submitUrl":`).AssertDontSee(`"deleteUrl":`).AssertDontSee(`"rolePreviewUrl":`)
	client.Get(base + "/scoped/2/edit").AssertStatus(http.StatusNotFound)
	client.Get(base + "/scoped/create").AssertStatus(http.StatusForbidden)
	client.PatchJSON(base+"/scoped/1", map[string]any{"values": map[string]string{"name": "unexpected write"}}).
		AssertStatus(http.StatusForbidden)
	if writes != 0 {
		t.Fatalf("preview reached the resource writer %d times", writes)
	}

	direct := flint.WithPrincipal(ctx, actor)
	row, err := panel.Records().Read(direct, "scoped", "1")
	if err != nil || row.ID != "1" || row.Values["name"] != "visible row" {
		t.Fatalf("read with active grant: %#v, %v", row, err)
	}
	const mismatched = "INSERT INTO scope_review_records (id, target_team, name) VALUES (3, 'A', 'B'), (4, 'B', 'A')"
	if _, err := db.Exec(ctx, mismatched); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"3", "4"} {
		row, err := panel.Records().Read(direct, "scoped", id)
		if !errors.Is(err, resource.ErrNotFound) || row.ID != "" || row.Values != nil {
			t.Fatalf("inconsistent scopes for %s: %#v, %v", id, row, err)
		}
	}
	revoked := snapshot
	revoked.Generation++
	revoked.Assignments = nil
	source.current.Store(&revoked)
	if err := panel.Access().NotifyChange(ctx, revoked.Generation); err != nil {
		t.Fatal(err)
	}
	waitAccessGeneration(t, panel, revoked.Generation)
	row, err = panel.Records().Read(direct, "scoped", "1")
	if !errors.Is(err, resource.ErrForbidden) || row.ID != "" || row.Values != nil {
		t.Fatalf("read after grant revocation: %#v, %v", row, err)
	}
}

type previewSwitchingSource struct {
	current atomic.Pointer[flint.AccessSnapshot]
	loads   atomic.Int64
}

func (s *previewSwitchingSource) Load(context.Context) (flint.AccessSnapshot, error) {
	s.loads.Add(1)
	return *s.current.Load(), nil
}

func TestRolePreviewIsOptionalAndUsesPublishedGeneration(t *testing.T) {
	owner := flint.Principal{Namespace: "staff", Subject: "owner"}
	original := flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{owner}, Superusers: []flint.Principal{owner},
		Roles: []flint.AccessRole{{ID: "reader", Name: "Reader"}},
	}
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled=%v", enabled), func(t *testing.T) {
			source := &previewSwitchingSource{}
			source.current.Store(&original)
			cfg := panelConfig()
			cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return owner, true, nil }
			var checks, reads int
			widget := dashboard.Metric("private", "Private").Span(3).
				Authorize(func(*web.Request) error { checks++; return nil }).
				Value(func(*web.Request) (string, error) { reads++; return "live", nil })
			modules := []flint.Module{
				flint.Access(flint.AccessConfig{Headless: true, Source: source, RefreshInterval: time.Hour}),
				flint.Dashboard(), flint.DashboardWidgets(widget),
			}
			if enabled {
				modules = append(modules, flint.RolePreview())
			}
			panel := flint.New(cfg, modules...)
			client := laraveltest.New(t, appearanceAppOptions(t, panel, "preview_"))
			ctx := client.Context()
			if err := panel.Access().Start(ctx); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(panel.Access().Stop)
			waitForAccess(t, panel)
			client.Get("/admin").AssertOK().AssertDontSee("layoutNotice").AssertDontSee(`"readOnly":`).
				AssertProp("dashboardWidgets.0.value", "live")
			root := "/admin/access/preview/view/reader/" + base64.RawURLEncoding.EncodeToString([]byte("/admin"))
			if !enabled {
				client.GetJSON("/admin/access/preview").AssertStatus(http.StatusNotFound)
				client.Get(root).AssertStatus(http.StatusNotFound)
				return
			}
			loads := source.loads.Load()
			client.Get(root).AssertOK().AssertSee("Role preview: Reader").AssertPropMissing("dashboardWidgets").
				AssertSee(`"linkUrl":"/admin"`).
				AssertDontSee(`"readOnly":`).AssertDontSee(`"rolePreviewReturn":`).
				AssertDontSee(`"actionLabel":`).AssertDontSee(`"rolePreviewUrl":`)
			next := original
			next.Generation, next.Roles = 2, nil
			source.current.Store(&next)
			// Replacing the source alone is not a publication and does not
			// change the generation pinned by the next request.
			client.Get(root).AssertOK()
			if checks != 1 || reads != 1 {
				t.Fatalf("expected widget callbacks only on the live page, got %d checks and %d reads", checks, reads)
			}
			if source.loads.Load() != loads {
				t.Fatal("preview bypassed the published index")
			}
			if err := panel.Access().NotifyChange(ctx, next.Generation); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(3 * time.Second)
			for panel.Access().Status().Generation != next.Generation {
				if time.Now().After(deadline) {
					t.Fatal("new access generation was not published")
				}
				time.Sleep(time.Millisecond)
			}
			client.Get(root).AssertStatus(http.StatusNotFound)
			client.GetJSON("/admin/access/preview").AssertOK().AssertDontSee("Reader")
		})
	}
}
