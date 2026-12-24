package e2etest_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

const (
	executionRows = "fixture_import_executions"
	recoveryCode  = "reconciling"
)

func newBusinessQueue(t *testing.T) (*connectedImport, *queuedImportFixture) {
	t.Helper()
	f := connectedFixture(t, sqlite.Driver, "", crypt.GenerateKey(crypt.AES256CBC), "", true)
	return f, &queuedImportFixture{historyFixture: f.historyFixture}
}

func TestQueuedBusinessImport(t *testing.T) {
	t.Parallel()
	for _, backend := range []struct {
		name, engine string
		driver       db.Driver
		mixed        bool
	}{
		{"SQLITE", "SQLITE", sqlite.Driver, false},
		{"POSTGRES", "POSTGRES", postgres.Driver, false},
		{"MYSQL", "MYSQL", mysql.Driver, false},
		{"SQLITE_POSTGRES", "POSTGRES", postgres.Driver, true},
		{"SQLITE_MYSQL", "MYSQL", mysql.Driver, true},
	} {
		t.Run(backend.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv("FLINT_TEST_BACKGROUND_IMPORT_" + backend.engine + "_URL")
			panelDSN := os.Getenv("FLINT_TEST_IMPORT_PANEL_" + backend.engine + "_URL")
			if backend.mixed {
				dsn, panelDSN = os.Getenv("FLINT_TEST_IMPORT_MIXED_"+backend.engine+"_URL"), ""
			}
			if backend.driver != sqlite.Driver && (dsn == "" || !backend.mixed && panelDSN == "") {
				t.Skip("set the two disposable queued import databases")
			}
			f := connectedFixture(t, backend.driver, dsn, crypt.GenerateKey(crypt.AES256CBC), panelDSN, true)
			verifyBusinessImport(t, f)
		})
	}
}

func verifyBusinessImport(t *testing.T, f *connectedImport) {
	t.Helper()
	queued := queuedImportFixture{historyFixture: f.historyFixture}
	preview := queued.preview(t)
	apply := queued.submit(t, preview)
	if duplicate := queued.submit(t, preview); duplicate != apply {
		t.Fatal("multiple successors")
	}
	op := queued.run(t, apply, flint.OperationReady)
	if op.Rows != 3 || op.Code != "" || !op.Unread {
		t.Fatalf("publication: %+v", op)
	}
	report, err := f.panel.Operations().ReadImportReport(f.actor(), apply)
	if err != nil || report.Created != 1 || report.Updated != 1 || report.Unchanged != 1 {
		t.Fatalf("report: %+v, %v", report, err)
	}
	f.client.WithHeader("Accept", "application/json").Get("/manage/operations/" + apply + "/report").AssertOK()
	for _, partition := range []string{"", "south"} {
		ctx := panelstore.WithPartition(f.actor(), partition)
		if _, err = f.panel.Operations().ReadImportReport(ctx, apply); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("accepted an unresolved or conflicting partition %q: %v", partition, err)
		}
	}
	if err := (flint.BackgroundJob{ID: apply}).Handle(f.client.Context()); err != nil {
		t.Fatal(err)
	}
	writer := f.conn.Writer().Context(f.actor())
	n, err := db.Table(executionRows).WhereEq("state", "committed").WhereGt("ack_at", 0).Count(writer)
	if err != nil || n != 1 {
		t.Fatalf("ack: %d %v", n, err)
	}
	f.assertCommitted(t, audit.API)
	execConnectionFixture(t, f.actor(), "DELETE FROM import_staff")
	if _, err = f.panel.Operations().ReadImportReport(f.actor(), apply); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("report after revocation: %v", err)
	}
}

func TestBusinessImportLateSourceLoss(t *testing.T) {
	for _, mode := range []string{"missing", "corrupt", "oversized", "offline"} {
		t.Run(mode, func(t *testing.T) {
			f, q := newBusinessQueue(t)
			id := q.submit(t, q.preview(t))
			q.run(t, id, flint.OperationReady)
			ctx := f.actor()
			obj, err := db.Table("fixture_op_objects").Select("id").First[struct{ ID string }](ctx)
			if err != nil {
				t.Fatal(err)
			}
			path := "flint-operations/fixture_operations/" + obj.ID + "/data"
			disk := storage.From(ctx).Disk("local")
			switch mode {
			case "missing":
				err = disk.Delete(ctx, path)
			case "corrupt":
				err = disk.Put(ctx, path, []byte(strings.Replace(applyFile, "99", "98", 1)))
			case "oversized":
				err = disk.Put(ctx, path, []byte(applyFile+"X"))
			case "offline":
				execConnectionFixture(t, ctx, "UPDATE fixture_op_objects SET backend='unavailable'")
			}
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.panel.Operations().ReadImportReport(ctx, id)
			if mode == "offline" {
				if err == nil || errors.Is(err, flint.ErrOperationExpired) {
					t.Fatalf("temporary storage error: %v", err)
				}
				execConnectionFixture(t, ctx, "UPDATE fixture_op_objects SET backend='local'")
				if _, err = f.panel.Operations().ReadImportReport(ctx, id); err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, flint.ErrOperationExpired) {
				t.Fatalf("source loss: %v", err)
			}
			op, err := f.panel.Operations().Read(ctx, id)
			if err != nil || op.Code != "applied_report_unavailable" || op.Status != flint.OperationReady || op.Rows != 3 {
				t.Fatalf("lost applied outcome: %+v, %v", op, err)
			}
			f.client.Get("/manage/operations/" + id).AssertOK().AssertDontSee("reportUrl")
			f.assertCommitted(t, audit.API)
		})
	}
}

