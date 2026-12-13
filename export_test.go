package flint_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	exportKey  = "reports"
	exportPath = "/manage/reports/export"
)

func reportResource(limit int64, beforeRow func(), policy func(context.Context) error) flint.Registration {
	return flint.Model(flint.Resource[historyProduct]{
		Key: exportKey, Title: "Reports", Fields: []flint.Field{
			fields.Integer("id", "ID"), fields.Text("name", "Name", fields.Filterable()),
			fields.Integer("price", "Price", fields.Sortable()),
		},
	}, flint.ModelOptions[historyProduct]{
		Scope:     func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		AccessScopes: func(_ context.Context, row historyProduct) ([]flint.ScopeRef, error) {
			if beforeRow != nil {
				beforeRow()
			}
			return []flint.ScopeRef{{Kind: "team", ID: row.Team}}, nil
		},
		AccessScopeQuery: func(_ context.Context, scopes []flint.ScopeRef) (*db.Query, error) {
			return db.Table("history_products AS allowed").WhereColumn("allowed.id", "=", "history_products.id").
				WhereEq("allowed.team", scopes[0].ID), nil
		},
		Export: flint.Export[historyProduct]().Fields("id", "name", "price").Formats(excel.CSV, excel.XLSX).
			Scope(func(context.Context) (string, error) { return "team/north", nil }).Authorize(policy).Limits(2, limit),
	})
}

func exportFixture(t *testing.T, journalEnabled bool, limit int64) historyFixture {
	t.Helper()
	return newReportFixture(t, journalEnabled, reportResource(limit, nil, nil))
}

func newReportFixture(t *testing.T, journalEnabled bool, registration flint.Registration) historyFixture {
	t.Helper()
	actor := flint.Principal{Namespace: "staff", Subject: "staff"}
	reader := flint.Principal{Namespace: "staff", Subject: "reader"}
	sc := flint.ScopeRef{Kind: "team", ID: "north"}
	list := flint.ResourcePermission(exportKey, resource.List)
	download := flint.ResourcePermission(exportKey, resource.Export)
	viewer := []string{list}
	if journalEnabled {
		viewer = append(viewer, flint.AuditView)
	}
	source := &accessFixtureSource{snapshot: flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{actor, reader},
		Roles: []flint.AccessRole{
			{ID: "exporter", Name: "Exporter", Permissions: append(viewer, download)},
			{ID: "viewer", Name: "Viewer", Permissions: viewer},
		},
		Assignments: []flint.AccessAssignment{
			{Principal: actor, RoleID: "exporter", Scope: sc}, {Principal: reader, RoleID: "viewer", Scope: sc},
		},
	}}
	cfg := flint.Config{
		BasePath: "/manage", Access: &flint.AccessConfig{Source: source},
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			if r.Header.Get("X-User") == "reader" {
				return reader, true, nil
			}
			return actor, true, nil
		},
	}
	j := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	modules := []flint.Module{flint.Dashboard(), flint.CRUD(registration)}
	if journalEnabled {
		cfg.Journal = j
		modules = append(modules, flint.AuditLog())
	}
	p := flint.NewWithModules(cfg, modules...)
	opts := appearanceAppOptions(t, p, "fixture_")
	if journalEnabled {
		opts.Migrations = j.Migrations()
	}
	c := laraveltest.New(t, opts)
	if journalEnabled {
		c.Command("migrate --force").AssertSuccessful()
	}
	seedReports(t, c.Context())
	if err := p.StartAccess(c.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.StopAccess)
	waitForAccess(t, p)
	return historyFixture{client: c, panel: p, journal: j}
}

