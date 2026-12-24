package e2etest_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"iter"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
)

func TestStandaloneExportCustomRoute(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	actor := flint.Principal{Namespace: "staff", Subject: "exporter"}
	reader := flint.Principal{Namespace: "staff", Subject: "reader"}
	var rowsOpened int
	access := &previewSwitchingSource{}
	access.current.Store(&flintaccess.Snapshot{
		Generation: 1, Members: []flint.Principal{actor, reader},
		Roles: []flintaccess.Role{
			{ID: "previewer", Name: "Previewer", Permissions: []string{flintaccess.Preview}},
			{ID: "viewer", Name: "Viewer", Permissions: []string{"host.list"}},
		},
		Assignments: []flintaccess.Assignment{
			{Principal: actor, RoleID: "previewer"}, {Principal: actor, RoleID: "viewer"}, {Principal: reader, RoleID: "viewer"},
		},
	})
	journal := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	panel := flint.New(flint.Config{
		Journal: journal,
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			if r.Header.Get("X-User") == "reader" {
				return reader, true, nil
			}
			return actor, true, nil
		},
	}, flintaccess.Module(flintaccess.Config{Headless: true, Source: access}),
		flint.RolePreview(), standaloneExportRoute(t, tmp, actor, &rowsOpened))
	options := appearanceAppOptions(t, panel, "fixture_")
	options.Migrations = journal.Migrations()
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	path := "/admin/host-list?prefix=A"
	client.WithHeader("X-User", "reader").Get(path).AssertStatus(403).AssertHeaderMissing("Content-Disposition")
	view := "/admin/access/preview/view/viewer/" + base64.RawURLEncoding.EncodeToString([]byte("/admin"))
	client.Get(view + "/host-list?prefix=A").AssertStatus(403).AssertHeaderMissing("Content-Disposition")
	if rowsOpened != 0 {
		t.Fatalf("denial reached host cursor %d times", rowsOpened)
	}
	assertExportDirEmpty(t, tmp)
	client.Get(path).AssertOK().AssertSee("Name\nApricot\nAvocado").AssertDontSee("Banana").
		AssertHeader("Cache-Control", "private, no-store")
	client.Get("/admin/host-list?prefix=B").AssertOK().AssertSee("Banana").AssertDontSee("Apricot")
	client.Get("/admin/host-report").AssertNotFound()
	client.Get("/admin/host-report/create").AssertNotFound()
	if rowsOpened != 2 {
		t.Fatalf("expected one cursor per approved request, got %d", rowsOpened)
	}
	assertExportDirEmpty(t, tmp)
	page, err := journal.List(client.Context(), audit.Filter{Resource: "host-report", Kind: "standalone.export"})
	if err != nil || len(page.Entries) != 3 {
		t.Fatalf("standalone audit: %+v, %v", page, err)
	}
	for i, want := range []string{audit.Success, audit.Success, audit.Denied} {
		event := page.Entries[i]
		if event.Outcome != want || event.RecordID != "" || event.HasVersion {
			t.Fatalf("unexpected standalone audit event: %+v", event)
		}
	}
}

func standaloneExportRoute(t *testing.T, tmp string, actor flint.Principal, rowsOpened *int) flint.Module {
	t.Helper()
	return flint.Module{ID: "host.standalone", Routes: []flint.Route{{
		Method: http.MethodGet, Path: "/host-list", ReadOnlyView: true, Permission: "host.list",
		Handler: func(r *web.Request) *web.Response {
			prefix := r.URL.Query().Get("prefix")
			if prefix != "A" && prefix != "B" {
				return web.Abort(http.StatusBadRequest)
			}
			source := operations.StandaloneExport{
				Key: "host-report", Headers: []string{"Name"}, Formats: []excel.Format{excel.CSV},
				Authorize: func(ctx context.Context) (string, error) {
					assertExportDirEmpty(t, tmp)
					principal, _ := flint.PrincipalFrom(ctx)
					if principal != actor {
						return "", resource.ErrForbidden
					}
					return "team/north", nil
				},
				Rows: func(_ context.Context, scope string) iter.Seq2[excel.Row, error] {
					*rowsOpened++
					return func(yield func(excel.Row, error) bool) {
						for _, name := range []string{"Apricot", "Avocado", "Banana", "Cherry"} {
							if scope == "team/north" && strings.HasPrefix(name, prefix) && !yield(excel.Row{name}, nil) {
								return
							}
						}
					}
				},
			}
			file, err := flint.From(r.Context()).Records().ExportRows(r.Context(), source, excel.CSV)
			if errors.Is(err, resource.ErrForbidden) {
				return web.Abort(http.StatusForbidden)
			}
			if err != nil {
				return web.Fail(err)
			}
			r.AfterResponse(func() { _ = file.Close() })
			return web.StreamDownload(file.Name, func(dst io.Writer) error {
				_, err := io.Copy(dst, file)
				return err
			}).WithHeader("Content-Type", file.ContentType).WithHeader("Cache-Control", "private, no-store")
		},
	}}}
}

