package flint_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"sync/atomic"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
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
			cfg.Access = &flint.AccessConfig{
				Permissions: []string{"reports.view", "reports.delegated"},
				Delegated: map[string]flint.AccessPolicy{
					"reports.delegated": func(context.Context, flint.Principal) ([]flint.ScopeRef, error) {
						t.Error("preview must not run this host policy")
						return nil, nil
					},
				},
				Source: readOnlyAccessSource{flint.AccessSnapshot{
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
					{
						Method: http.MethodGet, Path: "/reports", Page: "Flint/Dashboard", Destination: "example.reports",
						PreviewRead: true, Permission: "reports.view", Handler: func(r *web.Request) *web.Response {
							reads.Add(1)
							if _, err := panel.ReadAccess(r.Context()); !errors.Is(err, resource.ErrForbidden) {
								t.Errorf("host callback bypassed the preview catalogue restriction: %v", err)
							}
							who, _ := flint.PrincipalFrom(r.Context())
							return inertia.Render("Flint/Dashboard", inertia.Props{"result": "real report", "viewer": who.Subject})
						},
					},
					{
						Method: http.MethodGet, Path: "/failing-report", PreviewRead: true, Permission: "reports.view",
						Handler: func(*web.Request) *web.Response { return web.Fail(errors.New("fixture failure")) },
					},
					{Method: http.MethodPost, Path: "/reports", Handler: func(*web.Request) *web.Response {
						saves.Add(1)
						return web.NoContent()
					}},
					{Method: http.MethodGet, Path: "/live-only", Page: "Flint/Dashboard", Destination: "example.privileged"},
				},
				Share: func(_ *web.Request, state *flint.PanelState) error {
					state.Props["privateHostFixture"] = "never in preview"
					return nil
				},
			}
			panel = flint.NewWithModules(cfg, flint.Access(), flint.RolePreview(), reports)
			opts := appearanceAppOptions(t, panel, "preview_")
			opts.Routes.Web = func(router *routing.Router, _ *config.Config) {
				router.Get("/panel/{remaining...}", func(*web.Request) *web.Response { return web.Text("host catch-all") })
			}
			client := laraveltest.New(t, opts)
			if err := panel.StartAccess(client.Context()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(panel.StopAccess)
			waitForAccess(t, panel)
			const path = "/panel/access/preview"
			client.WithHeader("X-Test-Subject", "owner").GetJSON(path).AssertOK().AssertJSONPath("roles.1.id", "report-reader")
			as := "report-reader"
			viewer := client.WithHeader("X-Test-Subject", "auditor")
			encode := base64.RawURLEncoding.EncodeToString
			root := path + "/view/" + as + "/" + encode([]byte("/panel/reports"))
			viewer.GetJSON(path+"?role="+as).AssertOK().AssertJSONPath("role.id", as)
			viewer.Get(path + "?role=" + as + "&return_to=%2Fpanel%2Freports").AssertRedirect(root)
			viewer.Get(root + "/reports").AssertOK().AssertSee("real report").AssertSee(`"viewer":"auditor"`).
				AssertSee("Preview as: Report reader").AssertDontSee("never in preview")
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

			client.WithHeader("X-Test-Subject", "auditor").GetJSON("/panel/access").AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "auditor").GetJSON(path + "?role=unknown").AssertStatus(http.StatusNotFound)
			client.WithHeader("X-Test-Subject", "scoped").GetJSON(path).AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "basic").GetJSON(path).AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "owner").GetJSON("/admin/access/preview").AssertStatus(http.StatusNotFound)
		})
	}
}

func TestRolePreviewRetainsViewerRecordScopeAndBlocksCRUDWrites(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { runPreviewScopedCRUD(t, "", nil) })
	for _, engine := range []struct {
		name   string
		env    string
		driver db.Driver
	}{
		{"postgres", "FLINT_TEST_PREVIEW_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_PREVIEW_MYSQL_URL", mysql.Driver},
	} {
		t.Run(engine.name, func(t *testing.T) {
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
		}},
	)
	snapshot.Assignments = append(snapshot.Assignments, flint.AccessAssignment{Principal: actor, RoleID: "preview"})
	writes := 0
	panel := flint.NewWithModules(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
		Access:           &flint.AccessConfig{Source: &accessFixtureSource{snapshot: snapshot}},
	}, flint.RolePreview(), flint.CRUD(flint.Model(reviewResourceDefinition("scoped"), reviewScopedOptions(t, &writes))))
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
	if err := panel.StartAccess(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)

	base := "/admin/access/preview/view/catalog-editor/" + base64.RawURLEncoding.EncodeToString([]byte("/admin"))
	client.Get(base + "/scoped").AssertOK().AssertSee("Flint/Resources/Index").AssertSee("visible row").AssertDontSee("excluded row")
	client.Get(base + "/scoped/1/edit").AssertOK().AssertSee("Flint/Resources/Form").AssertSee(`"submitUrl":""`)
	client.Get(base + "/scoped/2/edit").AssertStatus(http.StatusNotFound)
	client.Get(base + "/scoped/create").AssertStatus(http.StatusForbidden)
	client.PatchJSON(base+"/scoped/1", map[string]any{"values": map[string]string{"name": "unexpected write"}}).
		AssertStatus(http.StatusForbidden)
	if writes != 0 {
		t.Fatalf("preview reached the resource writer %d times", writes)
	}
}
