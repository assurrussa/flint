package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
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
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	exportKey  = "reports"
	exportPath = "/manage/reports/export"
)

func reportResource(limit int64, beforeRow func(), policy func(context.Context) error) flint.Registration {
	def, opts := reportDefinition(limit, beforeRow, policy)
	return flint.Model(withOptions(def, opts))
}

func reportDefinition(
	limit int64, beforeRow func(), policy func(context.Context) error,
) (flint.Resource[historyProduct], modelOptions[historyProduct]) {
	return flint.Resource[historyProduct]{
		Key: exportKey, Title: "Reports", Fields: []flint.Field{
			fields.Integer("id", "ID"), fields.Text("name", "Name", fields.Filterable()),
			fields.Integer("price", "Price", fields.Sortable()),
		},
	}, modelOptions[historyProduct]{
		Scope:     func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		AccessScopes: func(_ context.Context, row historyProduct) ([]access.ScopeRef, error) {
			if beforeRow != nil {
				beforeRow()
			}
			return []access.ScopeRef{{Kind: "team", ID: row.Team}}, nil
		},
		AccessScopeQuery: func(_ context.Context, scopes []access.ScopeRef) (*db.Query, error) {
			return db.Table("history_products AS allowed").WhereColumn("allowed.id", "=", "history_products.id").
				WhereEq("allowed.team", scopes[0].ID), nil
		},
		Export: operations.Export[historyProduct]().Fields("id", "name", "price").Formats(excel.CSV, excel.XLSX).
			Scope(func(context.Context) (string, error) { return "team/north", nil }).Authorize(policy).Limits(2, limit),
	}
}

func exportFixture(t *testing.T, journalEnabled bool, limit int64) historyFixture {
	t.Helper()
	return newReportFixture(t, journalEnabled, reportResource(limit, nil, nil))
}

func newReportFixture(t *testing.T, journalEnabled bool, registration flint.Registration) historyFixture {
	t.Helper()
	return reportFixtureWithAccess(t, journalEnabled, registration, &changingAccessSource{})
}

