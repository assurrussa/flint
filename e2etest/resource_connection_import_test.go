package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	appconfig "go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flinthistory "github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type connectedImport struct {
	historyFixture
	conn      *db.DB
	tenant    reportTenant
	failHook  bool
	validated bool
}

func importStaff(ctx context.Context) error {
	ok, err := db.Table("import_staff").WhereEq("id", 1).Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return resource.ErrForbidden
	}
	return nil
}

func (f *connectedImport) validate(ctx context.Context, _ historyProduct) (validation.Errors, error) {
	if db.From(ctx).Pool() != f.conn.Pool() {
		return nil, errors.New("validator did not use the business connection")
	}
	if db.InTransaction(ctx) {
		f.validated = true
	}
	return nil, nil
}

func (f *connectedImport) write(ctx context.Context, _ resource.Operation, row historyProduct) error {
	if !db.InTransaction(ctx) || db.From(ctx).Pool() != f.conn.Pool() {
		return errors.New("hook did not use the business transaction")
	}
	if _, err := db.Exec(ctx, "INSERT INTO connection_events (record_id) VALUES (?)", row.ID); err != nil {
		return err
	}
	if f.failHook && row.Name == "New" {
		return resource.ErrForbidden
	}
	return nil
}

func newConnectedImport(t *testing.T, driver db.Driver, dsn, key string) *connectedImport {
	t.Helper()
	return connectedFixture(t, driver, dsn, key, "", false)
}

func connectedFixture(t *testing.T, driver db.Driver, dsn, key, panelDSN string, queued bool) *connectedImport {
	t.Helper()
	if dsn == "" {
		dsn = "sqlite://" + filepath.Join(t.TempDir(), "catalog.sqlite")
	}
	config := db.Config{URL: dsn}
	if driver == sqlite.Driver {
		config.ReadHosts = []string{"sqlite://" + filepath.Join(t.TempDir(), "empty-replica.sqlite")}
	}
	conn, err := db.Open(config, driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	f := &connectedImport{conn: conn}
	j := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	cfg := flint.Config{
		BasePath: "/manage", Journal: j,
		Authorize: func(context.Context, flint.Principal) error { return nil },
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "staff"}, true, nil
		},
	}
	def := flint.Resource[historyProduct]{
		Key: applyKey, Title: "Catalog", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable()),
		},
	}
	opts := modelOptions[historyProduct]{
		Connection: conn,
		Scope: func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
			return q.On(conn.Writer())
		},
		Authorize: func(ctx context.Context, _ resource.Operation, _ *historyProduct) error { return importStaff(ctx) },
		History:   flinthistory.For[historyProduct]().Fields("name", "price").TrackActions().ConnectionName("catalog"),
		Import: operations.Import[historyProduct]().Fields("name", "price").MatchBy("name").Unique("name").
			AllowCreate().AllowUpdate().AllowApply().Authorize(importStaff),
		ValidateCreate: f.validate, ValidateUpdate: f.validate, AfterWrite: f.write,
	}
	if queued {
		opts.Import.AllowQueue()
	}
	f.tenant.current = "north"
	p := flint.New(cfg, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))),
		operations.Module(operations.Config{Connection: "database", Scope: &f.tenant}))
	app := appearanceAppOptions(t, p, "fixture_")
	app.Env = app.Env.With(map[string]string{"APP_KEY": key})
	app.Migrations = j.Migrations()
	if queued {
		if panelDSN != "" {
			app.Drivers = []db.Driver{driver}
			app.Env = app.Env.With(map[string]string{"DATABASE_URL": panelDSN})
		}
		app.Env = app.Env.With(map[string]string{"QUEUE_CONNECTION": "database"})
		app.Configure = func(c *appconfig.Config, _ *appconfig.Env) {
			c.Filesystems.Disks["local"] = appconfig.LocalDisk{Root: t.TempDir()}
		}
		app.Migrations = append(app.Migrations, db.Migration{Name: "2026_12_01_120000_queue_tables", Run: queue.CreateTables})
	}
	c := laraveltest.New(t, app)
	if queued {
		c.FreezeSecond()
		c.Travel(time.Minute)
	}
	c.Command("migrate --force").AssertSuccessful()
	f.historyFixture = historyFixture{client: c, panel: p, journal: j}
	// Deliberately different catalogue on the panel, with overlapping ids and names.
	seedReports(t, f.actor())
	execConnectionFixture(t, f.actor(),
		"INSERT INTO history_products VALUES (4,33,7,'New','private','north')",
		"CREATE TABLE import_staff (id INTEGER PRIMARY KEY)", "INSERT INTO import_staff VALUES (1)")
	for _, table := range []string{"fixture_import_store", "fixture_import_results"} {
		if exists, err := schema.HasTable(f.actor(), table); err != nil || exists {
			t.Fatalf("unexpected panel table %s: %v", table, err)
		}
	}
	business := db.ReadFromWriter(conn.Context(f.actor()))
	// Even a complete journal does not make business imports ready.
	history := db.Migrator{DB: conn, Migrations: j.Migrations()}
	if _, err := history.Migrate(business); err != nil {
		t.Fatal(err)
	}
	f.assertDoctorMissing(t, "fixture_import_store")
	migrations := operations.ImportMigrations("fixture_")
	migrator := db.Migrator{DB: conn, Migrations: migrations}
	for _, want := range []int{len(migrations), 0} {
		if n, err := migrator.Migrate(business); err != nil || n != want {
			t.Fatalf("business migrations: applied %d, want %d: %v", n, want, err)
		}
	}
	if output := c.Command(importDoctor).AssertSuccessful().Stdout; !strings.Contains(output, "import."+applyKey) {
		t.Fatal("missing import diagnostic")
	}
	if err := schema.Create(business, "history_products", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("revision")
		table.BigInteger("price")
		table.String("name").Unique()
		table.String("secret")
		table.String("team")
	}); err != nil {
		t.Fatal(err)
	}
	execConnectionFixture(t, business,
		"INSERT INTO history_products (name,price,revision,secret,team) VALUES "+
			"('One',10,1,'private','north'),('Three',20,1,'secret','north')",
		"CREATE TABLE connection_events (record_id BIGINT NOT NULL)")
	return f
}

