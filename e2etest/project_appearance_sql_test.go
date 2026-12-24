package e2etest_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/appearance"
)

func TestProjectAppearanceSQLDialects(t *testing.T) {
	t.Parallel()
	for _, target := range []struct {
		name   string
		driver db.Driver
		env    string
	}{
		{"sqlite", nil, ""},
		{"postgres", postgres.Driver, "FLINT_TEST_POSTGRES_URL"},
		{"mysql", mysql.Driver, "FLINT_TEST_MYSQL_URL"},
	} {
		t.Run(target.name, func(t *testing.T) {
			t.Parallel()
			checkProjectAppearanceSQL(t, target.name, target.driver, target.env)
		})
	}
}

func checkProjectAppearanceSQL(t *testing.T, name string, driver db.Driver, envKey string) {
	t.Helper()
	allow := func(context.Context, flint.Principal) error { return nil }
	panel := flint.New(flint.Config{Authorize: allow}, flint.ProjectAppearance(allow))
	options := appearanceAppOptions(t, panel, "appear_sql_")
	if envKey != "" {
		dsn := os.Getenv(envKey)
		if dsn == "" {
			t.Skip("set " + envKey + " to a disposable empty database")
		}
		options.Drivers = []db.Driver{driver}
		options.Env = options.Env.With(map[string]string{"DATABASE_URL": dsn})
	}
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "e2e", Subject: "owner"})

	initial, err := panel.Appearance().Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	next := initial
	next.Palette = "graphite"
	if next.Palette == initial.Palette {
		next.Palette = "ocean"
	}
	saved, err := panel.Appearance().Save(ctx, next)
	if err != nil || !saved.Changed || saved.Project.Palette != next.Palette {
		t.Fatalf("save appearance on %s: %+v, %v", name, saved, err)
	}
	if _, err := panel.Appearance().Save(ctx, initial); err == nil {
		t.Fatalf("stale save on %s succeeded", name)
	} else if _, ok := errors.AsType[*appearance.ConflictError](err); !ok {
		t.Fatalf("stale save on %s: got %v, want *appearance.ConflictError", name, err)
	}
	if name == "mysql" {
		checkMySQLAppearanceSnapshotConflict(t, ctx, panel)
	}
}

func checkMySQLAppearanceSnapshotConflict(t *testing.T, ctx context.Context, panel *flint.Panel) {
	t.Helper()
	var committed appearance.Project
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		snapshot, err := panel.Appearance().Read(txCtx)
		if err != nil {
			return err
		}
		winner := snapshot
		winner.Palette = "ocean"
		if winner.Palette == snapshot.Palette {
			winner.Palette = "graphite"
		}
		outcome, err := panel.Appearance().Save(ctx, winner)
		if err != nil {
			return err
		}
		committed = outcome.Project
		_, err = panel.Appearance().Save(txCtx, snapshot)
		return err
	})
	conflict, ok := errors.AsType[*appearance.ConflictError](err)
	if !ok || conflict.Current.Revision != committed.Revision || conflict.Current.Palette != committed.Palette {
		t.Fatalf("save from stale transaction snapshot: got %v, want conflict with %+v", err, committed)
	}
}
