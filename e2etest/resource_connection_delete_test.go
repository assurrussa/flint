package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type connectedTrashRow struct {
	ID        int64
	Name      string
	Revision  int64
	DeletedAt *time.Time
}

func (connectedTrashRow) TableName() string { return "connected_trash_rows" }

type connectedDeleteFixture struct {
	business, panel *db.DB
	deny            resource.Operation
	rollback        bool
	wrongScope      bool
}

func (f *connectedDeleteFixture) options() flint.ModelOptions[connectedTrashRow] {
	return flint.ModelOptions[connectedTrashRow]{
		Connection: f.business,
		Scope: func(_ context.Context, q *model.Builder[connectedTrashRow]) *model.Builder[connectedTrashRow] {
			if f.wrongScope {
				return q.On(f.panel)
			}
			return q.On(f.business).WhereEq("id", 1)
		},
		Authorize: func(ctx context.Context, operation resource.Operation, _ *connectedTrashRow) error {
			if operation == f.deny {
				return resource.ErrForbidden
			}
			actor, _ := flint.PrincipalFrom(ctx)
			return connectionStaff(ctx, actor)
		},
		AfterWrite: func(ctx context.Context, op resource.Operation, row connectedTrashRow) error {
			if !db.InTransaction(ctx) || db.From(ctx).Pool() != f.business.Pool() {
				return errors.New("delete hook did not run in business transaction")
			}
			if _, err := db.Exec(ctx, "INSERT INTO delete_events (record_id, event_kind) VALUES (?, ?)", row.ID, string(op)); err != nil {
				return err
			}
			if f.rollback {
				return errors.New("delete hook requested rollback")
			}
			return nil
		},
	}
}

func connectedDeleteDefinition(key string, soft bool) flint.Resource[connectedTrashRow] {
	return flint.Resource[connectedTrashRow]{
		Key: key, Title: key, SoftDelete: soft,
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields:      []flint.Field{fields.Text("name", "Name")},
	}
}

func TestResourceConnectionDeleteRestore(t *testing.T) {
	for _, backend := range []struct {
		name, variable string
		driver         db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_RESOURCE_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_RESOURCE_MYSQL_URL", mysql.Driver},
	} {
		t.Run(backend.name, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "business.sqlite")
			if backend.variable != "" {
				dsn = os.Getenv(backend.variable)
				if dsn == "" {
					t.Skip("set " + backend.variable + " to a disposable database")
				}
			}
			business := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{backend.driver}},
				laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
			checkConnectedDeleteRestore(t, business)
		})
	}
}

func checkConnectedDeleteRestore(t *testing.T, businessApp *laraveltest.Client) {
	t.Helper()
	business := businessApp.Context()
	f := &connectedDeleteFixture{business: db.From(business)}
	soft := flint.Model(connectedDeleteDefinition("trash", true).WithOptions(f.options()))
	hardOptions := f.options()
	hardOptions.Delete = model.Delete[connectedTrashRow]
	hard := flint.Model(connectedDeleteDefinition("permanent", false).WithOptions(hardOptions))
	panel := flint.New(flint.Config{Authorize: connectionStaff}, flint.CRUD(soft, hard))
	options := appearanceAppOptions(t, panel, "fixture_")
	options.Env = options.Env.With(map[string]string{"SESSION_DRIVER": "memory"})
	app := laraveltest.New(t, options)
	f.panel = db.From(app.Context())
	for _, ctx := range []context.Context{business, app.Context()} {
		if err := schema.Create(ctx, "connected_trash_rows", func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
			table.BigInteger("revision")
			table.SoftDeletes()
		}); err != nil {
			t.Fatal(err)
		}
	}
	execConnectionFixture(t, app.Context(),
		"INSERT INTO connected_trash_rows (id, name, revision) VALUES (1, 'panel sentinel', 1)",
		"CREATE TABLE connection_staff (subject TEXT PRIMARY KEY)",
		"INSERT INTO connection_staff VALUES ('42')")
	execConnectionFixture(t, business,
		"INSERT INTO connected_trash_rows (id, name, revision) VALUES (1, 'business', 1), (2, 'hidden', 1)",
		"CREATE TABLE delete_events (record_id INTEGER NOT NULL, event_kind VARCHAR(20) NOT NULL)")
	operator := exampleUser("42")
	staff := app.ActingAs(&operator)
	checkTrashRequests(t, f, staff)
	assertConnectionCount(t, business, "delete_events", 3)
	assertConnectionCount(t, business, "connected_trash_rows", 1)
	row, err := model.Query[connectedTrashRow]().Find(app.Context(), 1)
	if err != nil || row.Revision != 1 || row.DeletedAt != nil || row.Name != "panel sentinel" {
		t.Fatalf("panel sentinel changed: %+v, %v", row, err)
	}
}