func reportFixtureWithAccess(
	t *testing.T, journalEnabled bool, registration flint.Registration, source *changingAccessSource,
) historyFixture {
	t.Helper()
	actor := flint.Principal{Namespace: "staff", Subject: "staff"}
	reader := flint.Principal{Namespace: "staff", Subject: "reader"}
	sc := access.ScopeRef{Kind: "team", ID: "north"}
	list := flint.ResourcePermission(exportKey, resource.List)
	download := flint.ResourcePermission(exportKey, resource.Export)
	viewer := []string{list}
	if journalEnabled {
		viewer = append(viewer, history.AuditView)
	}
	source.current.Store(&access.Snapshot{
		Generation: 1, Members: []flint.Principal{actor, reader},
		Roles: []access.Role{
			{ID: "exporter", Name: "Exporter", Permissions: append(viewer, download)},
			{ID: "viewer", Name: "Viewer", Permissions: viewer},
		},
		Assignments: []access.Assignment{
			{Principal: actor, RoleID: "exporter", Scope: sc}, {Principal: reader, RoleID: "viewer", Scope: sc},
		},
	})
	cfg := flint.Config{
		BasePath: "/manage",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			if r.Header.Get("X-User") == "reader" {
				return reader, true, nil
			}
			return actor, true, nil
		},
	}
	j := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	modules := []flint.Module{
		access.Module(access.Config{Headless: true, Source: source}), flint.Dashboard(), flint.CRUD(registration),
	}
	if journalEnabled {
		cfg.Journal = j
		modules = append(modules, history.AuditModule())
	}
	p := flint.New(cfg, modules...)
	opts := appearanceAppOptions(t, p, "fixture_")
	if journalEnabled {
		opts.Migrations = j.Migrations()
	}
	c := laraveltest.New(t, opts)
	if journalEnabled {
		c.Command("migrate --force").AssertSuccessful()
	}
	seedReports(t, c.Context())
	if err := p.Access().Start(c.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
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
	file, err := h.panel.Records().Export(ctx, exportKey, operations.ExportRequest{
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
	events, err := h.panel.History().AuditEvents(ctx, history.AuditFilter{Resource: exportKey})
	if err != nil || len(events.Entries) != 1 {
		t.Fatalf("export audit: %+v, %v", events, err)
	}
	e := events.Entries[0]
	if e.Kind != "resource.export" || e.Actor != "staff/staff" || e.Version || e.RecordID != "" || e.Source != audit.API ||
		e.ExportFormat != "csv" || e.ExportRows == nil || *e.ExportRows != 2 {
		t.Fatalf("wrong event: %+v", e)
	}
	reader := flint.WithPrincipal(h.client.Context(), flint.Principal{Namespace: "staff", Subject: "reader"})
	denied, err := h.panel.History().AuditEvents(reader, history.AuditFilter{Resource: exportKey})
	if err != nil || len(denied.Entries) != 0 {
		t.Fatalf("viewer audit: %+v, %v", denied, err)
	}
	file, err := h.panel.Records().Export(reader, exportKey, operations.ExportRequest{Format: excel.CSV})
	if file != nil || !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unauthorized export: %v", err)
	}
	events, err = h.panel.History().AuditEvents(ctx, history.AuditFilter{Outcome: audit.Denied})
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
		page, err := h.panel.History().AuditEvents(ctx, history.AuditFilter{Resource: exportKey})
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

func TestExportRechecksPublishedAccess(t *testing.T) {
	source := &changingAccessSource{}
	h := reportFixtureWithAccess(t, false, reportResource(10000, nil, nil), source)
	list := h.client.Get("/manage/reports").AssertOK()
	input := url.Values{
		"format": {"csv"}, "mode": {"selected"}, "ids": {`["1"]`}, "exportContext": {list.Prop[string]("exportContext")},
	}
	h.client.Post(exportPath, input).AssertOK()
	revoked := *source.current.Load()
	revoked.Generation++
	revoked.Assignments = []access.Assignment{{
		Principal: revoked.Members[0], RoleID: "viewer", Scope: access.ScopeRef{Kind: "team", ID: "north"},
	}}
	source.current.Store(&revoked)
	if err := h.panel.Access().NotifyChange(h.actor(), revoked.Generation); err != nil {
		t.Fatal(err)
	}
	waitAccessGeneration(t, h.panel, revoked.Generation)
	h.client.Get("/manage/reports").AssertOK().AssertPropMissing("exportUrl").AssertPropMissing("exportFields").
		AssertPropMissing("exportMaxSelected").AssertPropMissing("exportContext")
	h.client.Post(exportPath, input).AssertStatus(http.StatusForbidden)
	req := operations.ExportRequest{Format: excel.CSV, RecordIDs: []string{"1"}}
	if file, err := h.panel.Records().Export(h.actor(), exportKey, req); file != nil || !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("selected file after export permission revoked: %v, %v", file, err)
	}
}

func TestExportSelectedRecords(t *testing.T) {
	h := exportFixture(t, true, 10000)
	ctx := h.actor()
	req := operations.ExportRequest{
		Format: excel.CSV, RecordIDs: []string{"2", "3"}, Fields: []string{"price", "name"},
	}
	file, err := h.panel.Records().Export(ctx, exportKey, req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(file)
	if closeErr := file.Close(); err != nil || closeErr != nil || string(body) != "price,name\n20,Three\n" ||
		file.Rows != 1 || file.Skipped != 1 {
		t.Fatalf("selected file %q, %+v, %v %v", body, file, err, closeErr)
	}
	page, err := h.panel.History().AuditEvents(ctx, history.AuditFilter{Resource: exportKey})
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("selection audit: %+v %v", page, err)
	}
	event := page.Entries[0]
	if event.ExportMode != "selected" || event.ExportRequested != 2 || event.ExportSkipped != 1 ||
		event.ExportRows == nil || *event.ExportRows != 1 || event.ExportColumns != 2 || event.RecordID != "" {
		t.Fatalf("wrong selection summary: %+v", event)
	}
	for _, tc := range []struct {
		ids, fields []string
		want        error
	}{
		{[]string{}, nil, resource.ErrInvalidQuery},
		{nil, []string{}, resource.ErrInvalidQuery},
		{[]string{"2"}, nil, operations.ErrExportSelectionEmpty},
		{[]string{"99"}, nil, operations.ErrExportSelectionEmpty},
		{[]string{"1", "1"}, nil, resource.ErrInvalidQuery},
		{[]string{"1", "2", "3"}, nil, operations.ErrExportLimit},
		{nil, []string{"secret"}, resource.ErrInvalidQuery},
		{nil, []string{"name", "name"}, resource.ErrInvalidQuery},
	} {
		req.RecordIDs, req.Fields = tc.ids, tc.fields
		if f, e := h.panel.Records().Export(ctx, exportKey, req); f != nil || !errors.Is(e, tc.want) {
			t.Fatalf("selection %+v: got %v, %v, want %v", req, f, e, tc.want)
		}
	}
}

func TestExportSelectionAuditMetadata(t *testing.T) {
	h := exportFixture(t, true, 10000)
	ctx := h.actor()
	req := operations.ExportRequest{
		Format: excel.CSV, Filters: map[string]string{"name": "Three"},
		RecordIDs: []string{"1", "3"}, Fields: []string{"price", "name"},
	}
	file, err := h.panel.Records().Export(ctx, exportKey, req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(file)
	if closeErr := file.Close(); err != nil || closeErr != nil || string(body) != "price,name\n20,Three\n" {
		t.Fatalf("filtered export %q: %v, %v", body, err, closeErr)
	}
	req.RecordIDs = []string{"1", "2"}
	if f, e := h.panel.Records().Export(ctx, exportKey, req); f != nil || !errors.Is(e, operations.ErrExportSelectionEmpty) {
		t.Fatalf("filtered selection without matches: %v, %v", f, e)
	}

	// Check the persisted metadata before the panel projects it into a public summary.
	page, err := h.journal.List(ctx, audit.Filter{Resource: exportKey})
	if err != nil || len(page.Entries) != 2 {
		t.Fatalf("selection audit: %+v, %v", page, err)
	}
	for i, want := range []struct {
		outcome       string
		rows, skipped json.Number
	}{
		{audit.Failure, "0", "2"},
		{audit.Success, "1", "1"},
	} {
		event := page.Entries[i]
		metadata := map[string]any{
			"format": "csv", "mode": "selected", "requested": json.Number("2"),
			"columns": json.Number("2"), "rows": want.rows, "skipped": want.skipped,
		}
		if event.Kind != "resource.export" || event.Outcome != want.outcome || event.RecordID != "" ||
			event.HasVersion || !maps.Equal(event.Metadata, metadata) {
			t.Fatalf("unexpected %s event: %+v, want metadata %v", want.outcome, event, metadata)
		}
	}
}

func TestExportContextForLoadedRows(t *testing.T) {
	scope := "team/north"
	def, opts := reportDefinition(10000, nil, func(context.Context) error { return nil })
	def.Pagination = datagrid.Pagination{Style: datagrid.LoadMore, DefaultSize: 1}
	opts.Export.Scope(func(context.Context) (string, error) { return scope, nil })
	cfg := panelConfig()
	cfg.BasePath, cfg.ClientFS = "/manage", nil
	p := flint.New(cfg, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))))
	client := laraveltest.New(t, appearanceAppOptions(t, p, "fixture_"))
	seedReports(t, client.Context())
	list := client.Get("/manage/reports").AssertOK()
	key := list.Prop[string]("exportContext")
	list.AssertProp("gridScroll.data.0.exportContext", key)
	client.Get("/manage/reports?page=2").AssertOK().AssertProp("gridScroll.data.0.exportContext", key)
	input := url.Values{"format": {"csv"}, "mode": {"selected"}, "ids": {`["1"]`}, "exportContext": {key}}
	client.Post(exportPath, input).AssertOK().AssertSee("One")
	// Keep the same ID eligible so an empty result cannot mask a missing context check.
	if _, err := db.Exec(client.Context(), "UPDATE history_products SET team='south' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	scope = "team/south"
	client.WithHeader("Accept", "application/json").Post(exportPath, input).AssertStatus(http.StatusConflict).
		AssertSee("The list changed. Refresh your selection.").AssertHeaderMissing("Content-Disposition")
	input.Set("exportContext", client.Get("/manage/reports").AssertOK().Prop[string]("exportContext"))
	client.Post(exportPath, input).AssertOK().AssertSee("One")
}

