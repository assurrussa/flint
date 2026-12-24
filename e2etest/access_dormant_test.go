package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

const (
	dormantAccessPath   = "/admin/access"
	dormantAccessPrefix = "dormant_access_"
	dormantRoleID       = "operator"
	dormantReportsRead  = "reports.read"
	appearanceViewProbe = "reports.appearance"
)

func TestDormantPermissionsSurviveRoleEdit(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		db, env string
		driver  db.Driver
	}{
		{db: "sqlite"},
		{db: "postgres", env: "FLINT_TEST_DORMANT_POSTGRES_URL", driver: postgres.Driver},
		{db: "mysql", env: "FLINT_TEST_DORMANT_MYSQL_URL", driver: mysql.Driver},
	} {
		t.Run(test.db, func(t *testing.T) {
			t.Parallel()
			setup := newDormantAccessFixture(t)
			if test.env != "" {
				url := os.Getenv(test.env)
				if url == "" {
					t.Skipf("%s must point to an empty disposable test database", test.env)
				}
				setup.options.Env = setup.options.Env.With(map[string]string{"DATABASE_URL": url})
				setup.options.Drivers = []db.Driver{test.driver}
			}
			setup.testFeatureCycle(t)
		})
	}
}

func (f dormantAccessFixture) testFeatureCycle(t *testing.T) {
	t.Helper()

	features := dormantFeatureModules()
	active, first := f.start(t, features...)
	generation := f.grantRole(t, active, first)
	f.checkActiveGrants(t, first.Context(), active)
	active.Access().Stop()

	disabled, second := f.start(t, flint.CRUD())
	operator := flint.WithPrincipal(second.Context(), f.operator)
	for _, permission := range []string{flint.AppearanceUpdate, f.crudUpdate} {
		if err := disabled.Access().Check(operator, permission); !errors.Is(err, flint.ErrOperationUnavailable) {
			t.Errorf("disabled permission %q did not deny access: %v", permission, err)
		}
	}
	if err := disabled.Access().Check(operator, appearanceViewProbe); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("the host policy's snapshot could use a disabled permission: %v", err)
	}

	change := flint.AccessChange{
		ExpectedGeneration: generation,
		Operation:          flint.AccessPutRole,
		Role: flint.AccessRole{
			ID: dormantRoleID, Name: "Renamed operator", Permissions: []string{dormantReportsRead},
		},
	}
	second.PostJSON(dormantAccessPath, change).AssertOK()
	snapshot := f.readCatalogue(t, second.Context(), disabled)
	want := flint.AccessRole{
		ID: dormantRoleID, Name: "Renamed operator",
		Permissions: []string{flint.AppearanceUpdate, dormantReportsRead, f.crudUpdate},
	}
	got := findDormantRole(t, snapshot, dormantRoleID)
	if got.Name != want.Name || !slices.Equal(got.Permissions, want.Permissions) {
		t.Errorf("ordinary edit did not preserve inactive grants: got %+v, want %+v", got, want)
	}
	if snapshot.Generation != generation+1 || !slices.Contains(snapshot.Assignments, f.assignment()) {
		t.Errorf("ordinary edit changed assignment or generation unexpectedly: %+v", snapshot)
	}
	disabled.Access().Stop()

	reactivated, third := f.start(t, features...)
	f.checkActiveGrants(t, third.Context(), reactivated)
}

func TestDormantPermissionsRejectNewKeysAndRequireExplicitRemoval(t *testing.T) {
	setup := newDormantAccessFixture(t)
	features := dormantFeatureModules()
	active, first := setup.start(t, features...)
	generation := setup.grantRole(t, active, first)
	active.Access().Stop()
	disabled, second := setup.start(t)
	before := setup.readCatalogue(t, second.Context(), disabled)
	verifyInvalidDormantEdits(t, second, generation)
	if after := setup.readCatalogue(t, second.Context(), disabled); !reflect.DeepEqual(after, before) {
		t.Fatalf("invalid permission changes mutated the catalogue: before=%+v after=%+v", before, after)
	}

	change := flint.AccessChange{ExpectedGeneration: generation, Operation: flint.AccessPutRole, Role: flint.AccessRole{
		ID: dormantRoleID, Name: "Operator", Permissions: []string{dormantReportsRead, setup.crudUpdate},
	}, RemoveDormantPermissions: []string{flint.AppearanceUpdate}}
	second.PostJSON(dormantAccessPath, change).AssertOK()
	snapshot := setup.readCatalogue(t, second.Context(), disabled)
	role := findDormantRole(t, snapshot, dormantRoleID)
	if !slices.Equal(role.Permissions, []string{dormantReportsRead, setup.crudUpdate}) {
		t.Errorf("explicit removal changed unrelated grants or did not remove the inactive grant: %+v", role)
	}
	disabled.Access().Stop()

	reactivated, third := setup.start(t, features...)
	operator := flint.WithPrincipal(third.Context(), setup.operator)
	if err := reactivated.Access().Check(operator, flint.AppearanceUpdate); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("explicitly removed permission returned on re-enable: %v", err)
	}
	if err := reactivated.Access().Check(operator, setup.crudUpdate); err != nil {
		t.Errorf("unrelated inactive grant did not survive: %v", err)
	}
}

