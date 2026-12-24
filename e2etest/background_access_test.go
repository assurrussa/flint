package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
)

func TestQueuedExportRevokedBeforeWorker(t *testing.T) {
	t.Parallel()
	f := newNoticeFixture(t)
	op, err := f.panel.Operations().QueueExport(f.actor(), exportKey, operations.QueueExportRequest{
		IdempotencyKey: "before-worker", Request: operations.ExportRequest{Format: excel.CSV},
	})
	if err != nil || op.Status != operations.Queued {
		t.Fatalf("queue: %+v, %v", op, err)
	}
	f.canExport = false
	f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	result, err := f.panel.Operations().Read(f.actor(), op.ID)
	if err != nil || result.Status != operations.Failed || result.Code != "forbidden" ||
		result.Attempt != 1 || result.Processed != 0 || result.Rows != 0 {
		t.Fatalf("revoked job: %+v, %v", result, err)
	}
	if n, err := db.Table("notice_op_objects").Count(f.actor()); err != nil || n != 0 {
		t.Fatalf("private objects: %d, %v", n, err)
	}
	f.canExport = true
	f.client.GetJSON("/manage/operations/" + op.ID + "/download").AssertStatus(http.StatusNotFound).
		AssertHeaderMissing("Content-Disposition")
}

func TestQueuedExportRevokedAfterReady(t *testing.T) {
	t.Parallel()
	f := newNoticeFixture(t)
	id := f.submit(t, "before-download", "1")
	path := "/manage/operations/" + id + "/download"
	f.client.Get(path).AssertOK().AssertSee("1,One,10").AssertHeader("Cache-Control", "private, no-store")
	f.canExport = false
	f.client.GetJSON(path).AssertStatus(http.StatusForbidden).AssertJSONPath("code", "forbidden").
		AssertHeaderMissing("Content-Disposition").AssertDontSee("1,One,10")
	if file, err := f.panel.Operations().OpenExport(f.actor(), id); file != nil || !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked download: %v, %v", file, err)
	}
}