func TestResourceConnectionImport(t *testing.T) {
	t.Parallel()
	for _, backend := range []struct {
		name, variable string
		driver         db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_IMPORT_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_IMPORT_MYSQL_URL", mysql.Driver},
	} {
		t.Run(backend.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(backend.variable)
			if backend.variable != "" && dsn == "" {
				t.Skip("set " + backend.variable + " to a disposable database")
			}
			f := newConnectedImport(t, backend.driver, dsn, crypt.GenerateKey(crypt.AES256CBC))
			in := confirmFile(t, f.historyFixture, applyFile)
			f.assertUnchanged(t)
			f.checkRollback(t, in)
			f.validated = false
			report, err := f.panel.Records().ApplyImport(f.actor(), applyKey, in)
			if err != nil || report.Total != 3 || report.Created != 1 || report.Updated != 1 ||
				report.Unchanged != 1 || !f.validated {
				t.Fatalf("apply: %+v %v (validator in transaction: %v)", report, err, f.validated)
			}
			replay, err := f.panel.Records().ApplyImport(f.actor(), applyKey, in)
			if err != nil || !reflect.DeepEqual(report, replay) {
				t.Fatalf("replay: %+v %v", replay, err)
			}
			execConnectionFixture(t, f.actor(), "DELETE FROM import_staff")
			if _, err := f.panel.Records().ApplyImport(f.actor(), applyKey, in); !errors.Is(err, resource.ErrForbidden) {
				t.Fatalf("replay after panel permission revoked: %v", err)
			}
			f.assertCommitted(t, audit.API)
		})
	}
}

