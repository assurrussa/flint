package flint_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

func TestAccessPageUsesCommittedCatalogueAndRejectsStaleChanges(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) { testAccessPage(t, client) })
	}
}

func testAccessPage(t *testing.T, frontend flint.Client) {
	t.Helper()
	cfg := panelConfig()
	cfg.Client, cfg.ClientFS = frontend, nil
	cfg.Access = &flint.AccessConfig{Permissions: []string{"reports.view"}}
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		if subject == "" {
			subject = "manager"
		}
		return flint.Principal{Namespace: "staff", Subject: subject}, true, nil
	}

	panel := flint.NewWithModules(cfg, flint.Access())
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:access:bootstrap staff manager").AssertSuccessful()

	const path = "/admin/access"
	client.GetJSON(path).AssertStatus(http.StatusServiceUnavailable)
	if err := panel.StartAccess(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)
	client.Get(path).AssertOK().AssertInertia("Flint/Access").AssertProp("accessData.snapshot.generation", "1")
	client.GetJSON(path).AssertOK().AssertJSONPath("writable", true)
	client.WithHeader("X-Test-Subject", "outsider").GetJSON(path).AssertStatus(http.StatusForbidden)

	change := flint.AccessChange{
		ExpectedGeneration: 1,
		Operation:          flint.AccessPutRole,
		Role: flint.AccessRole{
			ID: "report-reader", Name: "Report reader", Permissions: []string{"reports.view"},
		},
	}
	client.PostJSON(path, change).AssertOK().AssertJSONPath("generation", "2")
	client.PostJSON(path, change).AssertStatus(http.StatusConflict).AssertJSONPath("code", "access_conflict")
	client.GetJSON(path).AssertOK().AssertJSONPath("snapshot.generation", "2")

	remove := flint.AccessChange{
		ExpectedGeneration: 2,
		Operation:          flint.AccessRemoveMember,
		Principal:          flint.Principal{Namespace: "staff", Subject: "manager"},
	}
	client.PostJSON(path, remove).AssertStatus(http.StatusConflict).AssertJSONPath("code", "access_last_manager")
	client.GetJSON(path).AssertOK().AssertJSONPath("snapshot.generation", "2")
}

func TestAccessPageExposesReadOnlyCatalogueAndAssignablePermissions(t *testing.T) {
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	cfg := panelConfig()
	cfg.ClientFS = nil
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return manager, true, nil }
	cfg.Access = &flint.AccessConfig{
		Permissions: []string{"reports.view", "reports.review"},
		Delegated: map[string]flint.AccessPolicy{
			"reports.review": func(context.Context, flint.Principal) ([]flint.ScopeRef, error) { return nil, nil },
		},
		Source: readOnlyAccessSource{flint.AccessSnapshot{
			Generation: 9,
			Members:    []flint.Principal{manager},
			Roles: []flint.AccessRole{
				{ID: "manager", Name: "Manager", Permissions: []string{flint.AccessManage, "reports.review"}},
			},
			Assignments: []flint.AccessAssignment{{Principal: manager, RoleID: "manager"}},
		}},
	}

	panel := flint.NewWithModules(cfg, flint.Access())
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	if err := panel.StartAccess(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)
	const path = "/admin/access"
	client.GetJSON(path).AssertOK().
		AssertJSONPath("permissions", []string{flint.AccessManage, "reports.view"}).
		AssertJSONPath("snapshot.roles.0.permissions", []string{flint.AccessManage, "reports.review"}).
		AssertJSONPath("writable", false)

	change := flint.AccessChange{ExpectedGeneration: 9, Operation: flint.AccessRemoveMember, Principal: manager}
	client.PostJSON(path, change).AssertStatus(http.StatusForbidden).AssertJSONPath("code", "access_read_only")
}

func TestAccessMutationAppliesRoutePermission(t *testing.T) {
	actor := flint.Principal{Namespace: "staff", Subject: "manager"}
	source := &accessMutationFixture{readOnlyAccessSource: readOnlyAccessSource{flint.AccessSnapshot{
		Generation:  1,
		Members:     []flint.Principal{actor},
		Roles:       []flint.AccessRole{{ID: "manager", Name: "Manager", Permissions: []string{flint.AccessManage}}},
		Assignments: []flint.AccessAssignment{{Principal: actor, RoleID: "manager"}},
	}}}
	cfg := panelConfig()
	cfg.ClientFS = nil
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil }
	cfg.Access = &flint.AccessConfig{Source: source}
	module := flint.Access()
	for i, route := range module.Routes {
		if route.Method == http.MethodPost {
			module.Routes[i].Permission = "access.write"
		}
	}

	panel := flint.NewWithModules(cfg, module)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	if err := panel.StartAccess(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)
	change := flint.AccessChange{ExpectedGeneration: 1, Operation: flint.AccessAddMember, Principal: actor}
	client.PostJSON("/admin/access", change).AssertStatus(http.StatusForbidden)
	if source.applied != 0 {
		t.Fatalf("management source applied denied route change")
	}
}

type readOnlyAccessSource struct{ snapshot flint.AccessSnapshot }

func (s readOnlyAccessSource) Load(context.Context) (flint.AccessSnapshot, error) {
	return s.snapshot, nil
}