func seedReports(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, q := range []string{
		"CREATE TABLE history_products (id INTEGER PRIMARY KEY, price INTEGER, revision INTEGER, name TEXT, secret TEXT, team TEXT)",
		"INSERT INTO history_products VALUES " +
			"(1,10,1,'One','private','north'),(2,30,1,'Two','private','south'),(3,20,1,'Three','secret','north')",
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExportScopedCollection(t *testing.T) {
	h := exportFixture(t, true, 10000)
	ctx := h.actor()
	file, err := h.panel.ExportRecords(ctx, exportKey, flint.ExportRequest{
		Format: excel.CSV, Sort: resource.Sort{Key: "price", Direction: resource.Descending},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(file)
	if closeErr := file.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if file.Rows != 2 || file.Size != int64(len(body)) || file.Name != "reports.csv" ||
		string(body) != "id,name,price\n3,Three,20\n1,One,10\n" {
		t.Fatalf("unexpected export %q, rows %d", body, file.Rows)
	}
	if _, err := file.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("open after Close: %v", err)
	}
	checkExportAudit(t, h)
}

func checkExportAudit(t *testing.T, h historyFixture) {
	t.Helper()
	ctx := h.actor()
	// A near match must not inherit a cached decision from an authorized export.
	for _, e := range []audit.Entry{
		{Kind: "collection.private", Scope: "team/north"},
		{Kind: "resource.export", Action: "export", Scope: "team/south"},
	} {
		e.Resource = exportKey
		e.Actor = audit.Actor{Namespace: "staff", Subject: "external"}
		if err := h.journal.Append(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	events, err := h.panel.ListAuditEvents(ctx, flint.AuditFilter{Resource: exportKey})
	if err != nil || len(events.Entries) != 1 {
		t.Fatalf("export audit: %+v, %v", events, err)
	}
	e := events.Entries[0]
	if e.Kind != "resource.export" || e.Actor != "staff/staff" || e.Version || e.RecordID != "" || e.Source != audit.API ||
		e.ExportFormat != "csv" || e.ExportRows == nil || *e.ExportRows != 2 {
		t.Fatalf("wrong event: %+v", e)
	}
	reader := flint.WithPrincipal(h.client.Context(), flint.Principal{Namespace: "staff", Subject: "reader"})
	denied, err := h.panel.ListAuditEvents(reader, flint.AuditFilter{Resource: exportKey})
	if err != nil || len(denied.Entries) != 0 {
		t.Fatalf("viewer audit: %+v, %v", denied, err)
	}
	file, err := h.panel.ExportRecords(reader, exportKey, flint.ExportRequest{Format: excel.CSV})
	if file != nil || !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unauthorized export: %v", err)
	}
	events, err = h.panel.ListAuditEvents(ctx, flint.AuditFilter{Outcome: audit.Denied})
	if err != nil || len(events.Entries) != 1 || events.Entries[0].ExportRows != nil {
		t.Fatalf("denial: %+v %v", events, err)
	}
}

func TestExportAuditChecksScopeBeforePolicy(t *testing.T) {
	calls := 0
	policy := func(context.Context) error {
		calls++
		return nil
	}
	h := newReportFixture(t, true, reportResource(10000, nil, policy))
	ctx := h.actor()
	log := func(scope, action string) {
		t.Helper()
		e := audit.Entry{
			Kind: "resource.export", Resource: exportKey, Scope: scope, Action: action,
			Actor: audit.Actor{Namespace: "staff", Subject: "external"},
		}
		if err := h.journal.Append(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	check := func(wantEntries, wantCalls int) {
		t.Helper()
		page, err := h.panel.ListAuditEvents(ctx, flint.AuditFilter{Resource: exportKey})
		if err != nil || len(page.Entries) != wantEntries || calls != wantCalls {
			t.Fatalf("visible events %d, policy calls %d, error %v", len(page.Entries), calls, err)
		}
	}
	log("team/south", "export")
	check(0, 0)
	log("team/north", "invalid")
	log("team/north", "export")
	log("team/north", "export")
	check(2, 1)
	check(2, 2) // A new request must resolve the policy again.
}

func TestExportHTTPPermissionsAndSelection(t *testing.T) {
	h := exportFixture(t, false, 10000)
	input := url.Values{"format": {"csv"}}
	h.client.Get("/manage/reports").AssertOK().AssertSee("exportUrl")
	h.client.WithHeader("X-User", "reader").Get("/manage/reports").AssertOK().AssertDontSee("exportUrl")
	h.client.WithHeader("X-User", "reader").Post(exportPath, input).AssertStatus(http.StatusForbidden)
	h.client.Post(exportPath+"?filter.name=One", input).AssertOK().AssertSee("1,One,10").
		AssertDontSee("Three").AssertDontSee("private")
	for _, query := range []string{"?sort=secret", "?filter.unknown=z", "?filter.name=a&filter.name=b", "?page=1", "?ids=2"} {
		h.client.Post(exportPath+query, input).AssertStatus(http.StatusBadRequest)
	}
	h.client.Post(exportPath, url.Values{"format": {"html"}}).AssertStatus(http.StatusBadRequest)
	h.client.Post(exportPath, url.Values{"format": {"csv"}, "fields": {"secret"}}).AssertStatus(http.StatusBadRequest)
}

func TestExportStateless(t *testing.T) {
	for _, tc := range []struct {
		name    string
		journal *audit.Journal
	}{
		{name: "host_policy"},
		{name: "journal_requires_principal", journal: audit.New(audit.Config{})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := flint.Config{BasePath: "/manage", Authorize: func(*web.Request) error { return nil }, Journal: tc.journal}
			reports := reportResource(10000, nil, func(context.Context) error { return nil })
			p := flint.NewWithModules(cfg, flint.Dashboard(), flint.CRUD(reports))
			opts := appearanceAppOptions(t, p, "fixture_")
			if tc.journal != nil {
				opts.Migrations = tc.journal.Migrations()
			}
			c := laraveltest.New(t, opts)
			if tc.journal != nil {
				c.Command("migrate --force").AssertSuccessful()
			}
			seedReports(t, c.Context())
			list := c.Get("/manage/reports").AssertOK()
			result := c.Post(exportPath, url.Values{"format": {"csv"}})
			if tc.journal != nil {
				result.AssertStatus(http.StatusForbidden)
				list.AssertDontSee("exportUrl")
				return
			}
			list.AssertSee("exportUrl")
			result.AssertOK().AssertSee("1,One,10").AssertDontSee("2,Two,30")
		})
	}
}

func TestExportCleanupAndAuditFailure(t *testing.T) {
	h := exportFixture(t, true, 10000)
	ctx := h.actor()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	req := flint.ExportRequest{Format: excel.CSV, Filters: map[string]string{"name": "Absent"}}
	file, err := h.panel.ExportRecords(ctx, exportKey, req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	closeErr := file.Close()
	if closeErr != nil || err != nil || strings.TrimSpace(string(data)) != "id,name,price" || file.Rows != 0 {
		t.Fatalf("empty file %q %v %v", data, err, closeErr)
	}
	if _, err := db.Exec(ctx, "DROP TABLE audit_events"); err != nil {
		t.Fatal(err)
	}
	if result, err := h.panel.ExportRecords(ctx, exportKey, req); err == nil || result != nil {
		t.Fatalf("audit failure released file: %v", err)
	}
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("files left %v %v", files, err)
	}
}

func TestExportByteBudget(t *testing.T) {
	h := exportFixture(t, true, 5)
	for _, format := range []excel.Format{excel.CSV, excel.XLSX} {
		result, err := h.panel.ExportRecords(h.actor(), exportKey, flint.ExportRequest{Format: format})
		if result != nil || !errors.Is(err, flint.ErrExportLimit) {
			t.Fatalf("oversized %s export: %v", format, err)
		}
	}
	page, err := h.panel.ListAuditEvents(h.actor(), flint.AuditFilter{Outcome: audit.Failure})
	if err != nil || len(page.Entries) != 2 {
		t.Fatalf("failure audit: %+v %v", page, err)
	}
}

func TestExportCannotRollBackAudit(t *testing.T) {
	h := exportFixture(t, true, 10000)
	err := db.Transaction(h.actor(), func(tx context.Context) error {
		file, err := h.panel.ExportRecords(tx, exportKey, flint.ExportRequest{Format: excel.CSV})
		if file != nil {
			_ = file.Close()
			t.Fatal("file released before commit")
		}
		return err
	})
	if !errors.Is(err, flint.ErrExportTransaction) {
		t.Fatalf("audited export in transaction: %v", err)
	}
}

func TestExportCleansUpOnHostPanic(t *testing.T) {
	h := newReportFixture(t, false, reportResource(10000, func() { panic("host policy") }, nil))
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	func() {
		defer func() {
			if recovered := recover(); recovered != "host policy" {
				t.Fatalf("unexpected panic: %v", recovered)
			}
		}()
		_, _ = h.panel.ExportRecords(h.actor(), exportKey, flint.ExportRequest{Format: excel.CSV})
	}()
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("files left %v %v", files, err)
	}
}

func TestExportLimitFeedback(t *testing.T) {
	h := exportFixture(t, false, 5)
	input := url.Values{"format": {"csv"}}
	const selection = "?filter.name=One&sort=-price"
	h.client.WithoutRedirects().Post(exportPath+selection, input).
		AssertStatus(http.StatusSeeOther).
		AssertHeader("Location", "/manage/reports"+selection)
	h.client.Get("/manage/reports" + selection).AssertOK().AssertSee("The export is too large.")
	h.client.WithoutRedirects().Post(exportPath, input).
		AssertStatus(http.StatusSeeOther).AssertHeader("Location", "/manage/reports?view=~")
	h.client.Get("/manage/reports?view=~").AssertOK().AssertSee("The export is too large.")
	h.client.WithHeader("Accept", "application/json").Post(exportPath, input).
		AssertStatus(http.StatusUnprocessableEntity).AssertSee("Narrow the filters.")
}

func TestExportNotRegistered(t *testing.T) {
	h := newHistoryFixture(t, true)
	if file, err := h.panel.ExportRecords(h.actor(), "products", flint.ExportRequest{Format: excel.CSV}); file != nil ||
		!errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("download without declaration: %v", err)
	}
	h.client.Get("/manage/products").AssertOK().AssertDontSee("exportUrl")
	// The path still matches /products/{id} for PATCH and DELETE, but never POST.
	h.client.Post("/manage/products/export", url.Values{"format": {"csv"}}).AssertStatus(http.StatusMethodNotAllowed)
}

func TestExportCancellation(t *testing.T) {
	var cancel context.CancelFunc
	h := newReportFixture(t, true, reportResource(10000, func() { cancel() }, nil))
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	actor, cancel := context.WithCancel(h.actor())
	defer cancel()
	file, err := h.panel.ExportRecords(actor, exportKey, flint.ExportRequest{Format: excel.XLSX})
	if file != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled operation: %v", err)
	}
	page, err := h.panel.ListAuditEvents(h.actor(), flint.AuditFilter{Outcome: audit.Failure})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].ExportRows != nil {
		t.Fatalf("cancelled audit: %+v %v", page, err)
	}
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("files left %v %v", files, err)
	}
}