func TestStandaloneExportBoundariesAndCleanup(t *testing.T) {
	h := exportFixture(t, true, 10000)
	ctx := h.actor()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	rows := func(context.Context, string) iter.Seq2[excel.Row, error] {
		return func(yield func(excel.Row, error) bool) {
			if yield(excel.Row{"One"}, nil) {
				yield(excel.Row{"Two"}, nil)
			}
		}
	}
	spec := operations.StandaloneExport{
		Key: "host-report", Headers: []string{"Name"}, Formats: []excel.Format{excel.CSV, excel.XLSX},
		Authorize: func(context.Context) (string, error) { return "team/north", nil }, Rows: rows,
		MaxRows: 2, MaxBytes: 10000,
	}
	assertStandaloneExportFormats(t, h, spec)
	assertStandaloneExportFailures(t, h, tmp, spec)
	assertStandaloneExportIdentityAndCancellation(t, h, tmp, spec)
	if _, err := db.Exec(ctx, "DROP TABLE audit_events"); err != nil {
		t.Fatal(err)
	}
	if file, err := h.panel.Records().ExportRows(ctx, spec, excel.CSV); file != nil || err == nil {
		t.Fatalf("audit failure released a file: file=%v err=%v", file, err)
	}
	assertExportDirEmpty(t, tmp)
}

func assertStandaloneExportFormats(t *testing.T, h historyFixture, spec operations.StandaloneExport) {
	t.Helper()
	ctx := h.actor()
	for _, format := range spec.Formats {
		file, err := h.panel.Records().ExportRows(ctx, spec, format)
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(file)
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || file.Rows != 2 || int64(len(data)) != file.Size {
			t.Fatalf("invalid prepared download: %v %v %+v", readErr, closeErr, file)
		}
		if format == excel.XLSX {
			book, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"[Content_Types].xml", "xl/workbook.xml", "xl/worksheets/sheet1.xml"} {
				part, err := book.Open(name)
				if err != nil {
					t.Fatalf("XLSX missing %s: %v", name, err)
				}
				_ = part.Close()
			}
		}
	}
}

func assertStandaloneExportFailures(t *testing.T, h historyFixture, tmp string, spec operations.StandaloneExport) {
	t.Helper()
	ctx := h.actor()
	cursorErr := errors.New("cursor failed")
	badHeader := spec
	badHeader.Headers = []string{"=Invalid CSV header"}
	badHeader.Rows = func(context.Context, string) iter.Seq2[excel.Row, error] {
		t.Fatal("encoder rejected headers after opening the source")
		return nil
	}
	if file, err := h.panel.Records().ExportRows(ctx, badHeader, excel.CSV); file != nil || !errors.Is(err, excel.ErrInvalid) {
		t.Fatalf("unsupported CSV header released file=%v err=%v", file, err)
	}
	assertExportDirEmpty(t, tmp)

	for _, test := range []struct {
		name   string
		change func(*operations.StandaloneExport)
		err    error
	}{
		{"row budget", func(s *operations.StandaloneExport) { s.MaxRows = 1 }, operations.ErrExportLimit},
		{"byte budget", func(s *operations.StandaloneExport) { s.MaxBytes = 2 }, operations.ErrExportLimit},
		{"cursor failure", func(s *operations.StandaloneExport) {
			s.Rows = func(context.Context, string) iter.Seq2[excel.Row, error] {
				return func(yield func(excel.Row, error) bool) {
					if yield(excel.Row{"One"}, nil) {
						yield(nil, cursorErr)
					}
				}
			}
		}, cursorErr},
	} {
		t.Run(test.name, func(t *testing.T) {
			scenario := spec
			test.change(&scenario)
			file, err := h.panel.Records().ExportRows(ctx, scenario, excel.CSV)
			if file != nil || !errors.Is(err, test.err) {
				t.Fatalf("partial export escaped: file=%v err=%v", file, err)
			}
			assertExportDirEmpty(t, tmp)
		})
	}
	page, err := h.journal.List(ctx, audit.Filter{Resource: "host-report", Kind: "standalone.export", Outcome: audit.Failure})
	if err != nil || len(page.Entries) != 4 {
		t.Fatalf("standalone failure audit: %+v, %v", page, err)
	}
}