func verifyInvalidDormantEdits(t *testing.T, client *laraveltest.Client, generation uint64) {
	t.Helper()
	for _, test := range []struct {
		name, operation, id string
		grants, removals    []string
	}{
		{
			name: "cannot create another role with dormant grant", operation: flint.AccessCreateRole, id: "new",
			grants: []string{flint.AppearanceUpdate},
		},
		{
			name: "cannot transfer an inactive grant to another role", operation: flint.AccessPutRole, id: "new",
			grants: []string{flint.AppearanceUpdate},
		},
		{
			name: "cannot add unknown grant", operation: flint.AccessPutRole, id: dormantRoleID,
			grants: []string{"unknown.permission"},
		},
		{
			name: "active grants use the normal editor", operation: flint.AccessPutRole, id: dormantRoleID,
			removals: []string{dormantReportsRead},
		},
		{
			name: "cannot remove an absent grant", operation: flint.AccessPutRole, id: dormantRoleID,
			removals: []string{"unknown.permission"},
		},
		{
			name: "cannot keep and remove the same grant", operation: flint.AccessPutRole, id: dormantRoleID,
			grants: []string{flint.AppearanceUpdate}, removals: []string{flint.AppearanceUpdate},
		},
	} {
		edit := flint.AccessChange{
			ExpectedGeneration: generation, Operation: test.operation,
			Role:                     flint.AccessRole{ID: test.id, Name: "Invalid edit", Permissions: test.grants},
			RemoveDormantPermissions: test.removals,
		}
		response := client.PostJSON(dormantAccessPath, edit)
		if response.Status != http.StatusUnprocessableEntity || response.JSON[map[string]any]()["code"] != "access_invalid" {
			t.Errorf("%s: got %d %s, want 422 access_invalid", test.name, response.Status, response.Body)
		}
	}
}

func TestDormantPermissionsDoNotReturnAfterConcurrentRevoke(t *testing.T) {
	setup := newDormantAccessFixture(t)
	active, first := setup.start(t, dormantFeatureModules()...)
	generation := setup.grantRole(t, active, first)
	active.Access().Stop()
	store := rbacsql.New(dormantAccessPrefix, db.From(first.Context()))
	setup.source = &interleavingRoleManager{
		Store: store,
		beforeApply: func(ctx context.Context, actor flint.Principal, change flint.AccessChange) error {
			if !slices.Contains(change.Role.Permissions, flint.AppearanceUpdate) {
				t.Error("edit did not reconcile the stored grant before the concurrent removal")
			}
			winner := flint.AccessChange{ExpectedGeneration: generation, Operation: flint.AccessPutRole, Role: flint.AccessRole{
				ID: dormantRoleID, Name: "Winner", Permissions: []string{dormantReportsRead},
			}}
			_, err := store.Apply(ctx, actor, winner)
			return err
		},
	}
	disabled, second := setup.start(t)
	change := flint.AccessChange{ExpectedGeneration: generation, Operation: flint.AccessPutRole, Role: flint.AccessRole{
		ID: dormantRoleID, Name: "Stale editor", Permissions: []string{dormantReportsRead},
	}}
	second.PostJSON(dormantAccessPath, change).AssertStatus(http.StatusConflict).AssertJSONPath("code", "access_conflict")
	snapshot := setup.readCatalogue(t, second.Context(), disabled)
	role := findDormantRole(t, snapshot, dormantRoleID)
	if snapshot.Generation != generation+1 || role.Name != "Winner" ||
		!slices.Equal(role.Permissions, []string{dormantReportsRead}) {
		t.Errorf("stale edit changed the winner's committed state: %+v", snapshot)
	}
}

type interleavingRoleManager struct {
	*rbacsql.Store
	beforeApply func(context.Context, flint.Principal, flint.AccessChange) error
}

func (source *interleavingRoleManager) Apply(
	ctx context.Context, actor flint.Principal, change flint.AccessChange,
) (uint64, error) {
	if err := source.beforeApply(ctx, actor, change); err != nil {
		return 0, err
	}
	return source.Store.Apply(ctx, actor, change)
}

type dormantAccessFixture struct {
	options    laravel.Options
	source     flint.AccessSource
	manager    flint.Principal
	operator   flint.Principal
	crudUpdate string
}

