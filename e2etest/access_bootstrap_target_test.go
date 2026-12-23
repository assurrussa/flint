package e2etest_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
)

const bootstrapGuardPrefix = "guard_"

func TestAccessBootstrapRejectsUnverifiedHostTarget(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{}, access.Module(access.Config{Headless: true}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, bootstrapGuardPrefix))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:access:bootstrap staff unknown").AssertFailed().
		AssertErrorOutputContains("Access.VerifyBootstrapTarget")
	assertBootstrapGeneration(t, client, 0)
}

func bootstrapStaff(subject string) func(context.Context, flint.Principal) error {
	return func(_ context.Context, principal flint.Principal) error {
		if principal.Namespace == "staff" && principal.Subject == subject {
			return nil
		}
		return access.ErrDenied
	}
}

func bootstrapStaffAdmission(subject string) func(
	context.Context, access.AdmissionRequest, access.SnapshotView,
) (access.AdmissionDecision, error) {
	return func(_ context.Context, request access.AdmissionRequest, view access.SnapshotView) (access.AdmissionDecision, error) {
		if request.Principal.Namespace == "staff" && request.Principal.Subject == subject {
			return access.AdmissionDecision{Allowed: true}, nil
		}
		member, err := view.Member()
		return access.AdmissionDecision{Allowed: member}, err
	}
}

func TestAccessBootstrapDoesNotOpenPanelForHostNonMember(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{}, access.Module(access.Config{
		Headless: true, VerifyBootstrapTarget: bootstrapStaff("manager"),
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, bootstrapGuardPrefix))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:access:bootstrap staff manager").AssertFailed()
	assertBootstrapGeneration(t, client, 0)
}

func TestAccessBootstrapGrantsOnlyHostVerifiedAdministrator(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{}, access.Module(access.Config{
		Headless:              true,
		VerifyBootstrapTarget: bootstrapStaff("manager"),
		Policies:              &access.Policies{Admission: bootstrapStaffAdmission("manager")},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, bootstrapGuardPrefix))
	client.Command("migrate --force").AssertSuccessful()
	for _, target := range []string{"staff user", "staff missing", "other manager", "flint-admin 1"} {
		client.Command("flint:admin:access:bootstrap " + target).AssertFailed().AssertErrorOutputContains("verify bootstrap target")
	}
	assertBootstrapGeneration(t, client, 0)
	client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()
	client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()
	assertBootstrapGeneration(t, client, 1)
}

func assertBootstrapGeneration(t *testing.T, client *laraveltest.Client, want int64) {
	t.Helper()
	row, err := db.Table(bootstrapGuardPrefix + "rbac_gen").First[struct{ Generation int64 }](client.Context())
	if err != nil || row.Generation != want {
		t.Fatalf("want generation %d, got %d: %v", want, row.Generation, err)
	}
}

func TestAccessBootstrapRequiresCurrentIndependentMembership(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{}, adminauth.Module(), access.Module(access.Config{Headless: true}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, bootstrapGuardPrefix))
	client.Command("migrate --force").AssertSuccessful()
	owner := bootstrapAdmin(t, client, "owner@example.test")
	member := bootstrapAdmin(t, client, "staff@example.test")
	for _, target := range []string{"flint-admin " + member.Subject, "flint-admin 999999", "laravel " + owner.Subject} {
		client.Command("flint:admin:access:bootstrap " + target).AssertFailed()
	}
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	ownerContext := flint.WithPrincipal(client.Context(), owner)
	catalog, err := panel.Access().Read(ownerContext)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := panel.Access().Change(ownerContext, access.Change{
		Operation: access.AddMember, Principal: member, ExpectedGeneration: catalog.Generation,
	}); err != nil {
		t.Fatal(err)
	}
	command := "flint:admin:access:bootstrap flint-admin " + member.Subject
	client.Command(command).AssertSuccessful()
	client.Command(command).AssertSuccessful()
	assertBootstrapGeneration(t, client, int64(catalog.Generation)+2)
	if _, err := db.Table(bootstrapGuardPrefix+"admin_accounts").WhereEq("email", "staff@example.test").
		Update(client.Context(), db.Values{"deleted_at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	client.Command(command).AssertFailed()
	assertBootstrapGeneration(t, client, int64(catalog.Generation)+2)
}

func bootstrapAdmin(t *testing.T, client *laraveltest.Client, email string) flint.Principal {
	t.Helper()
	const password = "bootstrap-operator-test-password"
	client.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", password),
		laraveltest.Answer("Repeat the administrator password", password)).AssertSuccessful()
	account, err := db.Table(bootstrapGuardPrefix+"admin_accounts").WhereEq("email", email).
		First[struct{ ID int64 }](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return flint.Principal{Namespace: "flint-admin", Subject: strconv.FormatInt(account.ID, 10)}
}