func TestExportSelectedHTTP(t *testing.T) {
	h := exportFixture(t, true, 10000)
	list := h.client.Get("/manage/reports").AssertOK().
		AssertProp("exportFields.0", "id").AssertProp("exportFields.2", "price").AssertProp("exportMaxSelected", 2)
	input := url.Values{
		"format": {"csv"}, "mode": {"selected"}, "ids": {`["1","3"]`}, "fields": {`["price","id"]`},
		"exportContext": {list.Prop[string]("exportContext")},
	}
	response := h.client.Post(exportPath+"?sort=-price", input).AssertOK().
		AssertHeader("X-Flint-Export-Rows", "2").AssertHeader("X-Flint-Export-Skipped", "0")
	if response.Body != "price,id\n20,3\n10,1\n" {
		t.Fatalf("selected CSV: %q", response.Body)
	}
	input.Set("ids", `["1","2"]`)
	h.client.Post(exportPath, input).AssertOK().AssertSee("10,1").AssertDontSee("30,2").
		AssertHeader("X-Flint-Export-Skipped", "1")
	h.client.WithHeader("X-User", "reader").Post(exportPath, input).AssertStatus(http.StatusForbidden)
	const filter = "?filter.name=One"
	h.client.WithHeader("Accept", "application/json").Post(exportPath+filter, input).AssertStatus(http.StatusConflict).
		AssertSee("The list changed. Refresh your selection.").AssertHeaderMissing("Content-Disposition")
	input.Set("exportContext", h.client.Get("/manage/reports" + filter).AssertOK().Prop[string]("exportContext"))
	h.client.Post(exportPath+filter, input).AssertOK().AssertSee("10,1").AssertHeader("X-Flint-Export-Skipped", "1")
	input.Set("exportContext", list.Prop[string]("exportContext"))
	input.Set("ids", `["2"]`)
	h.client.WithHeader("Accept", "application/json").Post(exportPath, input).AssertStatus(http.StatusConflict).
		AssertSee("No records are available. Refresh your selection.").AssertDontSee("Two")
	h.client.Post(exportPath, url.Values{"format": {"csv"}, "fields": {`["price"]`}}).AssertOK().
		AssertSee("price\n10\n20").AssertDontSee("One")
}