func TestBusinessImportPublicationRecovery(t *testing.T) {
	for _, mode := range []string{"replay", "revoked", "expired", "missing_source"} {
		t.Run(mode, func(t *testing.T) {
			f, q := newBusinessQueue(t)
			id := q.submit(t, q.preview(t))
			execConnectionFixture(t, f.actor(),
				"CREATE TRIGGER reject_ready BEFORE UPDATE OF status ON fixture_operations "+
					"WHEN NEW.kind='import.apply' AND NEW.status='ready' BEGIN SELECT RAISE(ABORT, 'stop'); END")
			op := q.run(t, id, flint.OperationRunning)
			if op.Code != recoveryCode || op.Unread {
				t.Fatalf("recovery: %+v", op)
			}
			f.assertCommitted(t, audit.API)
			execConnectionFixture(t, f.actor(), "DROP TRIGGER reject_ready")
			status, code := flint.OperationReady, ""
			switch mode {
			case "revoked":
				execConnectionFixture(t, f.actor(), "DELETE FROM import_staff")
			case "missing_source":
				execConnectionFixture(t, f.actor(), "DELETE FROM fixture_op_objects")
				code = "applied_report_unavailable"
			case "expired":
				f.client.Travel(8 * 24 * time.Hour)
				status, code = flint.OperationExpired, "applied_report_expired"
			}
			f.client.Travel(2 * time.Minute)
			if err := f.client.Tick("flint.operations"); err != nil {
				t.Fatal(err)
			}
			op = q.run(t, id, status)
			if op.Code != code || op.Rows != 3 {
				t.Fatalf("result: %+v", op)
			}
			_, err := f.panel.Operations().ReadImportReport(f.actor(), id)
			if (err == nil) != (mode == "replay") {
				t.Fatalf("unexpected report availability %s: %v", mode, err)
			}
			writer := f.conn.Writer().Context(f.actor())
			assertConnectionCount(t, writer, "connection_events", 2)
			assertConnectionCount(t, writer, "audit_events", 2)
			assertConnectionCount(t, writer, "audit_versions", 2)
		})
	}
}

func TestBusinessImportClosesWithoutWrites(t *testing.T) {
	for _, mode := range []string{"hook", "revoked", "expired", "partition"} {
		t.Run(mode, func(t *testing.T) {
			f, q := newBusinessQueue(t)
			id := q.submit(t, q.preview(t))
			switch mode {
			case "hook":
				f.failHook = true
			case "revoked":
				execConnectionFixture(t, f.actor(), "DELETE FROM import_staff")
			case "expired":
				f.client.Travel(16 * time.Minute)
			case "partition":
				f.tenant.current = "south"
			}
			f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
			f.tenant.current = "north"
			op, err := f.panel.Operations().Read(f.actor(), id)
			if err != nil || op.Status != flint.OperationFailed {
				t.Fatalf("rejection %+v %v", op, err)
			}
			f.assertUnchanged(t)
			n, err := db.Table(executionRows).WhereEq("state", "closed").Count(f.conn.Writer().Context(f.actor()))
			if err != nil || n != 1 {
				t.Fatalf("missing fence: %d %v", n, err)
			}
		})
	}
}

func TestBusinessImportWriterDrift(t *testing.T) {
	f, q := newBusinessQueue(t)
	id := q.submit(t, q.preview(t))
	writer := f.conn.Writer().Context(f.actor())
	execConnectionFixture(t, writer, "UPDATE fixture_import_store SET store_id='other'")
	for attempt := range 4 {
		op := q.run(t, id, flint.OperationRunning)
		if op.Code != recoveryCode || op.Attempt != attempt+1 {
			t.Fatalf("mismatched writer %+v", op)
		}
		f.client.Travel(2 * time.Hour)
		if err := f.client.Tick("flint.operations"); err != nil {
			t.Fatal(err)
		}
	}
	f.assertUnchanged(t)
	assertConnectionCount(t, writer, executionRows, 0)
	execConnectionFixture(t, writer, "ALTER TABLE fixture_import_executions RENAME TO missing_executions")
	f.assertDoctorMissing(t, executionRows)
}

// A failure to acknowledge the already published result belongs to maintenance.
// The original worker should still be able to dispatch pending notifications.
func TestBusinessImportLostAcknowledgement(t *testing.T) {
	f, q := newBusinessQueue(t)
	id := q.submit(t, q.preview(t))
	writer := f.conn.Writer().Context(f.actor())
	execConnectionFixture(t, writer, "CREATE TRIGGER reject_ack BEFORE UPDATE OF ack_at ON fixture_import_executions "+
		"WHEN NEW.ack_at>0 BEGIN SELECT RAISE(ABORT, 'stop'); END")
	if err := (flint.BackgroundJob{ID: id}).Handle(f.client.Context()); err != nil {
		t.Fatal(err)
	}
	op, err := f.panel.Operations().Read(f.actor(), id)
	if err != nil || op.Status != flint.OperationReady {
		t.Fatalf("publication lost: %+v, %v", op, err)
	}
	pending := db.Table("fixture_operations").WhereEq("id", id).WhereGt("exec_ack", 0)
	if ok, err := pending.Exists(f.actor()); err != nil || !ok {
		t.Fatalf("ack retry missing: %v", err)
	}
	execConnectionFixture(t, writer, "DROP TRIGGER reject_ack")
	f.client.Travel(time.Minute)
	if err := f.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
	if ok, err := pending.Exists(f.actor()); err != nil || ok {
		t.Fatalf("pending ack after tick: %v", err)
	}
	f.assertCommitted(t, audit.API)
}