func newDormantAccessFixture(t *testing.T) dormantAccessFixture {
	t.Helper()
	return dormantAccessFixture{
		options:    appearanceAppOptions(t, nil, dormantAccessPrefix),
		manager:    flint.Principal{Namespace: "staff", Subject: "manager"},
		operator:   flint.Principal{Namespace: "staff", Subject: "operator"},
		crudUpdate: flint.ResourcePermission("tasks", resource.Update),
	}
}

func dormantFeatureModules() []flint.Module {
	return []flint.Module{
		flint.ProjectAppearance(nil), flint.CRUD(),
		{ID: "demo.tasks", Resources: []flint.Registration{scopedAccessRegistration()}},
	}
}

func (f dormantAccessFixture) start(t *testing.T, features ...flint.Module) (*flint.Panel, *laraveltest.Client) {
	t.Helper()
	cfg := flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return f.manager, true, nil },
	}
	accessMod := flint.Access(flint.AccessConfig{
		Source:                f.source,
		VerifyBootstrapTarget: bootstrapStaff("manager"),
		Permissions:           []string{dormantReportsRead, appearanceViewProbe},
		Policies: &flint.AccessPolicies{
			Admission: bootstrapStaffAdmission("manager"),
			ByPermission: map[string]flint.BusinessAccessPolicy{
				appearanceViewProbe: inspectAppearanceSnapshot,
			},
		},
	})
	modules := append([]flint.Module{accessMod}, features...)
	panel := flint.New(cfg, modules...)
	f.options.Packages = []laravel.Package{panel}
	client := laraveltest.New(t, f.options)
	client.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	return panel, client
}

func inspectAppearanceSnapshot(_ context.Context, _ flint.AccessRequest, view flint.SnapshotView) (flint.AccessDecision, error) {
	allowed, err := view.Allows(flint.AppearanceUpdate)
	if err != nil {
		return flint.AccessDecision{}, err
	}
	grants, err := view.Grants(flint.AppearanceUpdate)
	if err != nil {
		return flint.AccessDecision{}, err
	}
	if allowed || grants.Mode != flint.AccessDeny {
		return flint.AccessDecision{Mode: flint.AccessAll}, nil
	}
	return flint.AccessDecision{Mode: flint.AccessDeny}, nil
}

func (f dormantAccessFixture) grantRole(t *testing.T, panel *flint.Panel, client *laraveltest.Client) uint64 {
	t.Helper()
	client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()
	changes := []flint.AccessChange{
		{Operation: flint.AccessAddMember, Principal: f.operator},
		{Operation: flint.AccessCreateRole, Role: flint.AccessRole{
			ID: dormantRoleID, Name: "Operator",
			Permissions: []string{dormantReportsRead, flint.AppearanceUpdate, f.crudUpdate},
		}},
		{Operation: flint.AccessAssignRole, Assignment: f.assignment()},
	}
	ctx := flint.WithPrincipal(client.Context(), f.manager)
	generation := uint64(1)
	for _, change := range changes {
		change.ExpectedGeneration = generation
		got, err := panel.Access().Change(ctx, change)
		if err != nil || got != generation+1 {
			t.Fatalf("setup %s: generation %d, err %v", change.Operation, got, err)
		}
		generation = got
	}
	// The HTTP/Go decision reads the worker's applied generation, not just the commit.
	waitAccessGeneration(t, panel, generation)
	return generation
}

func waitAccessGeneration(t *testing.T, panel *flint.Panel, generation uint64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	for updates := panel.Access().WatchChanges(ctx); ; {
		select {
		case <-ctx.Done():
			t.Fatalf("generation %d never applied: %+v", generation, panel.Access().Status())
		case change, ok := <-updates:
			if !ok {
				t.Fatalf("generation %d observation stopped", generation)
			}
			if change.Generation >= generation {
				return
			}
		}
	}
}

func (f dormantAccessFixture) assignment() flint.AccessAssignment {
	return flint.AccessAssignment{Principal: f.operator, RoleID: dormantRoleID}
}

func (f dormantAccessFixture) readCatalogue(t *testing.T, ctx context.Context, panel *flint.Panel) flint.AccessSnapshot {
	t.Helper()
	snapshot, err := panel.Access().Read(flint.WithPrincipal(ctx, f.manager))
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func (f dormantAccessFixture) checkActiveGrants(t *testing.T, ctx context.Context, panel *flint.Panel) {
	t.Helper()
	actor := flint.WithPrincipal(ctx, f.operator)
	for _, permission := range []string{flint.AppearanceUpdate, f.crudUpdate, appearanceViewProbe} {
		if err := panel.Access().Check(actor, permission); err != nil {
			t.Errorf("active permission %q did not grant access: %v", permission, err)
		}
	}
}

func findDormantRole(t *testing.T, snapshot flint.AccessSnapshot, id string) flint.AccessRole {
	t.Helper()
	for _, role := range snapshot.Roles {
		if role.ID == id {
			return role
		}
	}
	t.Fatalf("role %q not found", id)
	return flint.AccessRole{}
}