func (f *connectedImport) checkRollback(t *testing.T, in operations.ImportApplyRequest) {
	t.Helper()
	if err := db.Transaction(f.actor(), func(tx context.Context) error {
		_, err := f.panel.Records().ApplyImport(tx, applyKey, in)
		return err
	}); err == nil {
		t.Fatal("import joined a foreign transaction")
	}
	f.assertUnchanged(t)
	f.failHook = true
	if _, err := f.panel.Records().ApplyImport(f.actor(), applyKey, in); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("late hook failure: %v", err)
	}
	f.failHook = false
	f.assertUnchanged(t)
	business := db.ReadFromWriter(f.conn.Context(f.actor()))
	execConnectionFixture(t, business, "ALTER TABLE audit_versions RENAME TO hidden_versions")
	if _, err := f.panel.Records().ApplyImport(f.actor(), applyKey, in); err == nil {
		t.Fatal("import committed without snapshots")
	}
	execConnectionFixture(t, business, "ALTER TABLE hidden_versions RENAME TO audit_versions")
	f.assertUnchanged(t)
}

func (f *connectedImport) assertUnchanged(t *testing.T) {
	t.Helper()
	business := db.ReadFromWriter(f.conn.Context(f.actor()))
	rows, err := model.Query[historyProduct]().OrderBy("id").Get(business)
	if err != nil || len(rows) != 2 || rows[0].Revision != 1 || rows[0].Price != 10 {
		t.Fatalf("business records changed: %+v %v", rows, err)
	}
	for _, table := range []string{"audit_events", "audit_versions", "fixture_import_results", "connection_events"} {
		assertConnectionCount(t, business, table, 0)
	}
}

func (f *connectedImport) assertCommitted(t *testing.T, source string) {
	t.Helper()
	business := db.ReadFromWriter(f.conn.Context(f.actor()))
	entries, err := db.Table("audit_events").OrderBy("id").Get[struct{ Action, GroupID, Source string }](business)
	if err != nil || len(entries) != 2 || entries[0].GroupID == "" || entries[0] != entries[1] ||
		entries[0].Action != "import" || entries[0].Source != source {
		t.Fatalf("journal: %+v %v", entries, err)
	}
	assertConnectionCount(t, business, "fixture_import_results", 1)
	assertConnectionCount(t, business, "connection_events", 2)
	assertConnectionCount(t, business, "audit_versions", 2)
	rows, err := model.Query[historyProduct]().OrderBy("id").Get(business)
	if err != nil || len(rows) != 3 || rows[0].Revision != 2 || rows[0].Price != 99 || rows[0].Secret != "private" ||
		rows[1].Revision != 1 || rows[2].Name != "New" || rows[2].Revision != 1 {
		t.Fatalf("business records: %+v %v", rows, err)
	}
	assertConnectionCount(t, f.actor(), "audit_events", 0)
	assertConnectionCount(t, f.actor(), "audit_versions", 0)
	rows, err = model.Query[historyProduct]().OrderBy("id").Get(f.actor())
	if err != nil || len(rows) != 4 || rows[0].Price != 10 || rows[3].Price != 33 {
		t.Fatalf("panel records changed: %+v %v", rows, err)
	}
}

func TestResourceConnectionImportRejectsDatabaseChange(t *testing.T) {
	key := crypt.GenerateKey(crypt.AES256CBC)
	first := newConnectedImport(t, sqlite.Driver, "", key)
	other := newConnectedImport(t, sqlite.Driver, "", key)
	in := confirmFile(t, first.historyFixture, applyFile)
	if _, err := other.panel.Records().ApplyImport(other.actor(), applyKey, in); !errors.Is(err, operations.ErrImportStale) {
		t.Fatalf("same actor, key and rows on a different business database: %v", err)
	}
	for _, partition := range []string{"south", ""} {
		first.tenant.current = partition
		if _, err := first.panel.Records().ApplyImport(first.actor(), applyKey, in); !errors.Is(err, operations.ErrImportStale) {
			t.Fatalf("accepted a proof after changing the partition to %q: %v", partition, err)
		}
	}
	first.assertUnchanged(t)
	other.assertUnchanged(t)
}

