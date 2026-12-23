package e2etest_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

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
	cfg.Authorize = nil
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		if subject == "" {
			subject = "manager"
		}
		return flint.Principal{Namespace: "staff", Subject: subject}, true, nil
	}

	panel := flint.New(cfg, flint.Access(flint.AccessConfig{
		Permissions: []string{"reports.view"}, VerifyBootstrapTarget: bootstrapStaff("manager"),
		Policies: &flint.AccessPolicies{Admission: bootstrapStaffAdmission("manager")},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()

	const path = "/admin/access"
	client.GetJSON(path).AssertStatus(http.StatusServiceUnavailable)
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	client.Get(path).AssertOK().AssertInertia("Flint/Access").AssertProp("accessData.snapshot.generation", "1")
	client.GetJSON(path).AssertOK().AssertJSONPath("writable", true)
	client.WithHeader("X-Test-Subject", "outsider").GetJSON(path).AssertStatus(http.StatusForbidden)

	change := flint.AccessChange{
		ExpectedGeneration: 1,
		Operation:          flint.AccessCreateRole,
		Role: flint.AccessRole{
			ID: "report-reader", Name: "Report reader", Permissions: []string{"reports.view"},
		},
	}
	client.PostJSON(path, change).AssertOK().AssertJSONPath("generation", "2")
	client.PostJSON(path, change).AssertStatus(http.StatusConflict).AssertJSONPath("code", "access_conflict")
	client.GetJSON(path).AssertOK().AssertJSONPath("snapshot.generation", "2")

	change.ExpectedGeneration = 2
	change.Role.Name = "Replacement"
	change.Role.Permissions = []string{flint.AccessManage}
	client.PostJSON(path, change).AssertStatus(http.StatusConflict).AssertJSONPath("code", "access_role_exists")
	client.GetJSON(path).AssertOK().AssertJSONPath("snapshot.generation", "2").
		AssertJSONPath("snapshot.roles.1.name", "Report reader").
		AssertJSONPath("snapshot.roles.1.permissions", []string{"reports.view"})
	change.Role.ID = "new-role"
	change.Role.Permissions = []string{"unknown.permission"}
	client.PostJSON(path, change).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "access_invalid")

	remove := flint.AccessChange{
		ExpectedGeneration: 2,
		Operation:          flint.AccessRemoveMember,
		Principal:          flint.Principal{Namespace: "staff", Subject: "manager"},
	}
	client.PostJSON(path, remove).AssertStatus(http.StatusConflict).AssertJSONPath("code", "access_last_manager")
	client.GetJSON(path).AssertOK().AssertJSONPath("snapshot.generation", "2")
}

func TestAccessPageExposesReadOnlyCatalogueAndAssignablePermissions(t *testing.T) {
	t.Parallel()
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	cfg := panelConfig()
	cfg.ClientFS = nil
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return manager, true, nil }

	panel := flint.New(cfg, flint.Access(flint.AccessConfig{
		Permissions: []string{"reports.view", "reports.review"},
		Policies: &flint.AccessPolicies{
			ByPermission: map[string]flint.BusinessAccessPolicy{
				"reports.review": func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
					return flint.AccessDecision{}, nil
				},
			},
		},
		Source: readOnlyAccessSource{flint.AccessSnapshot{
			Generation: 9,
			Members:    []flint.Principal{manager},
			Roles: []flint.AccessRole{
				{ID: "manager", Name: "Manager", Permissions: []string{flint.AccessManage, "reports.review"}},
			},
			Assignments: []flint.AccessAssignment{{Principal: manager, RoleID: "manager"}},
		}},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	const path = "/admin/access"
	client.GetJSON(path).AssertOK().
		AssertJSONPath("permissions", []string{flint.AccessManage, "reports.review", "reports.view"}).
		AssertJSONPath("snapshot.roles.0.permissions", []string{flint.AccessManage, "reports.review"}).
		AssertJSONPath("writable", false)

	change := flint.AccessChange{ExpectedGeneration: 9, Operation: flint.AccessRemoveMember, Principal: manager}
	client.PostJSON(path, change).AssertStatus(http.StatusForbidden).AssertJSONPath("code", "access_read_only")
}

func TestAccessPagePreservesBusinessNavigationPolicies(t *testing.T) {
	t.Parallel()
	const delegated, custom, denied = "reports.delegated", "reports.custom", "reports.denied"
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	roles := []flint.AccessRole{
		{ID: "manager", Name: "Manager", Permissions: []string{flint.AccessManage}},
		{ID: "reader", Name: "Reader", Permissions: []string{denied}},
	}
	snapshot := flint.AccessSnapshot{
		Generation: 9,
		Members:    []flint.Principal{manager},
		Roles:      roles,
		Assignments: []flint.AccessAssignment{
			{Principal: manager, RoleID: "reader"},
			{Principal: manager, RoleID: "manager"},
		},
	}
	source := &changingAccessSource{}
	source.current.Store(&snapshot)
	var cfg flint.Config
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return manager, true, nil }
	accessCfg := flint.AccessConfig{
		Source: source, MaxAge: time.Minute, RefreshInterval: time.Hour,
		Policies: &flint.AccessPolicies{
			Admission: func(_ context.Context, _ flint.AdmissionRequest, view flint.SnapshotView) (flint.AdmissionDecision, error) {
				member, err := view.Member()
				return flint.AdmissionDecision{Allowed: member}, err
			},
			Default: func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
				return flint.AccessDecision{Mode: flint.AccessAll}, nil
			},
			ByPermission: map[string]flint.BusinessAccessPolicy{
				delegated: func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
					return flint.AccessDecision{Mode: flint.AccessAll}, nil
				},
				custom: func(_ context.Context, _ flint.AccessRequest, view flint.SnapshotView) (flint.AccessDecision, error) {
					observation, err := view.Observation()
					if err != nil {
						return flint.AccessDecision{}, err
					}
					if observation.Generation != snapshot.Generation || observation.ObservedAt.IsZero() || observation.ValidUntil.IsZero() {
						t.Errorf("business policy received incomplete access observation: %+v", observation)
					}
					return flint.AccessDecision{Mode: flint.AccessAll}, nil
				},
				denied: func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
					return flint.AccessDecision{Mode: flint.AccessDeny}, nil
				},
			},
		},
	}

	reports := flint.Module{ID: "reports"}
	for _, key := range []string{delegated, custom, denied} {
		path := "/" + key
		reports.Routes = append(reports.Routes, flint.Route{
			Method: http.MethodGet, Path: path, Destination: key, Permission: key,
			Handler: func(*web.Request) *web.Response { return web.NoContent() },
		})
		reports.Navigation = append(reports.Navigation, flint.Navigation{ID: key, Title: key, Path: path})
	}
	panel := flint.New(cfg, flint.Access(accessCfg), flint.Search(), reports)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	const path = "/admin/access"
	page := client.Get(path).AssertOK().AssertInertia("Flint/Access")
	for _, prop := range []string{"navigation", "searchItems"} {
		items := page.Prop[[]flint.NavigationItem](prop)
		for _, key := range []string{delegated, custom, denied} {
			visible := slices.ContainsFunc(items, func(item flint.NavigationItem) bool { return item.ID == key })
			if want := key != denied; visible != want {
				t.Errorf("%s visibility for %s = %t, want %t", prop, key, visible, want)
			}
		}
	}

	revoked := snapshot
	revoked.Generation++
	revoked.Assignments = []flint.AccessAssignment{{Principal: manager, RoleID: "reader"}}
	source.current.Store(&revoked)
	client.GetJSON(path).AssertStatus(http.StatusForbidden)
}

