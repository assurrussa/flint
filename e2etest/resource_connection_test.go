package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	connectedList        = "/admin/connected-records"
	connectedRow         = connectedList + "/1"
	ordinaryList         = "/admin/ordinary-records"
	validationBad        = "declined by validation"
	hookBad              = "declined by hook"
	connectionRecordsDDL = "CREATE TABLE connection_records (id INTEGER PRIMARY KEY, name TEXT NOT NULL, revision INTEGER NOT NULL)"
)

type connectionRecord struct {
	ID       int64
	Name     string
	Revision int64
}

func (connectionRecord) TableName() string { return "connection_records" }

type resourceConnectionFixture struct {
	business *db.DB
	panelDB  *db.DB
	app      *laraveltest.Client
	panel    *flint.Panel
	badScope bool
	observer *db.TransactionObserver
}

func connectionDefinition(key string) flint.Resource[connectionRecord] {
	return flint.Resource[connectionRecord]{
		Key: key, Title: key, Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.Text("name", "Name", fields.Editable(), fields.Required())},
	}
}

func connectionStaff(ctx context.Context, p flint.Principal) error {
	if p.Namespace != "laravel" {
		return resource.ErrForbidden
	}
	_, err := db.SelectOne[string](ctx, "SELECT subject FROM connection_staff WHERE subject = ?", p.Subject)
	if db.IsNotFound(err) {
		return resource.ErrForbidden
	}
	return err
}

func authorizeConnectionRecord(ctx context.Context, _ resource.Operation, _ *connectionRecord) error {
	principal, _ := flint.PrincipalFrom(ctx)
	return connectionStaff(ctx, principal)
}

func (f *resourceConnectionFixture) validate(ctx context.Context, row connectionRecord) (validation.Errors, error) {
	if !db.InTransaction(ctx) || db.From(ctx).Pool() != f.business.Pool() {
		return nil, errors.New("validator did not use the business transaction")
	}
	if row.Name == validationBad {
		return validation.Errors{{Field: "name", Messages: []string{"Business validation rejected this name."}}}, nil
	}
	return nil, nil
}

func (f *resourceConnectionFixture) afterWrite(ctx context.Context, _ resource.Operation, row connectionRecord) error {
	observer, ok := db.ObserveTransaction(ctx)
	if !ok || db.From(ctx).Pool() != f.business.Pool() {
		return errors.New("hook did not use the business transaction")
	}
	f.observer = observer
	if _, err := db.Exec(ctx, "INSERT INTO connection_events (record_id, name) VALUES (?, ?)", row.ID, row.Name); err != nil {
		return err
	}
	if row.Name == hookBad {
		return errors.New("business hook asked to roll back")
	}
	return nil
}

func (f *resourceConnectionFixture) assertOutcome(t *testing.T, want db.TransactionOutcome) {
	t.Helper()
	if f.observer == nil {
		t.Fatal("write hook did not observe a transaction")
	}
	if got, done := f.observer.Outcome(); !done || got != want {
		t.Fatalf("business transaction outcome = %v, done = %t, want %v", got, done, want)
	}
	f.observer = nil
}

