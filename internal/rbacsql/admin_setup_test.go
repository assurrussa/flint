package rbacsql_test

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func TestAdminSetupAndOwnerInvariant(t *testing.T) { withAdminDB(t, verifyAtomicSetup) }

func withAdminDB(t *testing.T, verify func(*testing.T, *db.DB, string)) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, tc := range []struct {
		name   string
		env    string
		driver db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_ADMIN_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_ADMIN_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dsn string
			if tc.env == "" {
				dsn = "sqlite:" + filepath.Join(t.TempDir(), "owner.sqlite")
			} else {
				dsn = os.Getenv(tc.env)
				if dsn == "" {
					t.Skip("set " + tc.env + " to a disposable database")
				}
			}
			database, err := db.Open(db.Config{URL: dsn}, tc.driver)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = database.Close() })
			prefix := "owner_test_" + strings.ToLower(rand.Text()[:12]) + "_"
			migrations := append(adminauth.Migrations(), rbacsql.Migrations()...)
			migrations = append(migrations, rbacsql.AdminSetupMigrations()...)
			for i, migration := range migrations {
				migrations[i].Name += "_" + prefix
				migrations[i].Run = func(ctx context.Context) error { return migration.Run(panelstore.WithPrefix(ctx, prefix)) }
			}
			if _, err := (db.Migrator{DB: database, Migrations: migrations}).Migrate(t.Context()); err != nil {
				t.Fatal(err)
			}
			verify(t, database, prefix)
		})
	}
}

func verifyAtomicSetup(t *testing.T, database *db.DB, prefix string) {
	t.Helper()
	ctx := database.Context(panelstore.WithPrefix(t.Context(), prefix))
	store := rbacsql.NewWithIndependentOwners(prefix, database)
	if available, err := rbacsql.AdminSetupAvailable(ctx); !available || err != nil {
		t.Fatalf("before initial account: available=%v err=%v", available, err)
	}

	auditFailure := errors.New("synthetic audit failure")
	_, err := rbacsql.ProvisionAdmin(ctx, true, true, "rollback@example.test", "test-digest", func(context.Context, int64) error {
		return auditFailure
	})
	if !errors.Is(err, auditFailure) {
		t.Fatalf("audit rollback: %v", err)
	}
	if snap := read(t, ctx, store); snap.Generation != 0 || len(snap.Superusers) != 0 {
		t.Fatalf("generation or owner survived rollback: %+v", snap)
	}

	var errorsByRequest [2]error
	var group sync.WaitGroup
	start := make(chan struct{})
	for i, email := range []string{"web@example.test", "cli@example.test"} {
		group.Go(func() {
			<-start
			_, errorsByRequest[i] = rbacsql.ProvisionAdmin(ctx, true, i == 0, email, "test-digest",
				func(tx context.Context, id int64) error {
					return adminauth.RecordEmailPolicy(tx, id, adminauth.EmailNew, "")
				})
		})
	}
	close(start)
	group.Wait()
	if (errorsByRequest[0] == nil) == (errorsByRequest[1] == nil) {
		t.Fatalf("concurrent bootstrap results: %v", errorsByRequest)
	}
	for _, err := range errorsByRequest {
		if err != nil && !errors.Is(err, rbacsql.ErrAdminSetupClosed) {
			t.Fatalf("concurrent bootstrap unexpected error: %v", err)
		}
	}
	snapshot := read(t, ctx, store)
	if snapshot.Generation != 1 || len(snapshot.Superusers) != 1 || len(snapshot.Members) != 1 {
		t.Fatalf("initial access catalog: %+v", snapshot)
	}
	owner := snapshot.Superusers[0]
	ownerID, err := strconv.ParseInt(owner.Subject, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	created, err := adminauth.Find(ctx, ownerID)
	if err != nil || !created.EmailRequired || created.VerifiedEmail != "" {
		t.Fatal("concurrent signup lost the email requirement", err)
	}
	// A legacy manager remains authorized to manage roles, but cannot remove a system owner.
	manager := panel.Principal{Namespace: panel.LaravelNamespace, Subject: "account-manager"}
	generation, err := store.Bootstrap(ctx, manager)
	if err != nil {
		t.Fatal(err)
	}
	remove := rbac.Change{ExpectedGeneration: generation, Operation: rbac.RemoveMember, Principal: owner}
	if _, err := store.Apply(ctx, manager, remove); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("ordinary manager removed an owner: %v", err)
	}
	if _, err := store.Apply(ctx, owner, remove); !errors.Is(err, rbac.ErrLastSuperuser) {
		t.Fatalf("last owner removal: %v", err)
	}

	const secondEmail = "existing@example.test"
	secondID := verifyAdditionalAdmin(t, ctx, store, secondEmail, generation)
	generation, err = rbacsql.DesignateAdminOwner(ctx, true, secondEmail, nil)
	if err != nil {
		t.Fatal(err)
	}
	second := panel.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(secondID, 10)}
	for i, who := range []panel.Principal{owner, second} {
		group.Go(func() {
			_, errorsByRequest[i] = store.Apply(ctx, who, rbac.Change{
				ExpectedGeneration: generation, Operation: rbac.RemoveMember, Principal: who,
			})
		})
	}
	group.Wait()
	remaining := read(t, ctx, store)
	if (errorsByRequest[0] == nil) == (errorsByRequest[1] == nil) || len(remaining.Superusers) != 1 {
		t.Fatalf("concurrent owner removal: errors=%v remaining=%+v", errorsByRequest, remaining)
	}

	// A host can still delete rows out of band. Web setup stays closed even then.
	if _, err := database.Exec(ctx, "DELETE FROM "+prefix+panelstore.AdminAccounts); err != nil {
		t.Fatal(err)
	}
	if available, err := rbacsql.AdminSetupAvailable(ctx); available || err != nil {
		t.Fatalf("after clearing the account catalog: available=%v err=%v", available, err)
	}
	_, err = rbacsql.ProvisionAdmin(ctx, true, true, "new@example.test", "test-digest", nil)
	if !errors.Is(err, rbacsql.ErrAdminSetupClosed) {
		t.Fatalf("open browser bootstrap after deleting accounts: %v", err)
	}
	if _, err := rbacsql.ProvisionAdmin(ctx, true, false, "new@example.test", "test-digest", nil); err != nil {
		t.Fatalf("CLI recovery of empty setup: %v", err)
	}
}

func verifyAdditionalAdmin(t *testing.T, ctx context.Context, store *rbacsql.Store, email string, generation uint64) int64 {
	t.Helper()
	const digest = "test-digest"
	auditFailure := errors.New("synthetic audit failure")
	created, err := rbacsql.ProvisionAdditionalAdmin(ctx, email, digest, func(context.Context, int64) error {
		return auditFailure
	})
	if created || !errors.Is(err, auditFailure) {
		t.Fatalf("additional account audit rollback: created=%v err=%v", created, err)
	}
	var accountID int64
	created, err = rbacsql.ProvisionAdditionalAdmin(ctx, email, digest, func(_ context.Context, id int64) error {
		accountID = id
		return nil
	})
	if err != nil || !created || accountID == 0 {
		t.Fatalf("additional account: created=%v id=%d err=%v", created, accountID, err)
	}
	if catalog := read(t, ctx, store); catalog.Generation != generation || len(catalog.Superusers) != 1 {
		t.Fatalf("additional account changed owner privileges: %+v", catalog)
	}
	return accountID
}