func TestAccessMutationAppliesRoutePermission(t *testing.T) {
	t.Parallel()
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
	module := flint.Access(flint.AccessConfig{Source: source})
	for i, route := range module.Routes {
		if route.Method == http.MethodPost {
			module.Routes[i].Permission = "access.write"
		}
	}

	panel := flint.New(cfg, module)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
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

func TestSuperuserKeepsOwnedNavigationOnAuthoritativeAccessPage(t *testing.T) {
	t.Parallel()
	owner := flint.Principal{Namespace: "staff", Subject: "owner"}
	source := readOnlyAccessSource{flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{owner}, Superusers: []flint.Principal{owner},
	}}
	const key = "reports.view"
	cfg := flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return owner, true, nil },
	}
	reports := flint.Module{
		ID: "reports",
		Routes: []flint.Route{{
			Method: http.MethodGet, Path: "/reports", Destination: key, Permission: key,
			Handler: func(*web.Request) *web.Response { return web.NoContent() },
		}},
		Navigation: []flint.Navigation{{ID: key, Title: "Reports", Path: "/reports"}},
	}
	panel := flint.New(cfg, flint.Access(flint.AccessConfig{Source: source}), flint.Search(), reports)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "owner_navigation_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	client.Get("/admin/reports").AssertStatus(http.StatusNoContent)
	page := client.Get("/admin/access").AssertOK().AssertInertia("Flint/Access")
	for _, prop := range []string{"navigation", "searchItems"} {
		items := page.Prop[[]flint.NavigationItem](prop)
		if !slices.ContainsFunc(items, func(item flint.NavigationItem) bool { return item.ID == key }) {
			t.Errorf("%s omitted the owner's registered resource", prop)
		}
	}
}

func TestAccessMutationRejectsReplacedRegistration(t *testing.T) {
	t.Parallel()
	actor := flint.Principal{Namespace: "staff", Subject: "manager"}
	source := &accessMutationFixture{readOnlyAccessSource: readOnlyAccessSource{flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{actor}, Superusers: []flint.Principal{actor},
	}}}
	cfg := panelConfig()
	cfg.ClientFS = nil
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil }
	mod := flint.Access(flint.AccessConfig{Source: source})
	var panel *flint.Panel
	replaced := false
	mod.Middleware = []web.Middleware{web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		// Replace the registration after admission, while the original runtime is still live.
		laraveltest.New(t, appearanceAppOptions(t, panel, "second_")).Context()
		replaced = true
		return next(r)
	})}
	panel = flint.New(cfg, mod)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "first_"))
	ctx, cancel := context.WithCancel(client.Context())
	defer cancel()
	if err := panel.Access().Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitForAccess(t, panel)
	change := flint.AccessChange{
		ExpectedGeneration: 1, Operation: flint.AccessAddMember,
		Principal: flint.Principal{Namespace: "staff", Subject: "another"},
	}
	client.PostJSON("/admin/access", change).AssertStatus(http.StatusServiceUnavailable)
	if !replaced || source.applied != 0 {
		t.Fatalf("registration replaced = %v, writes = %d", replaced, source.applied)
	}
}
