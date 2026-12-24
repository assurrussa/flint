package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
)

func queuedReplicaFixture(t *testing.T, scope operations.Scope) (historyFixture, context.Context) {
	t.Helper()
	url := "sqlite://" + filepath.Join(t.TempDir(), "replica.sqlite")
	replica, err := db.Open(db.Config{URL: url}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = replica.Close() })
	cfg := flint.Config{
		BasePath: "/manage",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			active, err := db.Table("login_sessions").WhereEq("id", 1).Exists(r.Context())
			return flint.Principal{Namespace: "staff", Subject: "staff"}, active, err
		},
		Authorize: func(ctx context.Context, _ flint.Principal) error {
			ok, err := db.Table("current_staff").WhereEq("id", 1).Exists(ctx)
			if err != nil {
				return err
			}
			if !ok {
				return resource.ErrForbidden
			}
			return nil
		},
	}
	def, opts := reportDefinition(10_000, nil, func(context.Context) error { return nil })
	opts.Export.AllowQueue()
	p := flint.New(cfg, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))),
		operations.Module(operations.Config{Connection: "database", Scope: scope}))
	app := appearanceAppOptions(t, p, "replica_")
	app.Env = app.Env.With(map[string]string{
		"DB_READ_HOSTS": url, "DB_STICKY": "false", "QUEUE_CONNECTION": "database",
	})
	app.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: t.TempDir()}
	}
	app.Migrations = []db.Migration{{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables}}
	h := historyFixture{client: laraveltest.New(t, app), panel: p}
	h.client.Command("migrate --force").AssertSuccessful()
	reader := replica.Context(h.actor())
	for _, ctx := range []context.Context{reader, db.Writer(h.actor())} {
		seedReports(t, ctx)
		for _, query := range []string{
			"CREATE TABLE current_staff (id INTEGER PRIMARY KEY)",
			"INSERT INTO current_staff (id) VALUES (1)",
			"CREATE TABLE login_sessions (id INTEGER PRIMARY KEY)",
			"INSERT INTO login_sessions (id) VALUES (1)",
		} {
			if _, err := db.Exec(ctx, query); err != nil {
				t.Fatal(err)
			}
		}
	}
	return h, reader
}

func queueReplicaExport(t *testing.T, h historyFixture, key string) string {
	t.Helper()
	op, err := h.panel.Operations().QueueExport(db.TrackWrites(h.actor()), exportKey, operations.QueueExportRequest{
		IdempotencyKey: key, Request: operations.ExportRequest{Format: excel.CSV, RecordIDs: []string{"1"}},
	})
	if err != nil || op.Status != operations.Queued {
		t.Fatalf("queue: %+v, %v", op, err)
	}
	return op.ID
}

func TestBackgroundSessionCheckedBeforePrincipalResolution(t *testing.T) {
	t.Parallel()
	h, _ := queuedReplicaFixture(t, nil)
	id := queueReplicaExport(t, h, "session")
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if _, err := db.Exec(h.actor(), "DELETE FROM login_sessions"); err != nil {
		t.Fatal(err)
	}
	if active, err := db.Table("login_sessions").Exists(db.TrackWrites(h.actor())); err != nil || !active {
		t.Fatalf("missing stale session on replica: %v", err)
	}
	for _, path := range []string{"/manage/operations", "/manage/operations/" + id, "/manage/operations/" + id + "/download"} {
		h.client.GetJSON(path).AssertStatus(http.StatusUnauthorized).AssertHeaderMissing("Content-Disposition")
	}
	h.client.WithHeader("Accept", "application/json").WithHeader("Idempotency-Key", "session-revoked").
		Post(exportPath+"/queue", url.Values{"format": {"csv"}}).AssertStatus(http.StatusUnauthorized)
}

type replicaPartition struct{ reportTenant }

func (p *replicaPartition) Current(ctx context.Context, actor flint.Principal) (string, error) {
	ok, err := db.Table("current_staff").WhereEq("id", 2).Exists(ctx)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", resource.ErrForbidden
	}
	return p.reportTenant.Current(ctx, actor)
}