func assertStandaloneExportIdentityAndCancellation(t *testing.T, h historyFixture, tmp string, spec operations.StandaloneExport) {
	t.Helper()
	ctx := h.actor()
	never := spec
	never.Authorize = func(context.Context) (string, error) {
		t.Fatal("unauthenticated export reached the host policy")
		return "", resource.ErrForbidden
	}
	file, err := h.panel.Records().ExportRows(h.client.Context(), never, excel.CSV)
	if file != nil || !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("unverified export: file=%v err=%v", file, err)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cancelDuringCursor := spec
	cancelDuringCursor.Rows = func(context.Context, string) iter.Seq2[excel.Row, error] {
		return func(yield func(excel.Row, error) bool) {
			if yield(excel.Row{"One"}, nil) {
				cancel()
				yield(excel.Row{"Two"}, nil)
			}
		}
	}
	if file, err := h.panel.Records().ExportRows(
		cancelCtx, cancelDuringCursor, excel.CSV,
	); file != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled export: file=%v err=%v", file, err)
	}
	assertExportDirEmpty(t, tmp)
}

func TestStandaloneExportReleasesSQLiteCursor(t *testing.T) {
	h := exportFixture(t, true, 10000)
	ctx, cancel := context.WithTimeout(h.actor(), 5*time.Second)
	defer cancel()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	pool := db.From(ctx).Pool()
	pool.SetMaxOpenConns(1)
	// A TEMP table also proves that the subsequent read uses the same SQLite connection.
	const setup = "CREATE TEMP TABLE export_cursor_source AS SELECT id, name FROM history_products"
	if _, err := db.Exec(ctx, setup); err != nil {
		t.Fatal(err)
	}

	var read int
	var sourceClosed bool
	spec := operations.StandaloneExport{
		Key: "cursor-report", Headers: []string{"Name"}, Formats: []excel.Format{excel.XLSX},
		Authorize: func(context.Context) (string, error) { return "", nil },
		MaxRows:   1, MaxBytes: 10000,
		Rows: func(ctx context.Context, _ string) iter.Seq2[excel.Row, error] {
			return func(yield func(excel.Row, error) bool) {
				defer func() { sourceClosed = true }()
				for row, err := range db.Cursor[struct{ Name string }](ctx, "SELECT name FROM export_cursor_source ORDER BY id") {
					if err != nil {
						yield(nil, err)
						return
					}
					if stats := pool.Stats(); stats.InUse != 1 || stats.MaxOpenConnections != 1 {
						t.Fatalf("cursor did not hold the only pool connection: %+v", stats)
					}
					read++
					if !yield(excel.Row{row.Name}, nil) {
						return
					}
				}
			}
		},
	}
	file, err := h.panel.Records().ExportRows(ctx, spec, excel.XLSX)
	if file != nil || !errors.Is(err, operations.ErrExportLimit) {
		if file != nil {
			_ = file.Close()
		}
		t.Fatalf("row limit did not stop the real cursor: file=%v err=%v", file, err)
	}
	if !sourceClosed || read != 2 || pool.Stats().InUse != 0 {
		t.Fatalf("cursor did not stop before the third row and release the connection: closed=%t read=%d", sourceClosed, read)
	}
	count, err := db.SelectOne[int](ctx, "SELECT COUNT(*) FROM export_cursor_source")
	if err != nil || count != 3 {
		t.Fatalf("same-connection query after stopping the cursor: count=%d err=%v", count, err)
	}
	entries, err := h.journal.List(ctx, audit.Filter{Resource: spec.Key, Kind: "standalone.export", Outcome: audit.Failure})
	if err != nil || len(entries.Entries) != 1 {
		t.Fatalf("failure journal after releasing the cursor: %+v, err=%v", entries, err)
	}
	assertExportDirEmpty(t, tmp)
}

