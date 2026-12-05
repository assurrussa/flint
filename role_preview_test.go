package flint_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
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
						{ID: "auditor", Name: "Auditor", Permissions: []string{flint.AccessPreview}},
						{ID: "report-reader", Name: "Report reader", Permissions: []string{"reports.view", "reports.delegated", "retired.view"}},
					},
					Assignments: []flint.AccessAssignment{
						{Principal: auditor, RoleID: "auditor"},
						{Principal: scoped, RoleID: "auditor", Scope: flint.ScopeRef{Kind: "project", ID: "42"}},
					},
				}},
			}
			liveCalls := 0
			reports := flint.Module{
				ID: "sample.reports", Pages: []string{"Flint/Dashboard"},
				Routes: []flint.Route{{
					Method: http.MethodGet, Path: "/reports", Page: "Flint/Dashboard", Permission: "reports.view",
					Destination: "sample.reports", Handler: func(*web.Request) *web.Response { liveCalls++; return web.NoContent() },
				}},
				Navigation: []flint.Navigation{{ID: "sample.reports", Title: "Reports", Path: "/reports"}},
				Share: func(_ *web.Request, state *flint.PanelState) error {
					state.Props["liveOnlyProbe"] = "private-probe"
					return nil
				},
			}
			panel := flint.NewWithModules(cfg, flint.Access(), flint.RolePreview(), reports)
			client := laraveltest.New(t, appearanceAppOptions(t, panel, "preview_"))
			if err := panel.StartAccess(client.Context()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(panel.StopAccess)
			waitForAccess(t, panel)
			const path = "/panel/access/preview"
			client.WithHeader("X-Test-Subject", "owner").GetJSON(path).AssertOK().AssertJSONPath("roles.1.id", "report-reader")
			client.WithHeader("X-Test-Subject", "auditor").GetJSON(path+"?role=report-reader").AssertOK().
				AssertJSONPath("role.id", "report-reader").
				AssertJSONPath("permissions.0.status", "allowed").
				AssertJSONPath("permissions.1.status", "depends").
				AssertJSONPath("permissions.2.status", "inactive")
			client.WithHeader("X-Test-Subject", "auditor").GetJSON("/panel/access").AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "auditor").GetJSON(path + "?role=unknown").AssertStatus(http.StatusNotFound)
			client.WithHeader("X-Test-Subject", "scoped").GetJSON(path).AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "basic").GetJSON(path).AssertStatus(http.StatusForbidden)
			preview := client.WithHeader("X-Test-Subject", "auditor")
			preview.Get(path + "?role=report-reader&destination=sample.reports&return_to=%2Fpanel%2Freports").AssertOK().
				AssertSee("Flint/Access/RolePreview").AssertSee("sample.reports").AssertSee("Reports").AssertDontSee("private-probe")
			preview.Get(path + "?role=report-reader&return_to=https%3A%2F%2Foutside.invalid").AssertOK().AssertSee(`"exitUrl":"/panel"`)
			preview.Get(path + "?role=auditor&destination=sample.reports").AssertStatus(http.StatusForbidden)
			client.WithHeader("X-Test-Subject", "basic").Get(path + "?role=report-reader").AssertStatus(http.StatusForbidden)
			if liveCalls != 0 {
				t.Fatalf("live report was called %d times in preview", liveCalls)
			}

			client.WithHeader("X-Test-Subject", "owner").GetJSON("/admin/access/preview").AssertStatus(http.StatusNotFound)
		})
	}
}
