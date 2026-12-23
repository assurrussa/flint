package e2etest_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
)

func TestTypedAccessRoleOperations(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{name: "sqlite"},
		{"postgres", "FLINT_TEST_ROLE_API_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_ROLE_API_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{
				Headless: true, Permissions: []string{"reports.view"}, VerifyBootstrapTarget: bootstrapStaff("owner"),
				Policies: &flint.AccessPolicies{Admission: allowRoleTestStaff},
			}))
			options := appearanceAppOptions(t, panel, "typed_roles_")
			if fixture.env != "" {
				dsn := os.Getenv(fixture.env)
				if dsn == "" {
					t.Skipf("set %s to a disposable database", fixture.env)
				}
				options.Env = options.Env.With(map[string]string{"DATABASE_URL": dsn})
				options.Drivers = []db.Driver{fixture.driver}
			}
			app := laraveltest.New(t, options)
			app.Command("migrate --force").AssertSuccessful()
			app.Command("flint:admin:access:bootstrap staff owner").AssertSuccessful()
			if err := panel.Access().Start(app.Context()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(panel.Access().Stop)
			waitForAccess(t, panel)

			testTypedAccessRoles(t, panel, app)
		})
	}
}

func testTypedAccessRoles(t *testing.T, panel *flint.Panel, app *laraveltest.Client) {
	t.Helper()
	owner := flint.WithPrincipal(app.Context(), flint.Principal{Namespace: "staff", Subject: "owner"})
	member := flint.Principal{Namespace: "staff", Subject: "operator"}
	operator := flint.WithPrincipal(app.Context(), member)
	catalogue, err := panel.Access().Read(owner)
	if err != nil {
		t.Fatal(err)
	}
	gen, err := panel.Access().Change(owner, flint.AccessChange{
		ExpectedGeneration: catalogue.Generation, Operation: flint.AccessAddMember, Principal: member,
	})
	if err != nil {
		t.Fatal(err)
	}
	role := flint.AccessRole{ID: "reader", Name: "Reader", Permissions: []string{"reports.view"}}
	assignment := flint.AccessAssignment{Principal: member, RoleID: role.ID, Scope: flint.ScopeRef{Kind: "store", ID: "42"}}
	if _, err := panel.Access().CreateRole(operator, gen, role); !errors.Is(err, flint.ErrAccessDenied) {
		t.Fatalf("create by non-manager: %v", err)
	}
	created, err := panel.Access().CreateRole(owner, gen, role)
	if err != nil || created != gen+1 {
		t.Fatalf("create = %d, %v", created, err)
	}
	if _, err := panel.Access().CreateRole(owner, created, role); !errors.Is(err, flint.ErrAccessRoleExists) {
		t.Fatalf("duplicate create: %v", err)
	}
	if _, err := panel.Access().AssignRole(operator, created, assignment); !errors.Is(err, flint.ErrAccessDenied) {
		t.Fatalf("assign by non-manager: %v", err)
	}
	if _, err := panel.Access().AssignRole(owner, gen, assignment); !errors.Is(err, flint.ErrAccessConflict) {
		t.Fatalf("assign from stale generation: %v", err)
	}
	assigned, err := panel.Access().AssignRole(owner, created, assignment)
	if err != nil || assigned != created+1 {
		t.Fatalf("assign = %d, %v", assigned, err)
	}
	catalogue, err = panel.Access().Read(owner)
	if err != nil || catalogue.Generation != assigned || !slices.Contains(catalogue.Assignments, assignment) {
		t.Fatalf("committed scoped assignment: %+v, %v", catalogue, err)
	}
	waitAccessGeneration(t, panel, assigned)
	if err := panel.Access().Check(operator, "reports.view", assignment.Scope); err != nil {
		t.Fatalf("assigned store denied: %v", err)
	}
	if err := panel.Access().Check(operator, "reports.view", flint.ScopeRef{Kind: "store", ID: "43"}); err == nil {
		t.Fatal("role granted access to another store")
	}
}

func allowRoleTestStaff(
	_ context.Context, request flint.AdmissionRequest, _ flint.SnapshotView,
) (flint.AdmissionDecision, error) {
	return flint.AdmissionDecision{Allowed: request.Principal.Namespace == "staff"}, nil
}