func newResourceConnectionFixture(t *testing.T, frontend flint.Client) *resourceConnectionFixture {
	t.Helper()
	business, err := db.Open(db.Config{
		URL: "sqlite:" + filepath.Join(t.TempDir(), "business.sqlite"),
	}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = business.Close() })
	f := &resourceConnectionFixture{business: business}
	connected := flint.Model(withOptions(connectionDefinition("connected-records"), modelOptions[connectionRecord]{
		Connection: business,
		Scope: func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] {
			if f.badScope {
				return q.On(f.panelDB)
			}
			// Existing host scopes may pin the pool rather than the transaction.
			return q.On(business)
		},
		Authorize: authorizeConnectionRecord, ValidateCreate: f.validate, ValidateUpdate: f.validate, AfterWrite: f.afterWrite,
		Export: operations.Export[connectionRecord]().Fields("name").Formats(excel.CSV).
			Authorize(func(context.Context) error { return nil }),
	}))
	ordinary := flint.Model(withOptions(connectionDefinition("ordinary-records"), modelOptions[connectionRecord]{
		Scope:     func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
		Authorize: authorizeConnectionRecord,
	}))
	f.panel = flint.New(flint.Config{Client: frontend, Authorize: connectionStaff},
		flint.Sidebar(), flint.CRUD(connected, ordinary))
	options := appearanceAppOptions(t, f.panel, "fixture_")
	options.Env = options.Env.With(map[string]string{"SESSION_DRIVER": "memory"})
	f.app = laraveltest.New(t, options)
	f.panelDB = db.From(f.app.Context())
	execConnectionFixture(t, business.Context(t.Context()), connectionRecordsDDL,
		"CREATE TABLE connection_events (record_id INTEGER NOT NULL, name TEXT NOT NULL)")
	execConnectionFixture(t, f.app.Context(), connectionRecordsDDL,
		"INSERT INTO connection_records VALUES (1, 'panel sentinel', 27)",
		"CREATE TABLE connection_staff (subject TEXT PRIMARY KEY)",
		"INSERT INTO connection_staff VALUES ('42')")
	return f
}

func execConnectionFixture(t *testing.T, ctx context.Context, queries ...string) {
	t.Helper()
	for _, statement := range queries {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResourceConnectionWrites(t *testing.T) {
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			f := newResourceConnectionFixture(t, frontend)
			business := f.business.Context(t.Context())
			f.app.WithoutRedirects().Get(connectedList).AssertRedirect("/login")
			customer, operator := exampleUser("7"), exampleUser("42")
			f.app.ActingAs(&customer).PostJSON(connectedList, connectionForm("customer", "")).AssertStatus(http.StatusForbidden)
			staff := f.app.ActingAs(&operator)
			staff.Get(connectedList + "/create").AssertOK().AssertInertia("Flint/Resources/Form")
			form := staff.WithHeader("X-Inertia", "true").WithHeader("X-Flint-Form", "1").
				WithHeader("X-Flint-Form-Id", "resource-connection").WithoutRedirects()
			form.PostJSON(connectedList, connectionForm("created in business", "")).
				AssertStatus(http.StatusSeeOther).AssertRedirect(connectedList)
			f.assertOutcome(t, db.TransactionCommitted)
			staff.Get(connectedRow+"/edit").AssertOK().AssertInertia("Flint/Resources/Form").
				AssertProp("record.values.name", "created in business")
			form.PatchJSON(connectedRow, connectionForm("edited in business", "1")).
				AssertStatus(http.StatusSeeOther).AssertRedirect(connectedList)
			f.assertOutcome(t, db.TransactionCommitted)
			staff.Get(connectedList).AssertOK().AssertProp("rows.0.values.name", "edited in business").
				AssertPropMissing("rows.0.deleteUrl")
			staff.Get(connectedRow+"/edit").AssertOK().AssertInertia("Flint/Resources/Form").
				AssertProp("record.revision", "2")
			staff.DeleteJSON(connectedRow, map[string]string{"revision": "2"}).AssertStatus(http.StatusForbidden)

			assertConnectionRejections(t, f, staff)
			assertConnectionRecord(t, business, 1, "edited in business", 2)
			assertConnectionCount(t, business, "connection_records", 1)
			assertConnectionCount(t, business, "connection_events", 2)

			staff.PostJSON(ordinaryList, connectionForm("created in panel", "")).AssertOK().AssertJSONPath("recordId", "2")
			staff.PatchJSON(ordinaryList+"/2", connectionForm("edited in panel", "1")).AssertOK()
			assertConnectionRecord(t, f.app.Context(), 1, "panel sentinel", 27)
			assertConnectionRecord(t, f.app.Context(), 2, "edited in panel", 2)
			assertConnectionCount(t, business, "connection_records", 1)
		})
	}
}

