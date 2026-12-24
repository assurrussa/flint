package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestAutonomousAccessBeforeFirstSnapshot(t *testing.T) {
	t.Parallel()
	const (
		autonomous = "reports.autonomous"
		fromFlint  = "reports.cached"
		denied     = "reports.denied"
	)
	actor := flint.Principal{Namespace: "staff", Subject: "remote-operator"}
	observed := time.Now()
	source := &startupAccessSource{failed: make(chan struct{}, 1), snapshot: flint.AccessSnapshot{
		Generation: 7, Members: []flint.Principal{actor},
		Roles:       []flint.AccessRole{{ID: "report-reader", Name: "Report reader", Permissions: []string{fromFlint}}},
		Assignments: []flint.AccessAssignment{{Principal: actor, RoleID: "report-reader"}},
	}}
	noContent := func(*web.Request) *web.Response { return web.NoContent() }
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
	}, flint.Access(flint.AccessConfig{
		Source: source, RefreshInterval: time.Hour, MaxAge: 200 * time.Millisecond,
		Permissions: []string{autonomous, fromFlint, denied}, Policies: &flint.AccessPolicies{
			AllowColdStart: true,
			Admission: func(_ context.Context, request flint.AdmissionRequest, _ flint.SnapshotView) (flint.AdmissionDecision, error) {
				return flint.AdmissionDecision{Allowed: request.Principal == actor, ObservedAt: observed}, nil
			},
			Default: func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
				return flint.AccessDecision{Mode: flint.AccessAll, ObservedAt: observed}, nil
			},
			ByPermission: map[string]flint.BusinessAccessPolicy{
				fromFlint: func(_ context.Context, request flint.AccessRequest, view flint.SnapshotView) (flint.AccessDecision, error) {
					return view.Grants(request.Permission)
				},
				denied: func(_ context.Context, request flint.AccessRequest, _ flint.SnapshotView) (flint.AccessDecision, error) {
					if request.Socket != nil && (request.Socket.EventName != "audit" || request.Socket.Action != flint.SocketDeliver) {
						t.Errorf("socket operation was not available to the policy: %+v", request.Socket)
					}
					return flint.AccessDecision{}, nil
				},
			},
		},
	}), flint.Module{ID: "reports", Routes: []flint.Route{
		{Method: "GET", Path: "/autonomous", Permission: autonomous, Handler: noContent},
		{Method: "GET", Path: "/cached", Permission: fromFlint, Handler: noContent},
	}})
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "autonomous_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	select {
	case <-source.failed:
	case <-time.After(3 * time.Second):
		t.Fatal("source failure was not exercised")
	}
	if panel.Access().Ready() {
		t.Fatal("autonomous operation marked the RCU ready")
	}
	client.GetJSON("/admin/autonomous").AssertStatus(http.StatusNoContent)
	client.GetJSON("/admin/cached").AssertStatus(http.StatusServiceUnavailable)
	client.GetJSON("/admin/access").AssertStatus(http.StatusServiceUnavailable)
	ctx := flint.WithPrincipal(client.Context(), actor)
	observation, err := panel.Access().Evaluate(ctx, flint.AccessRequest{Permission: autonomous})
	if err != nil || !observation.ObservedAt.Equal(observed) {
		t.Fatalf("autonomous authorization: %+v, %v", observation, err)
	}
	_, err = panel.Access().Evaluate(ctx, flint.AccessRequest{
		Permission: denied, Socket: &flint.SocketAccess{Action: flint.SocketDeliver, EventName: "audit"},
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("specific denial fell through to the general allow: %v", err)
	}
	source.online.Store(true)
	if err := panel.Access().NotifyChange(client.Context(), 7); err != nil {
		t.Fatal(err)
	}
	waitForAccess(t, panel)
	client.GetJSON("/admin/cached").AssertStatus(http.StatusNoContent)
	expired := time.NewTimer(time.Until(panel.Access().Status().ObservedAt.Add(200 * time.Millisecond)))
	defer expired.Stop()
	<-expired.C
	client.GetJSON("/admin/autonomous").AssertStatus(http.StatusNoContent)
	client.GetJSON("/admin/cached").AssertStatus(http.StatusServiceUnavailable)
}