func TestExportSelectionHTTPControls(t *testing.T) {
	h := exportFixture(t, false, 10000)
	key := h.client.Get("/manage/reports").AssertOK().Prop[string]("exportContext")
	input := url.Values{"format": {"csv"}, "mode": {"selected"}, "ids": {`["1"]`}, "exportContext": {key}}
	for _, field := range []string{"mode", "exportContext", "ids"} {
		value := input.Get(field)
		input.Del(field)
		h.client.Post(exportPath, input).AssertStatus(http.StatusBadRequest)
		input.Set(field, value)
	}
	input.Set("fields", `["price"]`)
	for _, field := range []string{"mode", "exportContext", "ids", "fields"} {
		value := input.Get(field)
		input.Set(field, "")
		h.client.Post(exportPath, input).AssertStatus(http.StatusBadRequest)
		input.Set(field, value)
		input.Add(field, value)
		h.client.Post(exportPath, input).AssertStatus(http.StatusBadRequest)
		input.Set(field, value)
	}
	for _, field := range []string{"ids", "fields"} {
		valid := input.Get(field)
		for _, value := range []string{"null", "[]", "[null]", "[1]", `[""]`, `["1","1"]`, `["price","price"]`, `["secret"]`} {
			input.Set(field, value)
			h.client.Post(exportPath, input).AssertStatus(http.StatusBadRequest)
		}
		input.Set(field, valid)
	}
	input.Set("mode", "all")
	h.client.Post(exportPath, input).AssertStatus(http.StatusBadRequest)
	input.Set("mode", "selected")
	input.Set("exportContext", "forged")
	h.client.WithHeader("Accept", "application/json").Post(exportPath, input).AssertStatus(http.StatusConflict).
		AssertSee("The list changed. Refresh your selection.").AssertHeaderMissing("Content-Disposition")
	input.Set("exportContext", key)
	input.Set("ids", `["1","2","3"]`)
	h.client.WithHeader("Accept", "application/json").Post(exportPath, input).AssertStatus(http.StatusUnprocessableEntity).
		AssertSee("The export is too large.").AssertHeaderMissing("Content-Disposition")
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
			cfg := panelConfig()
			cfg.BasePath, cfg.ClientFS, cfg.Journal = "/manage", nil, tc.journal
			if tc.journal != nil {
				cfg.ResolvePrincipal = nil
			}
			reports := reportResource(10000, nil, func(context.Context) error { return nil })
			p := flint.New(cfg, flint.Dashboard(), flint.CRUD(reports))
			opts := appearanceAppOptions(t, p, "fixture_")
			if tc.journal != nil {
				opts.Migrations = tc.journal.Migrations()
			}
			c := laraveltest.New(t, opts)
			if tc.journal != nil {
				c.Command("migrate --force").AssertSuccessful()
			}
			seedReports(t, c.Context())
			if tc.journal != nil {
				c.WithoutRedirects().Get("/manage/reports").AssertRedirect("/login")
				c.WithHeader("Accept", "application/json").Post(exportPath, url.Values{"format": {"csv"}}).
					AssertStatus(http.StatusUnauthorized)
				_, err := p.Records().Export(c.Context(), exportKey, operations.ExportRequest{Format: excel.CSV})
				if !errors.Is(err, flint.ErrUnauthenticated) {
					t.Fatalf("export without principal: %v", err)
				}
				return
			}
			list := c.Get("/manage/reports").AssertOK()
			result := c.Post(exportPath, url.Values{"format": {"csv"}})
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
	req := operations.ExportRequest{Format: excel.CSV, Filters: map[string]string{"name": "Absent"}}
	file, err := h.panel.Records().Export(ctx, exportKey, req)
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
	if result, err := h.panel.Records().Export(ctx, exportKey, req); err == nil || result != nil {
		t.Fatalf("audit failure released file: %v", err)
	}
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("files left %v %v", files, err)
	}
}

