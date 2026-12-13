//nolint:testpackage // Model a stale cleanup scan between the read and the conditional claim.
package flint

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
)

func cleanupFixture(t *testing.T) (context.Context, string) {
	t.Helper()
	root := t.TempDir()
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Configure: func(c *config.Config, _ *config.Env) {
			c.Filesystems.Disks["local"] = config.LocalDisk{Root: root}
		},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "cleanup.sqlite"),
	})).FreezeSecond()
	ctx := app.Context()
	if err := operationMigration().Run(ctx); err != nil {
		t.Fatal(err)
	}
	return ctx, root
}

func registerObject(t *testing.T, ctx context.Context, id, name string, expiry int64) operationObject {
	t.Helper()
	if err := objectTable(ctx).Insert(ctx, db.Values{
		"id": id, "disk": name, "backend": "local", opExpiry: expiry, opNext: expiry,
	}); err != nil {
		t.Fatal(err)
	}
	return operationObject{ID: id, Disk: name, Backend: "local", ExpiresAt: expiry, NextAt: expiry}
}

func TestBackgroundCleanupSkipsRenewedObject(t *testing.T) {
	ctx, _ := cleanupFixture(t)
	now := date.Now(ctx)
	expiry := now.Add(time.Minute).UnixMilli()
	source := registerObject(t, ctx, operationID(ctx), "local", expiry)
	disk := storage.From(ctx).Disk("local")
	path := operationPath(ctx, source.ID)
	if err := disk.Put(ctx, path, []byte("source")); err != nil {
		t.Fatal(err)
	}
	// A preview has just lent its source to a confirmed import. A concurrent
	// cleanup pass read the old deadline before the extension committed.
	if err := holdObject(ctx, source.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := source.cleanup(ctx, expiry); err != nil {
		t.Fatal(err)
	}
	if data, err := disk.GetWithLimit(ctx, path, 16); err != nil || string(data) != "source" {
		t.Fatalf("cleanup removed a renewed import source: %q, %v", data, err)
	}
}

func TestBackgroundCleanupRetriesWithoutBlockingOtherDisks(t *testing.T) {
	ctx, root := cleanupFixture(t)
	now := date.Now(ctx).UnixMilli()
	for range 100 {
		registerObject(t, ctx, operationID(ctx), "offline", now-1)
	}
	orphan := registerObject(t, ctx, operationID(ctx), "local", now)
	directory := filepath.Join(root, operationDirectory(ctx, orphan.ID))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	// Reproduce an interrupted local WriteStream before the atomic rename.
	if err := os.WriteFile(filepath.Join(directory, ".laravel-storage-incomplete"), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupObjects(ctx, now); err == nil {
		t.Fatal("expected the missing disk to be reported")
	}
	if err := cleanupObjects(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("incomplete local object still present: %v", err)
	}
	if n, err := objectTable(ctx).WhereEq(opExpiry, 0).WhereGt(opNext, now).Count(ctx); err != nil || n != 100 {
		t.Fatalf("lost retry markers: %d, %v", n, err)
	}
	if _, err := objectTable(ctx).Update(ctx, db.Values{"disk": "local"}); err != nil {
		t.Fatal(err)
	}
	if err := cleanupObjects(ctx, now+time.Hour.Milliseconds()); err != nil {
		t.Fatal(err)
	}
	if n, err := objectTable(ctx).Count(ctx); err != nil || n != 0 {
		t.Fatalf("cleanup after recovery: %d, %v", n, err)
	}
}

func TestBackgroundCleanupRejectsUnsafeDirectory(t *testing.T) {
	ctx, _ := cleanupFixture(t)
	now := date.Now(ctx).UnixMilli()
	neighbor := operationPath(ctx, operationID(ctx))
	disk := storage.From(ctx).Disk("local")
	if err := disk.Put(ctx, neighbor, []byte("safe")); err != nil {
		t.Fatal(err)
	}
	registerObject(t, ctx, ".", "local", now)
	if err := cleanupObjects(ctx, now); err == nil {
		t.Fatal("invalid registry key accepted for recursive cleanup")
	}
	if data, err := disk.GetWithLimit(ctx, neighbor, 16); err != nil || string(data) != "safe" {
		t.Fatalf("cleanup destroyed a sibling directory: %q, %v", data, err)
	}
}