func TestHostListGrantControlsVisibilityBeforeCount(t *testing.T) {
	t.Parallel()
	actor := flint.Principal{Namespace: "staff", Subject: "anna"}
	list := flint.ResourcePermission("tasks", resource.List)
	source := &accessFixtureSource{snapshot: flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{actor},
		Roles:       []flint.AccessRole{{ID: "reader", Name: "Reader", Permissions: []string{list}}},
		Assignments: []flint.AccessAssignment{{Principal: actor, RoleID: "reader"}},
	}}
	var selected atomic.Uint32
	selected.Store(uint32(flint.AccessScopes))
	policy := func(_ context.Context, request flint.AccessRequest, view flint.SnapshotView) (flint.AccessDecision, error) {
		if request.Intent != flint.AccessQueryGrants || request.Principal != actor {
			t.Errorf("unexpected list request: %+v", request)
		}
		cached, err := view.Grants(list)
		if err != nil || cached.Mode != flint.AccessAll {
			t.Errorf("host could not inspect the built-in global grant: %+v, %v", cached, err)
		}
		mode := flint.AccessMode(selected.Load())
		if mode == flint.AccessScopes {
			return flint.AccessDecision{Mode: mode, Scopes: []flint.ScopeRef{{Kind: "crm.team", ID: "B"}}}, nil
		}
		return flint.AccessDecision{Mode: mode}, nil
	}
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{
		Headless: true,
		Source:   source, Policies: &flint.AccessPolicies{ByPermission: map[string]flint.BusinessAccessPolicy{list: policy}},
	}), flint.CRUD(scopedAccessRegistration()))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "host_policy_"))
	ctx := flint.WithPrincipal(client.Context(), actor)
	for _, query := range []string{
		"CREATE TABLE access_records (id INTEGER PRIMARY KEY, team TEXT, name TEXT)",
		"INSERT INTO access_records (id, team, name) VALUES (1, 'A', 'a'), (2, 'B', 'b'), (3, 'A', 'c')",
	} {
		if _, err := db.From(ctx).Pool().ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	page, err := panel.Records().List(ctx, "tasks", resource.Query{})
	if err != nil || page.Total != 1 || len(page.Records) != 1 || page.Records[0].ID != "2" {
		t.Fatalf("scopes leaked rows or total: %+v, %v", page, err)
	}
	if n, err := panel.Records().Count(ctx, "tasks"); err != nil || n != page.Total {
		t.Fatalf("scoped count = %d, %v", n, err)
	}
	selected.Store(uint32(flint.AccessDeny))
	if _, err := panel.Records().List(ctx, "tasks", resource.Query{}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("empty grant did not deny despite the built-in global grant: %v", err)
	}
	if _, err := panel.Records().Count(ctx, "tasks"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("count ignored the revoked list grant: %v", err)
	}
	selected.Store(uint32(flint.AccessAll))
	page, err = panel.Records().List(ctx, "tasks", resource.Query{})
	if err != nil || page.Total != 3 {
		t.Fatalf("explicit all: %+v, %v", page, err)
	}
	if n, err := panel.Records().Count(ctx, "tasks"); err != nil || n != page.Total {
		t.Fatalf("global count = %d, %v", n, err)
	}
}

func TestAutonomousAdmissionEnablesIndependentSignInDuringInitialization(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{},
		flint.IndependentAuth(),
		flint.Access(flint.AccessConfig{Headless: true, Source: readOnlyAccessSource{}, Policies: &flint.AccessPolicies{
			AllowColdStart: true,
			Admission: func(context.Context, flint.AdmissionRequest, flint.SnapshotView) (flint.AdmissionDecision, error) {
				return flint.AdmissionDecision{Allowed: true}, nil
			},
			Default: func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
				return flint.AccessDecision{Mode: flint.AccessAll}, nil
			},
		}}),
	)
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "autonomous_login_"))
	client.Command("migrate --force").AssertSuccessful()
	client.Get("/admin/login").AssertOK()
	client.GetJSON("/admin").AssertStatus(http.StatusUnauthorized)
}

type changingAccessSource struct {
	current atomic.Pointer[flint.AccessSnapshot]
}

func (s *changingAccessSource) Load(context.Context) (flint.AccessSnapshot, error) {
	return *s.current.Load(), nil
}