func TestBackgroundScopeReadsDoNotPinResourceList(t *testing.T) {
	t.Parallel()
	h, _ := queuedReplicaFixture(t, &replicaPartition{reportTenant{current: "north"}})
	for _, query := range []string{
		"INSERT INTO current_staff (id) VALUES (2)",
		"UPDATE history_products SET name='Writer only' WHERE id=1",
	} {
		if _, err := db.Exec(h.actor(), query); err != nil {
			t.Fatal(err)
		}
	}
	id := queueReplicaExport(t, h, "partition")
	h.client.Get("/manage/operations").AssertOK().AssertSee(id)
	// Only scope resolution and operation counts need the primary on this page.
	h.client.Get("/manage/reports").AssertOK().AssertSee("operationCenter").AssertSee("One").AssertDontSee("Writer only")
}

func TestQueuedExportChecksStaffOnWriter(t *testing.T) {
	t.Parallel()
	h, _ := queuedReplicaFixture(t, nil)
	ready := queueReplicaExport(t, h, "ready")
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	path := "/manage/operations/" + ready + "/download"
	h.client.Get(path).AssertOK().AssertSee("1,One,10")
	pending := queueReplicaExport(t, h, "pending")
	revokeStaffOnWriter(t, h)

	req := operations.QueueExportRequest{IdempotencyKey: "revoked", Request: operations.ExportRequest{Format: excel.CSV}}
	if _, err := h.panel.Operations().QueueExport(
		db.TrackWrites(h.actor()), exportKey, req,
	); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("admission with stale grant: %v", err)
	}
	h.client.WithHeader("Idempotency-Key", "revoked").Post(exportPath+"/queue", url.Values{"format": {"csv"}}).
		AssertStatus(http.StatusForbidden)
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if file, err := h.panel.Operations().OpenExport(
		db.TrackWrites(h.actor()), ready,
	); file != nil || !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("download with stale grant: %v, %v", file, err)
	}
	h.client.GetJSON(path).AssertStatus(http.StatusForbidden).AssertHeaderMissing("Content-Disposition")

	// Restore staff access to read the outcome of the job that ran while revoked.
	if _, err := db.Exec(h.actor(), "INSERT INTO current_staff (id) VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	op, err := h.panel.Operations().Read(db.TrackWrites(h.actor()), pending)
	if err != nil || op.Status != operations.Failed || op.Code != "forbidden" || op.Rows != 0 {
		t.Fatalf("worker with stale grant: %+v, %v", op, err)
	}
}

func TestQueuedExportChecksValuesOnWriter(t *testing.T) {
	t.Parallel()
	h, replica := queuedReplicaFixture(t, nil)
	id := queueReplicaExport(t, h, "prices")
	path := "/manage/operations/" + id + "/download"
	update := func(ctx context.Context, price int) {
		t.Helper()
		if n, err := db.Table("history_products").WhereEq("id", 1).Update(ctx, db.Values{"price": price}); err != nil || n != 1 {
			t.Fatalf("update price: %d, %v", n, err)
		}
	}
	assertReplica := func(price int) {
		t.Helper()
		q := db.Table("history_products").WhereEq("id", 1).WhereEq("price", price)
		if ok, err := q.Exists(db.TrackWrites(h.actor())); err != nil || !ok {
			t.Fatalf("expected stale replica price %d: %v", price, err)
		}
	}
	update(db.Writer(h.actor()), 99)
	assertReplica(10)
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	h.client.Get(path).AssertOK().AssertSee("1,One,99").AssertDontSee("1,One,10")

	// The replica catches up only as far as the published file.
	update(replica, 99)
	update(db.Writer(h.actor()), 100)
	assertReplica(99)
	h.client.GetJSON(path).AssertStatus(http.StatusConflict).AssertJSONPath("code", "export_stale").
		AssertHeaderMissing("Content-Disposition")
}
