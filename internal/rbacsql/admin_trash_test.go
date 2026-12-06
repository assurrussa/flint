package rbacsql_test

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"sync"
	"testing"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func TestAdminTrashPreservesMembershipAndFencesAdmission(t *testing.T) {
	withAdminDB(t, verifyAdminTrash)
}

func verifyAdminTrash(t *testing.T, database *db.DB, prefix string) {
	t.Helper()
	ctx := database.Context(panelstore.WithPrefix(t.Context(), prefix))
	store := rbacsql.NewWithIndependentOwners(prefix, database)
	var owner, target int64
	gen, err := rbacsql.ProvisionAdmin(ctx, true, true, "owner@example.test", "digest", func(_ context.Context, id int64) error {
		owner = id
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	const email = "ordinary@example.test"
	_, err = rbacsql.ProvisionAdditionalAdmin(ctx, email, "digest", func(_ context.Context, id int64) error {
		target = id
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	principal := func(id int64) panel.Principal {
		return panel.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(id, 10)}
	}
	for _, c := range []rbac.Change{
		{Operation: rbac.AddMember, Principal: principal(target)},
		{Operation: rbac.CreateRole, Role: rbac.Role{ID: "editor", Name: "Editor", Permissions: []string{"records:view"}}},
		{Operation: rbac.AssignRole, Assignment: rbac.Assignment{Principal: principal(target), RoleID: "editor"}},
	} {
		c.ExpectedGeneration = gen
		gen, err = store.Apply(ctx, principal(owner), c)
		if err != nil {
			t.Fatal(err)
		}
	}
	before := read(t, ctx, store)
	if err := rbacsql.ChangeAdminTrash(ctx, owner, owner, 0, false); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("trashed last owner: %v", err)
	}
	if err := rbacsql.ChangeAdminTrash(ctx, target, target, 0, false); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("member administered accounts: %v", err)
	}
	if err := rbacsql.ChangeAdminTrash(ctx, owner, target, 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err := adminauth.Find(ctx, target); !db.IsNotFound(err) {
		t.Fatalf("trashed account admitted: %v", err)
	}
	if _, err := adminauth.FindEmail(ctx, email); !db.IsNotFound(err) {
		t.Fatalf("trashed reset lookup succeeded: %v", err)
	}
	if _, err := rbacsql.DesignateAdminOwner(ctx, true, email, nil); !errors.Is(err, rbacsql.ErrAdminOwnerMissing) {
		t.Fatalf("trashed account granted owner: %v", err)
	}
	if err := rbacsql.ChangeAdminTrash(ctx, owner, target, 0, true); !errors.Is(err, rbac.ErrConflict) {
		t.Fatalf("stale restore accepted: %v", err)
	}
	if err := rbacsql.ChangeAdminTrash(ctx, owner, target, 1, true); err != nil {
		t.Fatal(err)
	}
	restored, err := adminauth.Find(ctx, target)
	if err != nil || restored.SecurityVersion != 2 || restored.Email != email {
		t.Fatalf("bad restoration: %+v %v", restored, err)
	}
	if after := read(t, ctx, store); !reflect.DeepEqual(before, after) {
		t.Fatalf("restore altered roles/owner: before=%+v after=%+v", before, after)
	}

	// A concurrent owner promotion either wins before trash or is refused.
	var trashErr, grantErr error
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Go(func() { <-start; trashErr = rbacsql.ChangeAdminTrash(ctx, owner, target, 2, false) })
	wg.Go(func() { <-start; _, grantErr = rbacsql.DesignateAdminOwner(ctx, true, email, nil) })
	close(start)
	wg.Wait()
	if trashErr == nil && errors.Is(grantErr, rbacsql.ErrAdminOwnerMissing) {
		return
	}
	if grantErr == nil && errors.Is(trashErr, rbac.ErrDenied) {
		return
	}
	t.Fatalf("owner/trash race: trash=%v grant=%v", trashErr, grantErr)
}
