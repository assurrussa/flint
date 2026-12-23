package rbacsql_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func TestStore(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("full suite")
	}

	tests := []struct {
		name   string
		env    string
		driver db.Driver
	}{
		{name: "sqlite", driver: sqlite.Driver},
		{name: "postgres", driver: postgres.Driver, env: "FLINT_TEST_RBAC_POSTGRES_URL"},
		{name: "mysql", driver: mysql.Driver, env: "FLINT_TEST_RBAC_MYSQL_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			url := "sqlite:" + filepath.Join(t.TempDir(), "access.sqlite")
			if tt.env != "" {
				url = os.Getenv(tt.env)
				if url == "" {
					t.Skip("set " + tt.env + " to a disposable fixture database")
				}
			}
			runStore(t, url, tt.driver)
		})
	}
}

const prefix = "flint_access_test_"

func runStore(t *testing.T, url string, driver db.Driver) {
	t.Helper()

	ctx := t.Context()
	first, second, connection := openStore(t, url, driver)
	anna := panel.Principal{Namespace: panel.LaravelNamespace, Subject: "17"}
	olga := panel.Principal{Namespace: panel.AdminNamespace, Subject: "17"}
	teamA := rbac.ScopeRef{Kind: "crm.team", ID: "A"}
	teamB := rbac.ScopeRef{Kind: "crm.team", ID: "a"}
	if snapshot := read(t, ctx, first); snapshot.Generation != 0 || len(snapshot.Members) != 0 {
		t.Fatalf("new catalog: %+v", snapshot)
	}
	generation, err := first.Bootstrap(ctx, anna)
	if generation != 1 || err != nil {
		t.Fatalf("bootstrap: generation=%d err=%v", generation, err)
	}
	if repeated, err := second.Bootstrap(ctx, anna); repeated != generation || err != nil {
		t.Fatalf("idempotent bootstrap: generation=%d err=%v", repeated, err)
	}
	if _, err := second.Apply(ctx, olga, rbac.Change{
		ExpectedGeneration: generation, Operation: rbac.AddMember, Principal: olga,
	}); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("same subject in independent namespace: %v", err)
	}

	generation = apply(t, ctx, first, anna, generation, rbac.Change{Operation: rbac.AddMember, Principal: olga})
	generation = apply(t, ctx, first, anna, generation, rbac.Change{Operation: rbac.CreateRole, Role: rbac.Role{
		ID: "editor", Name: "Editor", Permissions: []string{"team.read", "team.update"},
	}})
	generation = apply(t, ctx, first, anna, generation, rbac.Change{Operation: rbac.AssignRole, Assignment: rbac.Assignment{
		Principal: olga, RoleID: "editor", Scope: teamA,
	}})
	snapshot := read(t, ctx, second)
	inTransaction, err := db.TransactionValue(connection.Context(ctx), first.LoadInTransaction)
	if err != nil || !reflect.DeepEqual(inTransaction, snapshot) {
		t.Fatalf("transaction snapshot = %+v, %v, want %+v", inTransaction, err, snapshot)
	}
	if _, err := db.TransactionValue(connection.Context(ctx), second.LoadInTransaction); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("other pool's transaction: %v", err)
	}
	index, err := rbac.NewIndex(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != generation || !index.Allows(olga, "team.update", teamA) ||
		index.Allows(olga, "team.update", teamB) || index.Allows(olga, "team.update") {
		t.Fatalf("scoped grant: %+v", snapshot)
	}

	_, err = first.Apply(ctx, anna, rbac.Change{
		ExpectedGeneration: generation, Operation: rbac.CreateRole,
		Role: rbac.Role{ID: "editor", Name: "Different role", Permissions: []string{rbac.AccessManage}},
	})
	if !errors.Is(err, rbac.ErrRoleExists) {
		t.Fatalf("duplicate role: %v", err)
	}
	if after := read(t, ctx, second); !reflect.DeepEqual(after, snapshot) {
		t.Fatalf("duplicate create changed the catalogue: before=%+v after=%+v", snapshot, after)
	}

	generation = assertCoherentSnapshots(t, ctx, first, second, anna, generation)

	const managers = "managers"
	generation = apply(t, ctx, first, anna, generation, rbac.Change{Operation: rbac.PutRole, Role: rbac.Role{
		ID: managers, Name: "Global managers", Permissions: []string{rbac.AccessManage},
	}})
	generation = apply(t, ctx, first, anna, generation, rbac.Change{Operation: rbac.AssignRole, Assignment: rbac.Assignment{
		Principal: olga, RoleID: managers,
	}})
	assertConcurrentRemoval(t, first, second, anna, olga, generation)
}

func openStore(t *testing.T, url string, driver db.Driver) (writer, reader *rbacsql.Store, connection *db.DB) {
	t.Helper()

	first, err := db.Open(db.Config{URL: url}, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })

	migrations := rbacsql.Migrations()
	for i, migration := range migrations {
		migrations[i].Run = func(ctx context.Context) error { return migration.Run(panelstore.WithPrefix(ctx, prefix)) }
	}
	migrator := db.Migrator{DB: first, Migrations: migrations}
	if _, err := migrator.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}

	second, err := db.Open(db.Config{URL: url}, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	return rbacsql.New(prefix, first), rbacsql.New(prefix, second), first
}

func read(t *testing.T, ctx context.Context, store *rbacsql.Store) rbac.Snapshot {
	t.Helper()
	snapshot, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func apply(t *testing.T, ctx context.Context, store *rbacsql.Store, in panel.Principal, at uint64, change rbac.Change) uint64 {
	t.Helper()
	change.ExpectedGeneration = at
	generation, err := store.Apply(ctx, in, change)
	if generation != at+1 || err != nil {
		t.Fatalf("apply %s: generation=%d err=%v", change.Operation, generation, err)
	}
	return generation
}

func assertConcurrentRemoval(
	t *testing.T, first, second *rbacsql.Store, anna, olga panel.Principal, generation uint64,
) {
	t.Helper()

	ctx := t.Context()
	people := []struct {
		store *rbacsql.Store
		who   panel.Principal
	}{{first, anna}, {second, olga}}

	var group sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, len(people))
	for i, person := range people {
		group.Go(func() {
			<-start
			_, errs[i] = person.store.Apply(ctx, person.who, rbac.Change{
				ExpectedGeneration: generation, Operation: rbac.RemoveMember, Principal: person.who,
			})
		})
	}
	close(start)
	group.Wait()

	var conflicted, committed int
	for i, err := range errs {
		if err == nil {
			committed++
			continue
		}
		if !errors.Is(err, rbac.ErrConflict) {
			t.Fatalf("concurrent edit %d: %v", i, err)
		}
		conflicted++
		who := people[i].who
		if _, err := first.Apply(ctx, who, rbac.Change{
			ExpectedGeneration: generation + 1, Operation: rbac.RemoveMember, Principal: who,
		}); !errors.Is(err, rbac.ErrLastManager) {
			t.Fatalf("last manager removal: %v", err)
		}
	}
	snapshot := read(t, ctx, first)
	if committed != 1 || conflicted != 1 || snapshot.Generation != generation+1 || len(snapshot.Members) != 1 {
		t.Fatalf("concurrent outcome: committed=%d conflicted=%d snapshot=%+v", committed, conflicted, snapshot)
	}
}