func TestExportByteBudget(t *testing.T) {
	h := exportFixture(t, true, 5)
	for _, format := range []excel.Format{excel.CSV, excel.XLSX} {
		result, err := h.panel.Records().Export(h.actor(), exportKey, operations.ExportRequest{Format: format})
		if result != nil || !errors.Is(err, operations.ErrExportLimit) {
			t.Fatalf("oversized %s export: %v", format, err)
		}
	}
	page, err := h.panel.History().AuditEvents(h.actor(), history.AuditFilter{Outcome: audit.Failure})
	if err != nil || len(page.Entries) != 2 {
		t.Fatalf("failure audit: %+v %v", page, err)
	}
}

func TestExportEmptySelectionBeforeByteBudget(t *testing.T) {
	for _, format := range []excel.Format{excel.CSV, excel.XLSX} {
		t.Run(string(format), func(t *testing.T) {
			h := exportFixture(t, false, 5)
			key := h.client.Get("/manage/reports").AssertOK().Prop[string]("exportContext")
			req := operations.ExportRequest{Format: format, RecordIDs: []string{"2"}}
			file, err := h.panel.Records().Export(h.actor(), exportKey, req)
			if file != nil || !errors.Is(err, operations.ErrExportSelectionEmpty) {
				t.Fatalf("inaccessible selection: %v, %v", file, err)
			}
			input := url.Values{"format": {string(format)}, "mode": {"selected"}, "ids": {`["2"]`}, "exportContext": {key}}
			h.client.WithHeader("Accept", "application/json").Post(exportPath, input).AssertStatus(http.StatusConflict).
				AssertSee("No records are available. Refresh your selection.").AssertHeaderMissing("Content-Disposition")
		})
	}
}

func TestExportCannotRollBackAudit(t *testing.T) {
	h := exportFixture(t, true, 10000)
	err := db.Transaction(h.actor(), func(tx context.Context) error {
		file, err := h.panel.Records().Export(tx, exportKey, operations.ExportRequest{Format: excel.CSV})
		if file != nil {
			_ = file.Close()
			t.Fatal("file released before commit")
		}
		return err
	})
	if !errors.Is(err, operations.ErrExportTransaction) {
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
		_, _ = h.panel.Records().Export(h.actor(), exportKey, operations.ExportRequest{Format: excel.CSV})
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
	if file, err := h.panel.Records().Export(h.actor(), "products", operations.ExportRequest{Format: excel.CSV}); file != nil ||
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
	file, err := h.panel.Records().Export(actor, exportKey, operations.ExportRequest{Format: excel.XLSX})
	if file != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled operation: %v", err)
	}
	page, err := h.panel.History().AuditEvents(h.actor(), history.AuditFilter{Outcome: audit.Failure})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].ExportRows != nil {
		t.Fatalf("cancelled audit: %+v %v", page, err)
	}
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("files left %v %v", files, err)
	}
}
