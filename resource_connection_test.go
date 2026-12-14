package flint_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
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
	if !db.InTransaction(ctx) || db.From(ctx).Pool() != f.business.Pool() {
		return errors.New("hook did not use the business transaction")
	}
	if _, err := db.Exec(ctx, "INSERT INTO connection_events (record_id, name) VALUES (?, ?)", row.ID, row.Name); err != nil {
		return err
	}
	if row.Name == hookBad {
		return errors.New("business hook asked to roll back")
	}
	return nil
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
	connected := flint.Model(connectionDefinition("connected-records"), flint.ModelOptions[connectionRecord]{
		Connection: business,
		Scope: func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] {
			if f.badScope {
				return q.On(f.panelDB)
			}
			// Existing host scopes may pin the pool rather than the transaction.
			return q.On(business)
		},
		Authorize: authorizeConnectionRecord, ValidateCreate: f.validate, ValidateUpdate: f.validate, AfterWrite: f.afterWrite,
	})
	ordinary := flint.Model(connectionDefinition("ordinary-records"), flint.ModelOptions[connectionRecord]{
		Scope:     func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
		Authorize: authorizeConnectionRecord,
	})
	f.panel = flint.NewWithModules(flint.Config{Client: frontend, AuthorizePrincipal: connectionStaff},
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
			staff.Get(connectedRow+"/edit").AssertOK().AssertInertia("Flint/Resources/Form").
				AssertProp("record.values.name", "created in business")
			form.PatchJSON(connectedRow, connectionForm("edited in business", "1")).
				AssertStatus(http.StatusSeeOther).AssertRedirect(connectedList)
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
	staff.PatchJSON(connectedRow, connectionForm(hookBad, "2")).AssertStatus(http.StatusInternalServerError)

	f.badScope = true
	staff.PostJSON(connectedList, connectionForm("wrong connection", "")).AssertStatus(http.StatusInternalServerError)
	staff.PatchJSON(connectedRow, connectionForm("wrong connection", "27")).AssertStatus(http.StatusInternalServerError)
	f.badScope = false

	actor := flint.Principal{Namespace: "laravel", Subject: "42"}
	err := db.Transaction(flint.WithPrincipal(f.app.Context(), actor), func(ctx context.Context) error {
		_, err := f.panel.UpdateRecord(ctx, "connected-records", "1", resource.UpdateCommand{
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

func TestResourceConnectionRejectsHistory(t *testing.T) {
	business, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = business.Close() })
	registration := flint.Model(connectionDefinition("connected-records"), flint.ModelOptions[connectionRecord]{
		Connection: business,
		Scope:      func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
		Authorize:  authorizeConnectionRecord,
		History:    flint.History[connectionRecord]().Fields("name"),
	})
	assertStartupError(t, flint.NewWithModules(flint.Config{AuthorizePrincipal: connectionStaff}, flint.CRUD(registration)),
		"resource connection does not support built-in history or import")
}