func TestResourceConnectionReadIsolation(t *testing.T) {
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			f := newResourceConnectionFixture(t, frontend)
			business := f.business.Context(t.Context())
			execConnectionFixture(t, business, "INSERT INTO connection_records VALUES (1, 'business', 27)")
			operator := exampleUser("42")
			staff := f.app.ActingAs(&operator)
			ctx := flint.WithPrincipal(f.app.Context(), flint.Principal{Namespace: "laravel", Subject: "42"})
			request := operations.ExportRequest{Format: excel.CSV}
			file, err := f.panel.Records().Export(ctx, "connected-records", request)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(file)
			if closeErr := file.Close(); closeErr != nil || err != nil || string(body) != "name\nbusiness\n" {
				t.Fatalf("business export = %q, errors: %v, %v", body, err, closeErr)
			}
			f.badScope = true
			for _, path := range []string{connectedList, connectedRow + "/edit", connectedList + "/create"} {
				staff.Get(path).AssertStatus(http.StatusInternalServerError).AssertDontSee("panel sentinel")
			}
			if file, err = f.panel.Records().Export(ctx, "connected-records", request); err == nil {
				_ = file.Close()
				t.Fatal("export opened a cursor on the wrong connection")
			}
			f.badScope = false
			staff.Get(connectedList).AssertOK().AssertProp("rows.0.values.name", "business")
			staff.Get(connectedRow+"/edit").AssertOK().AssertProp("record.values.name", "business")
		})
	}
}

func connectionForm(name, revision string) map[string]any {
	return map[string]any{"revision": revision, "values": map[string]string{"name": name}}
}

func assertConnectionRejections(t *testing.T, f *resourceConnectionFixture, staff *laraveltest.Client) {
	t.Helper()
	staff.PostJSON(connectedList, connectionForm(validationBad, "")).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.name", "Business validation rejected this name.")
	staff.PatchJSON(connectedRow, connectionForm(validationBad, "2")).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.name", "Business validation rejected this name.")
	staff.PostJSON(connectedList, connectionForm(hookBad, "")).AssertStatus(http.StatusInternalServerError)
	f.assertOutcome(t, db.TransactionRolledBack)
	staff.PatchJSON(connectedRow, connectionForm(hookBad, "2")).AssertStatus(http.StatusInternalServerError)
	f.assertOutcome(t, db.TransactionRolledBack)

	f.badScope = true
	staff.PostJSON(connectedList, connectionForm("wrong connection", "")).AssertStatus(http.StatusInternalServerError)
	staff.PatchJSON(connectedRow, connectionForm("wrong connection", "27")).AssertStatus(http.StatusInternalServerError)
	f.badScope = false

	actor := flint.Principal{Namespace: "laravel", Subject: "42"}
	err := db.Transaction(flint.WithPrincipal(f.app.Context(), actor), func(ctx context.Context) error {
		_, err := f.panel.Records().Update(ctx, "connected-records", "1", resource.UpdateCommand{
			Values: map[string]any{"name": "wrong transaction"}, Revision: "2",
		})
		return err
	})
	if err == nil || err.Error() != "resource connection cannot join a transaction on another database" {
		t.Fatalf("ordinary API inside a foreign transaction: %v", err)
	}
}

func assertConnectionRecord(t *testing.T, ctx context.Context, id int64, name string, revision int64) {
	t.Helper()
	row, err := model.Query[connectionRecord]().Find(ctx, id)
	if err != nil || row.Name != name || row.Revision != revision {
		t.Fatalf("record %d: got %+v, err=%v; want %q at revision %d", id, row, err, name, revision)
	}
}

func assertConnectionCount(t *testing.T, ctx context.Context, table string, want int) {
	t.Helper()
	count, err := db.Table(table).Count(ctx)
	if err != nil || count != want {
		t.Fatalf("table %s: count=%d err=%v; want %d", table, count, err, want)
	}
}

func TestResourceConnectionRejectsUnsafeHistoryLabel(t *testing.T) {
	t.Parallel()
	business, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = business.Close() })
	registration := flint.Model(withOptions(connectionDefinition("connected-records"), modelOptions[connectionRecord]{
		Connection: business,
		Scope:      func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
		Authorize:  authorizeConnectionRecord,
		History:    history.For[connectionRecord]().Fields("name").ConnectionName("sqlite://secret"),
	}))
	assertStartupError(t, flint.New(flint.Config{Authorize: connectionStaff}, flint.CRUD(registration)),
		"history connection name must be a simple key")
}