func TestQueuedExportHiddenIDChanges(t *testing.T) {
	t.Parallel()
	h := operationFixture(t, nil, "", nil)
	ctx := h.actor()
	op, err := h.panel.Operations().QueueExport(ctx, exportKey, operations.QueueExportRequest{
		IdempotencyKey: "price-only", Request: operations.ExportRequest{
			Format: excel.CSV, Fields: []string{"price"}, RecordIDs: []string{"1", "2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	path := "/backoffice/operations/" + op.ID + "/download"
	before := h.client.Get(path).AssertOK().Body
	// Swap the visible row without changing the selected CSV cells or row count.
	const swap = "UPDATE history_products SET price=10, team=CASE id WHEN 1 THEN 'south' ELSE 'north' END WHERE id IN (1,2)"
	if _, err := db.Exec(ctx, swap); err != nil {
		t.Fatal(err)
	}
	list := h.client.Get("/backoffice/reports").AssertOK()
	after := h.client.Post(list.Prop[string]("exportUrl"), url.Values{
		"format": {"csv"}, "mode": {"selected"}, "fields": {`["price"]`}, "ids": {`["1","2"]`},
		"exportContext": {list.Prop[string]("exportContext")},
	}).AssertOK().Body
	if before != "price\n10\n" || after != before {
		t.Fatalf("expected identical CSV: before %q, after %q", before, after)
	}
	h.client.GetJSON(path).AssertStatus(http.StatusConflict).AssertJSONPath("code", "export_stale").
		AssertHeaderMissing("Content-Disposition")
	result, err := h.panel.Operations().Read(ctx, op.ID)
	if err != nil || result.Status != operations.Expired || result.Code != "export_stale" {
		t.Fatalf("replaced row: %+v, %v", result, err)
	}
}

func TestQueuedExportRejectsLossyFilter(t *testing.T) {
	t.Parallel()
	h := operationFixture(t, nil, "", nil)
	ctx := h.actor()
	req := operations.QueueExportRequest{
		IdempotencyKey: "filter",
		Request: operations.ExportRequest{
			Format: excel.CSV, Filters: map[string]string{"name": "\xff"},
		},
	}
	if _, err := h.panel.Operations().QueueExport(ctx, exportKey, req); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Errorf("invalid filter from Go: %v", err)
	}
	h.client.WithHeader("Idempotency-Key", "http-filter").Post(
		"/backoffice/reports/export/queue?filter.name=%FF", url.Values{"format": {"csv"}},
	).AssertStatus(http.StatusUnprocessableEntity)
	if page, err := h.panel.Operations().List(ctx, operations.Query{}); err != nil || len(page.Items) != 0 {
		t.Fatalf("invalid filters created operations: %+v, %v", page, err)
	}
	// A literal replacement character is valid input and must keep its own meaning.
	req.Request.Filters["name"] = "\ufffd"
	if _, err := h.panel.Operations().QueueExport(ctx, exportKey, req); err != nil {
		t.Fatalf("valid Unicode filter: %v", err)
	}
}

func TestQueuedExportSelectionLimitHTTP(t *testing.T) {
	t.Parallel()
	h := operationFixture(t, nil, "", nil)
	list := h.client.Get("/backoffice/reports").AssertOK().AssertProp("exportMaxSelected", 500)
	path := list.Prop[string]("exportQueueUrl")
	ids := make([]string, 501)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	input := func(n int) url.Values {
		t.Helper()
		encoded, err := json.Marshal(ids[:n])
		if err != nil {
			t.Fatal(err)
		}
		return url.Values{
			"format": {"csv"}, "mode": {"selected"}, "ids": {string(encoded)},
			"exportContext": {list.Prop[string]("exportContext")},
		}
	}
	h.client.WithHeader("Idempotency-Key", "limit").Post(path, input(501)).
		AssertStatus(http.StatusRequestEntityTooLarge).AssertJSONPath("code", "export_limit")
	if page, err := h.panel.Operations().List(h.actor(), operations.Query{}); err != nil || len(page.Items) != 0 {
		t.Fatalf("rejected command created an operation: %+v, %v", page, err)
	}
	h.client.WithHeader("Idempotency-Key", "limit").Post(path, input(500)).
		AssertStatus(http.StatusAccepted).AssertJSONPath("status", operations.Queued).AssertJSONPath("total", 500)
}

func TestQueuedExportWithoutModule(t *testing.T) {
	t.Parallel()
	def, opts := reportDefinition(10000, nil, nil)
	opts.Export.AllowQueue()
	h := newReportFixture(t, false, flint.Model(withOptions(def, opts)))
	h.client.Get("/manage/reports").AssertOK().AssertDontSee("exportQueueUrl").AssertDontSee("operationCenter")
	form := url.Values{"format": {"csv"}}
	h.client.Post(exportPath, form).AssertOK().AssertSee("1,One,10")
	h.client.WithHeader("Idempotency-Key", "disabled").Post(exportPath+"/queue", form).AssertStatus(http.StatusNotFound)
	h.client.GetJSON("/manage/operations").AssertStatus(http.StatusNotFound)
	_, err := h.panel.Operations().QueueExport(h.actor(), exportKey, operations.QueueExportRequest{
		IdempotencyKey: "disabled", Request: operations.ExportRequest{Format: excel.CSV},
	})
	if !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("queue without module: %v", err)
	}
}

func TestBackgroundOperationsRejectUnsafeConfiguration(t *testing.T) {
	cfg := flint.Config{Authorize: func(context.Context, flint.Principal) error { return nil }}
	for _, driver := range []string{"sync", "discard"} {
		t.Run(driver, func(t *testing.T) {
			module := operations.Module(operations.Config{Connection: driver})
			assertStartupError(t, flint.New(cfg, flint.Dashboard(), module), "require a durable queue")
		})
	}
	t.Run("public disk", func(t *testing.T) {
		module := operations.Module(operations.Config{Connection: "database", Disk: "public"})
		assertStartupError(t, flint.New(cfg, flint.Dashboard(), module), "require private storage")
	})
}

func TestBackgroundRejectsPublicBucket(t *testing.T) {
	const publicURL = "https://public.example.test"
	for name, disk := range map[string]config.Disk{
		"cloud": config.CloudDisk{URL: publicURL, Bucket: "files", Endpoint: "https://example.test"},
		"s3":    config.S3Disk{URL: publicURL, Bucket: "files", Region: "us-west-2"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := flint.Config{Authorize: func(context.Context, flint.Principal) error { return nil }}
			module := operations.Module(operations.Config{Connection: "database", Disk: "files"})
			opts := appearanceAppOptions(t, flint.New(cfg, flint.Dashboard(), module), "files_")
			opts.Configure = func(c *config.Config, _ *config.Env) { c.Filesystems.Disks["files"] = disk }
			app, err := laravel.New(opts)
			if app != nil {
				t.Cleanup(func() { _ = app.Close() })
			}
			if err == nil || !strings.Contains(err.Error(), "require private storage") {
				t.Fatalf("public bucket should fail at startup: %v", err)
			}
		})
	}
}

func TestBackgroundStartupContracts(t *testing.T) {
	t.Parallel()
	module := operations.Module(operations.Config{Connection: "database"})
	cfg := flint.Config{Authorize: func(context.Context, flint.Principal) error { return nil }}
	def, opts := reportDefinition(10000, nil, nil)
	def.Key = "operations"
	catalog := flint.CRUD(flint.Model(withOptions(def, opts)))
	assertStartupError(t, flint.New(cfg, catalog, module), "reserve /operations")
	cfg.ClientFS = testClient(9)
	assertStartupError(t, flint.New(cfg, flint.Dashboard(), module), "Flint/Operations")
	assertStartupError(t, flint.New(flint.Config{}, flint.Dashboard(), module), "panel authorization is required")
	assertStartupError(t, flint.New(flint.Config{}, adminauth.Module(), flint.Dashboard(), module),
		"require Config.Authorize or Access")
}
