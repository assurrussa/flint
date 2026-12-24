package e2etest_test

import (
	"errors"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
)

func TestAccessManagementUsesInstallationDatabase(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{
		Headless:              true,
		VerifyBootstrapTarget: bootstrapStaff("owner"),
		Policies:              &flint.AccessPolicies{Admission: bootstrapStaffAdmission("owner")},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "flint_"))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:access:bootstrap staff owner").AssertSuccessful()
	other, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "other.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	owner := flint.Principal{Namespace: "staff", Subject: "owner"}
	ctx := flint.WithPrincipal(other.Context(client.Context()), owner)
	if _, err := panel.Access().Read(ctx); !errors.Is(err, flint.ErrAccessUnavailable) {
		t.Fatalf("management before binding its writer = %v", err)
	}
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	state, err := panel.Access().Read(ctx)
	if err != nil || state.Generation != 1 {
		t.Fatalf("access catalogue under another business database context = %#v, %v", state, err)
	}
	_, err = panel.Access().Change(ctx, flint.AccessChange{
		ExpectedGeneration: state.Generation, Operation: flint.AccessRemoveMember, Principal: owner,
	})
	if !errors.Is(err, flint.ErrAccessLastManager) {
		t.Fatalf("management should still use installation database: %v", err)
	}
}