func TestResourceConnectionLegacyReadScope(t *testing.T) {
	t.Parallel()
	tenant, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "tenant.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tenant.Close() })
	const key = "legacy-records"
	selected := tenant
	opts := modelOptions[connectionRecord]{
		Scope: func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] {
			return q.On(selected)
		},
		Authorize: authorizeConnectionRecord,
	}
	reg := flint.Model(withOptions(connectionDefinition(key), opts))
	stop := errors.New("custom writer called")
	opts.Create = func(context.Context, *connectionRecord) error { return stop }
	opts.Update = func(context.Context, *connectionRecord, db.Values) error { return stop }
	opts.Delete = func(context.Context, *connectionRecord) error { return stop }
	custom := flint.Model(withOptions(connectionDefinition("custom-records"), opts))
	panel := flint.New(flint.Config{Authorize: connectionStaff}, flint.CRUD(reg, custom))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
	ctx := flint.WithPrincipal(app.Context(), flint.Principal{Namespace: "laravel", Subject: "42"})
	execConnectionFixture(t, ctx, connectionRecordsDDL, "INSERT INTO connection_records VALUES (1, 'panel sentinel', 1)",
		"CREATE TABLE connection_staff (subject TEXT PRIMARY KEY)", "INSERT INTO connection_staff VALUES ('42')")
	business := tenant.Context(t.Context())
	execConnectionFixture(t, business, connectionRecordsDDL,
		"INSERT INTO connection_records VALUES (1, 'tenant', 1), (2, 'tenant second', 1)")
	row, err := panel.Records().Read(ctx, key, "1")
	if err != nil || row.Values["name"] != "tenant" {
		t.Fatalf("legacy scope read: %+v, %v", row, err)
	}
	mutation := resource.Mutation{Values: map[string]json.RawMessage{"name": json.RawMessage(`"created"`)}}
	if _, err = panel.Records().Create(ctx, key, mutation); err == nil {
		t.Error("create used the panel database with an unrelated post-write scope")
	}
	update := resource.UpdateCommand{Revision: "1", Values: map[string]any{"name": "changed"}}
	if _, err = panel.Records().Update(ctx, key, "1", update); err == nil {
		t.Error("update used a tenant row to modify the panel database")
	}
	if err = panel.Records().Delete(ctx, key, "1", "1"); err == nil {
		t.Error("delete used a tenant row to remove a panel record")
	}
	assertConnectionRecord(t, ctx, 1, "panel sentinel", 1)
	assertConnectionCount(t, ctx, "connection_records", 1)
	assertConnectionRecord(t, business, 1, "tenant", 1)
	assertConnectionCount(t, business, "connection_records", 2)

	if _, err = panel.Records().Create(ctx, "custom-records", mutation); !errors.Is(err, stop) {
		t.Fatalf("custom create: %v", err)
	}
	if _, err = panel.Records().Update(ctx, "custom-records", "1", update); !errors.Is(err, stop) {
		t.Fatalf("custom update: %v", err)
	}
	if err = panel.Records().Delete(ctx, "custom-records", "1", "1"); !errors.Is(err, stop) {
		t.Fatalf("custom delete: %v", err)
	}

	// A handle for the app pool must join the write transaction, including
	// when reloading a change that has not yet committed.
	selected = db.From(ctx)
	created, err := panel.Records().Create(ctx, key, mutation)
	if err != nil || created.ID != "2" || created.Values["name"] != "created" {
		t.Fatalf("same-pool create: %+v, %v", created, err)
	}
	updated, err := panel.Records().Update(ctx, key, "2", update)
	if err != nil || updated.Record.Values["name"] != "changed" {
		t.Fatalf("same-pool update: %+v, %v", updated, err)
	}
	if err = panel.Records().Delete(ctx, key, "2", "2"); err != nil {
		t.Fatalf("same-pool delete: %v", err)
	}
	assertConnectionRecord(t, ctx, 1, "panel sentinel", 1)
	assertConnectionCount(t, ctx, "connection_records", 1)
}