func checkTrashRequests(t *testing.T, f *connectedDeleteFixture, staff *laraveltest.Client) {
	t.Helper()
	const (
		list      = "/admin/trash"
		row       = list + "/1"
		restore   = row + "/restore"
		permanent = "/admin/permanent/1"
	)
	rev := func(value string) map[string]string { return map[string]string{"revision": value} }
	staff.Get(list).AssertOK().AssertProp("rows.0.deleteUrl", row).AssertPropMissing("bulkTrashUrl")
	staff.DeleteJSON(list+"/2", rev("1")).AssertStatus(http.StatusNotFound)
	f.deny = resource.Delete
	staff.DeleteJSON(row, rev("1")).AssertStatus(http.StatusForbidden)
	staff.DeleteJSON(permanent, rev("1")).AssertStatus(http.StatusForbidden)
	f.deny = ""
	f.wrongScope = true
	staff.DeleteJSON(row, rev("1")).AssertStatus(http.StatusInternalServerError)
	staff.DeleteJSON(permanent, rev("1")).AssertStatus(http.StatusInternalServerError)
	f.wrongScope = false
	staff.DeleteJSON(row, rev("2")).AssertStatus(http.StatusConflict)
	f.rollback = true
	staff.DeleteJSON(row, rev("1")).AssertStatus(http.StatusInternalServerError)
	f.rollback = false
	staff.DeleteJSON(row, rev("1")).AssertOK()
	staff.Get(list).AssertOK().AssertProp("total", 0)
	staff.Get(list+"?filter.deleted=true").AssertOK().AssertProp("rows.0.restoreUrl", restore).
		AssertProp("rows.0.revision", "2").AssertPropMissing("bulkRestoreUrl")
	f.deny = resource.Restore
	staff.PatchJSON(restore, rev("2")).AssertStatus(http.StatusForbidden)
	f.deny = ""
	staff.PatchJSON(restore, rev("1")).AssertStatus(http.StatusConflict)
	f.rollback = true
	staff.PatchJSON(restore, rev("2")).AssertStatus(http.StatusInternalServerError)
	f.rollback = false
	staff.PatchJSON(restore, rev("2")).AssertOK()
	staff.Get(list).AssertOK().AssertProp("rows.0.revision", "3")
	staff.DeleteJSON(permanent, rev("1")).AssertStatus(http.StatusConflict)
	f.rollback = true
	staff.DeleteJSON(permanent, rev("3")).AssertStatus(http.StatusInternalServerError)
	f.rollback = false
	staff.DeleteJSON(permanent, rev("3")).AssertOK()
	staff.Get(list).AssertOK().AssertProp("total", 0)
}

func TestResourceConnectionBatchDeleteAndRestore(t *testing.T) {
	businessApp := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "business-batch.sqlite")}))
	business := businessApp.Context()
	f := &connectedDeleteFixture{business: db.From(business)}
	opts := f.options()
	opts.Scope = func(_ context.Context, q *model.Builder[connectedTrashRow]) *model.Builder[connectedTrashRow] {
		return q.On(f.business)
	}
	def := connectedDeleteDefinition("trash-batch", true)
	def.BulkTrash, def.BulkRestore = true, true
	panel := flint.New(flint.Config{Authorize: connectionStaff}, flint.CRUD(flint.Model(def.WithOptions(opts))))
	options := appearanceAppOptions(t, panel, "fixture_")
	options.Env = options.Env.With(map[string]string{"SESSION_DRIVER": "memory"})
	app := laraveltest.New(t, options)
	f.panel = db.From(app.Context())
	for _, ctx := range []context.Context{business, app.Context()} {
		if err := schema.Create(ctx, "connected_trash_rows", func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
			table.BigInteger("revision")
			table.SoftDeletes()
		}); err != nil {
			t.Fatal(err)
		}
	}
	execConnectionFixture(t, app.Context(),
		"INSERT INTO connected_trash_rows (id, name, revision) VALUES (1, 'app-one', 1), (2, 'app-two', 1)",
		"CREATE TABLE connection_staff (subject TEXT PRIMARY KEY)",
		"INSERT INTO connection_staff VALUES ('42')",
	)
	execConnectionFixture(t, business,
		"INSERT INTO connected_trash_rows (id, name, revision) VALUES (1, 'biz-one', 1), (2, 'biz-two', 1)",
		"CREATE TABLE delete_events (record_id INTEGER NOT NULL, event_kind VARCHAR(20) NOT NULL)",
	)
	operator := exampleUser("42")
	staff := app.ActingAs(&operator)
	const list = "/admin/trash-batch"
	staff.Get(list).AssertOK().AssertProp("bulkTrashUrl", list+"/bulk-trash")
	staff.PostJSON(list+"/bulk-trash", map[string]any{
		"records": []resource.RevisionedID{{ID: "1", Revision: "1"}, {ID: "2", Revision: "1"}},
	}).AssertOK()
	staff.Get(list).AssertOK().AssertProp("total", 0)
	staff.Get(list+"?filter.deleted=true").AssertOK().AssertProp("total", 2).
		AssertProp("bulkRestoreUrl", list+"/bulk-restore")
	staff.PostJSON(list+"/bulk-restore", map[string]any{
		"records": []resource.RevisionedID{{ID: "1", Revision: "2"}, {ID: "2", Revision: "2"}},
	}).AssertOK()
	staff.Get(list).AssertOK().AssertProp("total", 2)
	assertConnectionCount(t, business, "delete_events", 4)
	// App DB rows with identical IDs 1..2 must remain untouched.
	for _, id := range []int64{1, 2} {
		row, findErr := model.Query[connectedTrashRow]().Find(app.Context(), id)
		if findErr != nil || row.Revision != 1 || row.DeletedAt != nil {
			t.Fatalf("app DB row %d was unexpectedly mutated: %+v, err=%v", id, row, findErr)
		}
	}
}
