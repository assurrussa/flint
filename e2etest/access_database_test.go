package e2etest_test

import (
	"errors"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
)

func TestAccessManagementUsesInstallationDatabase(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{}, access.Module(access.Config{
		Headless:              true,
		VerifyBootstrapTarget: bootstrapStaff("owner"),
		Policies:              &access.Policies{Admission: bootstrapStaffAdmission("owner")},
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
	if _, err := panel.Access().Read(ctx); !errors.Is(err, access.ErrUnavailable) {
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
	_, err = panel.Access().Change(ctx, access.Change{
		ExpectedGeneration: state.Generation, Operation: access.RemoveMember, Principal: owner,
	})
	if !errors.Is(err, access.ErrLastManager) {
		t.Fatalf("management should still use installation database: %v", err)
	}
}