func TestAccessInvalidationReportsSubjectAndFallsBackOnGenerationGap(t *testing.T) {
	t.Parallel()
	anna := flint.Principal{Namespace: "staff", Subject: "anna"}
	boris := flint.Principal{Namespace: "staff", Subject: "boris"}
	source := &changingAccessSource{}
	source.current.Store(&flint.AccessSnapshot{Generation: 1, Members: []flint.Principal{anna, boris}})
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{Headless: true, Source: source}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "watch_policy_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	changes := panel.Access().WatchChanges(t.Context())
	select {
	case baseline := <-changes:
		if baseline.Generation != 1 || len(baseline.Principals) != 0 {
			t.Fatalf("wanted an installation-wide baseline, got %+v", baseline)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("warm watcher did not reconcile the published generation")
	}
	roles := []flint.AccessRole{{ID: "reader", Name: "Reader", Permissions: []string{"reports.read"}}}
	for _, step := range []struct {
		generation uint64
		members    []flint.Principal
		roles      []flint.AccessRole
		addressed  bool
	}{
		{generation: 2, members: []flint.Principal{boris}, addressed: true},
		{generation: 3, members: []flint.Principal{boris}, roles: roles},
		{generation: 5, members: []flint.Principal{boris, anna}, roles: roles},
	} {
		source.current.Store(&flint.AccessSnapshot{Generation: step.generation, Members: step.members, Roles: step.roles})
		if err := panel.Access().NotifyChange(client.Context(), step.generation); err != nil {
			t.Fatal(err)
		}
		select {
		case change := <-changes:
			if change.Generation != step.generation {
				t.Fatalf("unexpected invalidation: %+v", change)
			}
			if step.addressed && (len(change.Principals) != 1 || change.Principals[0] != anna) {
				t.Fatalf("wanted only Anna, got %+v", change.Principals)
			}
			if !step.addressed && len(change.Principals) != 0 {
				t.Fatalf("wanted global invalidation, got %+v", change.Principals)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("generation %d was not signaled", step.generation)
		}
	}
	if err := panel.Access().ValidateRevocationDelay(time.Minute, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := panel.Access().ValidateRevocationDelay(45*time.Second, 5*time.Second); !errors.Is(err, flint.ErrAccessInvalid) {
		t.Fatalf("rejected timeout: %v", err)
	}
}

func TestAccessRevocationWindowAllowsForBackToBackSlowReads(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{Headless: true, RefreshInterval: time.Second}))
	if err := panel.Access().ValidateRevocationDelay(25*time.Second, 5*time.Second); !errors.Is(err, flint.ErrAccessInvalid) {
		t.Fatalf("short window accepted despite the source read timeout: %v", err)
	}
	if err := panel.Access().ValidateRevocationDelay(40*time.Second, 5*time.Second); err != nil {
		t.Fatalf("enough time for back-to-back slow reads: %v", err)
	}
}

func TestSuperuserUsesCurrentOwnedPermissionsAndHostPolicy(t *testing.T) {
	t.Parallel()
	actor := flint.Principal{Namespace: "staff", Subject: "owner"}
	const delegated = "billing.refund.approve"
	list := flint.ResourcePermission("tasks", resource.List)
	source := &accessFixtureSource{snapshot: flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{actor}, Superusers: []flint.Principal{actor},
	}}
	policy := func(_ context.Context, request flint.AccessRequest, view flint.SnapshotView) (flint.AccessDecision, error) {
		if owner, err := request.Superuser(); !owner || err != nil {
			t.Errorf("host read system owner: %v %v", owner, err)
		}
		if grants, err := view.Grants(list); err != nil || grants.Mode != flint.AccessAll {
			t.Errorf("new built-in permission did not grant all scopes: %+v %v", grants, err)
		}
		if grants, err := view.Grants(delegated); err != nil || grants.Mode != flint.AccessDeny {
			t.Errorf("host-owned key received a Flint superuser grant: %+v %v", grants, err)
		}
		return flint.AccessDecision{Mode: flint.AccessDeny}, nil
	}
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{
		Headless: true,
		Source:   source, Permissions: []string{delegated},
		Policies: &flint.AccessPolicies{ByPermission: map[string]flint.BusinessAccessPolicy{delegated: policy}},
	}), flint.CRUD(scopedAccessRegistration()))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "owner_policy_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	ctx := flint.WithPrincipal(client.Context(), actor)
	if err := panel.Access().Check(ctx, list, flint.ScopeRef{Kind: "crm.team", ID: "future-team"}); err != nil {
		t.Errorf("owner was denied an owned permission in a future scope: %v", err)
	}
	if err := panel.Access().Check(ctx, delegated); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("delegated host denial was bypassed: %v", err)
	}
	if err := panel.Access().Check(ctx, "unregistered"); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Errorf("owner used an unregistered permission: %v", err)
	}
}
