package rbacsql_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func TestSnapshotUsesPrimary(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	writerURL := os.Getenv("FLINT_TEST_RBAC_PRIMARY_URL")
	staleURL := os.Getenv("FLINT_TEST_RBAC_STALE_URL")
	if writerURL == "" || staleURL == "" {
		t.Skip("set FLINT_TEST_RBAC_PRIMARY_URL and FLINT_TEST_RBAC_STALE_URL to separate disposable PostgreSQL databases")
	}

	ctx := t.Context()
	writer, _, _ := openStore(t, writerURL, postgres.Driver)
	stale, _, _ := openStore(t, staleURL, postgres.Driver)
	anna := panel.Principal{Namespace: panel.LaravelNamespace, Subject: "42"}
	if generation, err := writer.Bootstrap(ctx, anna); generation != 1 || err != nil {
		t.Fatalf("bootstrap writer only: generation=%d err=%v", generation, err)
	}

	connection, err := db.Open(db.Config{
		URL: staleURL, WriteURL: writerURL, ReadHosts: []string{staleURL},
	}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })

	const query = "SELECT generation FROM " + prefix + "rbac_gen"
	var routed uint64
	if err := connection.SelectOneInto(ctx, &routed, query); err != nil || routed != 0 {
		t.Fatalf("ordinary Laravel read should see stale data: generation=%d err=%v", routed, err)
	}

	snapshot := read(t, ctx, rbacsql.New(prefix, connection))
	if snapshot.Generation != 1 || len(snapshot.Members) != 1 || snapshot.Members[0] != anna {
		t.Fatalf("snapshot did not read primary: %+v", snapshot)
	}
	if observed := read(t, ctx, stale); observed.Generation != 0 {
		t.Fatalf("stale fixture changed: %+v", observed)
	}
}

func assertCoherentSnapshots(
	t *testing.T, ctx context.Context, writer, reader *rbacsql.Store, actor panel.Principal, generation uint64,
) uint64 {
	t.Helper()

	const iterations = 20
	readErrors := make(chan error, 1)
	go func() {
		for range iterations {
			snapshot, err := reader.Load(ctx)
			if err != nil {
				readErrors <- err
				return
			}
			if err := checkCoherentVersion(snapshot, generation); err != nil {
				readErrors <- err
				return
			}
		}
		readErrors <- nil
	}()

	next := generation
	for i := range iterations {
		next = apply(t, ctx, writer, actor, next, rbac.Change{
			Operation: rbac.PutRole,
			Role: rbac.Role{ID: "editor", Name: fmt.Sprintf("Revision %d", i+1), Permissions: []string{
				fmt.Sprintf("team.read%d", i+1),
			}},
		})
	}

	if err := <-readErrors; err != nil {
		t.Fatal(err)
	}
	return next
}

func checkCoherentVersion(snapshot rbac.Snapshot, previous uint64) error {
	if _, err := rbac.NewIndex(snapshot); err != nil {
		return err
	}
	if snapshot.Generation == previous {
		return nil
	}
	revision := snapshot.Generation - previous
	for _, role := range snapshot.Roles {
		if role.ID != "editor" {
			continue
		}
		if role.Name == fmt.Sprintf("Revision %d", revision) &&
			len(role.Permissions) == 1 && role.Permissions[0] == fmt.Sprintf("team.read%d", revision) {
			return nil
		}
	}
	return fmt.Errorf("snapshot generation and role data disagree: %+v", snapshot)
}