func TestStandaloneExportCSVOptions(t *testing.T) {
	h := exportFixture(t, true, 10000)
	ctx := h.actor()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	var opened int
	spec := operations.StandaloneExport{
		Key: "option-report", Headers: []string{"ID", "Name"}, Formats: []excel.Format{excel.CSV, excel.XLSX},
		Authorize: func(context.Context) (string, error) { return "", nil },
		Rows: func(context.Context, string) iter.Seq2[excel.Row, error] {
			opened++
			return func(yield func(excel.Row, error) bool) { yield(excel.Row{7, "A; B"}, nil) }
		},
	}
	checkCSVOptionFailures(t, h, spec)
	if opened != 0 {
		t.Fatalf("bad options opened %d row sources", opened)
	}
	assertExportDirEmpty(t, tmp)

	file, err := h.panel.Records().ExportRows(ctx, spec, excel.CSV)
	if body := readStandaloneExport(t, file, err); string(body) != "ID,Name\n7,A; B\n" {
		t.Fatalf("legacy CSV default changed: %q", body)
	}
	file, err = h.panel.Records().ExportRows(ctx, spec, excel.CSV, excel.FormatOptions{CSVDelimiter: ';'})
	if body := readStandaloneExport(t, file, err); string(body) != "ID;Name\n7;\"A; B\"\n" {
		t.Fatalf("expected a semicolon and a quoted value: %q", body)
	}
	assertStandaloneXLSXWithOptions(t, h, spec)
	if opened != 3 {
		t.Fatalf("expected one row source per valid export, got %d", opened)
	}
	assertExportDirEmpty(t, tmp)
}

func checkCSVOptionFailures(t *testing.T, h historyFixture, spec operations.StandaloneExport) {
	t.Helper()
	for _, choice := range []struct {
		format excel.Format
		delim  rune
	}{{excel.CSV, '"'}, {excel.XLSX, ';'}} {
		file, err := h.panel.Records().ExportRows(h.actor(), spec, choice.format, excel.FormatOptions{CSVDelimiter: choice.delim})
		if file != nil {
			_ = file.Close()
			t.Fatalf("invalid %s option delivered a file", choice.format)
		}
		if !errors.Is(err, excel.ErrInvalid) {
			t.Fatalf("invalid %s option did not surface as a codec error: %v", choice.format, err)
		}
	}
}

func assertStandaloneXLSXWithOptions(t *testing.T, h historyFixture, spec operations.StandaloneExport) {
	t.Helper()
	ctx := h.actor()
	file, err := h.panel.Records().ExportRows(ctx, spec, excel.XLSX, excel.FormatOptions{})
	body := readStandaloneExport(t, file, err)
	var rows int
	err = excel.Read(ctx, bytes.NewReader(body), int64(len(body)), excel.XLSX, excel.ReadOptions{Headers: spec.Headers},
		func(record excel.Record) error {
			rows++
			if !slices.Equal(record.Values, []string{"7", "A; B"}) {
				t.Fatalf("unexpected XLSX record: %+v", record)
			}
			return nil
		})
	if err != nil || rows != 1 {
		t.Fatalf("XLSX roundtrip changed: rows=%d err=%v", rows, err)
	}
}

func readStandaloneExport(t *testing.T, file *operations.ExportFile, err error) []byte {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		t.Fatalf("download read=%v, close=%v", readErr, closeErr)
	}
	return body
}

func assertExportDirEmpty(t *testing.T, tmp string) {
	t.Helper()
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("private temporary exports remain: %v %v", files, err)
	}
}