func TestResourceConnectionImportHTTP(t *testing.T) {
	f := newConnectedImport(t, sqlite.Driver, "", crypt.GenerateKey(crypt.AES256CBC))
	client := f.client.WithHeader("Accept", "application/json")
	file := webtest.File{Field: "file", Name: "products.csv", Content: []byte(applyFile)}
	form := url.Values{"format": {"csv"}}
	resp := client.Upload("/manage/catalog/import/preview", form, file).AssertOK()
	var preview operations.ImportPreview
	if err := json.Unmarshal([]byte(resp.Body), &preview); err != nil || preview.Confirmation == "" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	mapping, err := json.Marshal(preview.Mapping)
	if err != nil {
		t.Fatal(err)
	}
	form.Set("mapping", string(mapping))
	form.Set("confirmation", preview.Confirmation)
	client.Upload("/manage/catalog/import/apply", form, file).AssertOK()
	f.assertCommitted(t, audit.Panel)
}

const importDoctor = "flint:doctor --json"

func (f *connectedImport) assertDoctorMissing(t *testing.T, problem string) {
	t.Helper()
	output := f.client.Command(importDoctor).AssertFailed().Stdout
	for _, expected := range []string{"import." + applyKey, "operations.ImportMigrations", problem} {
		if !strings.Contains(output, expected) {
			t.Fatalf("expected %q in import diagnostic", expected)
		}
	}
	if strings.Contains(output, "catalog.sqlite") || strings.Contains(output, "example-store-secret") {
		t.Fatal("doctor exposed the resource database or its store identity")
	}
}

func TestDoctorBusinessImportDrift(t *testing.T) {
	f := newConnectedImport(t, sqlite.Driver, "", crypt.GenerateKey(crypt.AES256CBC))
	writer := f.conn.Writer().Context(f.actor())
	f.client.Command(strictDoctor).AssertSuccessful()
	execConnectionFixture(t, writer,
		"ALTER TABLE fixture_import_results RENAME TO actual_results",
		"CREATE VIEW fixture_import_results AS SELECT * FROM actual_results")
	assertStrictFailure(t, f.client, "database.schema", "import."+applyKey, "fixture_import_results")
	f.client.Command(importDoctor).AssertSuccessful()
	execConnectionFixture(t, writer,
		"DROP VIEW fixture_import_results", "ALTER TABLE actual_results RENAME TO fixture_import_results",
		"UPDATE fixture_import_store SET store_id = ''")
	assertStrictFailure(t, f.client, "database.schema", "import."+applyKey, "")
	f.assertDoctorMissing(t, "store_id")
	execConnectionFixture(t, writer, "DELETE FROM fixture_import_store")
	f.assertDoctorMissing(t, "store_id")
	if ok, err := db.Table("fixture_import_store").Exists(writer); err != nil || ok {
		t.Fatalf("doctor changed the missing identity: %v", err)
	}
	execConnectionFixture(t, writer, "INSERT INTO fixture_import_store VALUES (1,'example-store-secret')",
		"ALTER TABLE fixture_import_results RENAME COLUMN payload TO old_payload")
	assertStrictFailure(t, f.client, "database.schema", "import."+applyKey, "fixture_import_results")
	f.assertDoctorMissing(t, "fixture_import_results")
	execConnectionFixture(t, writer, "DROP TABLE fixture_import_results")
	f.assertDoctorMissing(t, "fixture_import_results")
	execConnectionFixture(t, writer, "DROP TABLE fixture_import_store")
	f.assertDoctorMissing(t, "fixture_import_store")
}

func TestDoctorBusinessPreviewNeedsNoStorage(t *testing.T) {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	reg := flint.Model(flint.Resource[historyProduct]{
		Key: applyKey, Title: "Preview", Fields: []flint.Field{fields.Text("name", "Name", fields.Editable())},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},

		Connection: conn,
		Scope:      func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] { return q },
		Authorize:  func(context.Context, resource.Operation, *historyProduct) error { return nil },
		Import:     operations.Import[historyProduct]().Fields("name").MatchBy("name").AllowCreate().Authorize(importStaff),
	},
	)
	panel := flint.New(flint.Config{Authorize: authorizeStaff}, flint.Dashboard(), flint.CRUD(reg))
	c := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
	c.Command("migrate --force").AssertSuccessful()
	c.Command(strictDoctor).AssertSuccessful()
	if strings.Contains(c.Command(importDoctor).AssertSuccessful().Stdout, "import."+applyKey) {
		t.Fatal("preview-only resource unexpectedly requires import migrations")
	}
}
