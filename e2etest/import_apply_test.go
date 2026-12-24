package e2etest_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	applyKey  = "catalog"
	applyFile = "name,price\nOne,99\nThree,20\nNew,0\n"
)

type importPolicy struct {
	include func(context.Context, string, string) bool
	deny    resource.Operation
	hook    func(context.Context, resource.Operation, historyProduct) error
	invalid bool
	replica string
}

func applyFixture(t *testing.T, policy *importPolicy) historyFixture {
	t.Helper()
	j := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	cfg := flint.Config{
		BasePath: "/manage", Journal: j,
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	if policy.replica != "" {
		cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "staff"}, true, nil
		}
		cfg.Authorize = func(ctx context.Context, _ flint.Principal) error {
			ok, err := db.Table("current_staff").WhereEq("id", 1).Exists(ctx)
			if err != nil {
				return err
			}
			if !ok {
				return resource.ErrForbidden
			}
			return nil
		}
	}
	def := flint.Resource[historyProduct]{
		Key: applyKey, Title: "Catalog", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable()),
		},
	}
	opts := modelOptions[historyProduct]{
		Scope: func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] { return q },
		Authorize: func(_ context.Context, op resource.Operation, _ *historyProduct) error {
			if op == policy.deny {
				return resource.ErrForbidden
			}
			return nil
		},
		History: history.For[historyProduct]().Fields("name", "price").TrackActions().When(policy.include),
		Import: operations.Import[historyProduct]().Fields("name", "price").MatchBy("name").Unique("name").
			AllowCreate().AllowUpdate().AllowApply().Authorize(func(context.Context) error { return nil }),
		AfterWrite: policy.hook,
		ValidateCreate: func(context.Context, historyProduct) (validation.Errors, error) {
			if policy.invalid {
				return nil, &resource.ValidationError{Fields: map[string]string{"price": "Check the price."}}
			}
			return nil, nil
		},
	}
	if policy.replica != "" {
		opts.Export = operations.Export[historyProduct]().Fields("name", "price").Formats(excel.CSV).
			Authorize(func(context.Context) error { return nil })
	}
	p := flint.New(cfg, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))))
	app := appearanceAppOptions(t, p, "fixture_")
	if policy.replica != "" {
		app.Env = app.Env.With(map[string]string{"DB_READ_HOSTS": policy.replica, "DB_STICKY": "false"})
	}
	app.Migrations = j.Migrations()
	c := laraveltest.New(t, app)
	c.Command("migrate --force").AssertSuccessful()
	seedReports(t, c.Context())
	if _, err := db.Exec(c.Context(), "CREATE UNIQUE INDEX history_products_name ON history_products(name)"); err != nil {
		t.Fatal(err)
	}
	return historyFixture{client: c, panel: p, journal: j}
}

func confirmFile(t *testing.T, h historyFixture, file string) operations.ImportApplyRequest {
	t.Helper()
	req := importRequest(file)
	preview, err := h.panel.Records().PreviewImport(h.actor(), applyKey, req)
	if err != nil || preview.Confirmation == "" || preview.ErrorCount != 0 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	req.Mapping = preview.Mapping
	return operations.ImportApplyRequest{Request: req, Confirmation: preview.Confirmation}
}

func replicaFixture(t *testing.T) historyFixture {
	t.Helper()
	url := "sqlite://" + filepath.Join(t.TempDir(), "replica.sqlite")
	replica, err := db.Open(db.Config{URL: url}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = replica.Close() })
	h := applyFixture(t, &importPolicy{replica: url})
	for _, ctx := range []context.Context{replica.Context(h.actor()), db.Writer(h.actor())} {
		if _, err := db.Exec(ctx, "CREATE TABLE current_staff (id INTEGER PRIMARY KEY)"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, "INSERT INTO current_staff (id) VALUES (1)"); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func revokeStaffOnWriter(t *testing.T, h historyFixture) {
	t.Helper()
	if _, err := db.Exec(h.actor(), "DELETE FROM current_staff"); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Table("current_staff").Exists(db.TrackWrites(h.actor())); err != nil || !ok {
		t.Fatalf("expected a stale staff grant on the replica: %v", err)
	}
}

func TestExportChecksStaffOnWriter(t *testing.T) {
	t.Parallel()
	h := replicaFixture(t)
	const endpoint = "/manage/catalog/export"
	input := url.Values{"format": {"csv"}}
	h.client.Post(endpoint, input).AssertOK().AssertSee("One,10")
	revokeStaffOnWriter(t, h)
	h.client.Post(endpoint, input).AssertStatus(http.StatusForbidden)
	req := operations.ExportRequest{Format: excel.CSV, RecordIDs: []string{"1"}}
	file, err := h.panel.Records().Export(db.TrackWrites(h.actor()), applyKey, req)
	if file != nil || !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("export after staff revocation: %v %v", file, err)
	}
}

func TestImportChecksStaffOnWriter(t *testing.T) {
	t.Parallel()
	h := replicaFixture(t)
	in := confirmFile(t, h, applyFile)
	revokeStaffOnWriter(t, h)
	if _, err := h.panel.Records().PreviewImport(
		db.TrackWrites(h.actor()), applyKey, in.Request,
	); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("preview after staff revocation: %v", err)
	}
	if _, err := h.panel.Records().ApplyImport(db.TrackWrites(h.actor()), applyKey, in); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("apply after staff revocation: %v", err)
	}
	for _, endpoint := range []string{"preview", "apply"} {
		h.client.Post("/manage/catalog/import/"+endpoint, nil).AssertStatus(http.StatusForbidden)
	}
	if n, err := db.Table("history_products").Count(db.Writer(h.actor())); err != nil || n != 3 {
		t.Fatalf("unexpected write after staff revocation: %d products, %v", n, err)
	}
}

func TestApplyImportOutsideHTTP(t *testing.T) {
	t.Parallel()
	policy := &importPolicy{include: func(context.Context, string, string) bool { return false }}
	h := applyFixture(t, policy)
	in := confirmFile(t, h, applyFile)
	ctx := h.actor()
	report, err := h.panel.Records().ApplyImport(ctx, applyKey, in)
	if err != nil || report.Total != 3 || report.Created != 1 || report.Updated != 1 || report.Unchanged != 1 ||
		!reflect.DeepEqual(report.Rows, []operations.ImportResult{
			{Number: 2, Status: "updated"}, {Number: 3, Status: "unchanged"}, {Number: 4, Status: "created"},
		}) {
		t.Fatalf("apply: %+v %v", report, err)
	}
	replayed, err := h.panel.Records().ApplyImport(ctx, applyKey, in)
	if err != nil || !reflect.DeepEqual(report, replayed) {
		t.Fatalf("replay: %+v %v", replayed, err)
	}
	for _, op := range []resource.Operation{resource.List, resource.Import, resource.Create, resource.Update} {
		policy.deny = op
		if _, err := h.panel.Records().ApplyImport(ctx, applyKey, in); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("replay without %s: %v", op, err)
		}
	}
	policy.deny = ""
	entries, err := db.Table("audit_events").OrderBy("id").Get[struct{ Action, GroupID, Source string }](ctx)
	if err != nil || len(entries) != 2 || entries[0].GroupID == "" || entries[0] != entries[1] ||
		entries[0].Action != "import" || entries[0].Source != audit.API {
		t.Fatalf("journal: %+v %v", entries, err)
	}
	rows, err := model.Query[historyProduct]().OrderBy("id").Get(ctx)
	if err != nil || len(rows) != 4 || rows[0].Revision != 2 || rows[0].Price != 99 || rows[0].Secret != "private" ||
		rows[2].Revision != 1 || rows[3].Name != "New" || rows[3].Revision != 1 {
		t.Fatalf("stored: %+v %v", rows, err)
	}
}

func TestApplyImportRequiresVerifiedInputsAndCurrentPolicy(t *testing.T) {
	t.Parallel()
	policy := new(importPolicy)
	h := applyFixture(t, policy)
	in := confirmFile(t, h, applyFile)
	if _, err := h.panel.Records().ApplyImport(h.client.Context(), applyKey, in); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal(err)
	}
	if _, err := h.panel.Records().ApplyImport(h.actor(), "missing", in); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatal(err)
	}
	other := flint.WithPrincipal(h.client.Context(), flint.Principal{Namespace: "staff", Subject: "other"})
	if _, err := h.panel.Records().ApplyImport(other, applyKey, in); !errors.Is(err, operations.ErrImportStale) {
		t.Fatalf("wrong actor: %v", err)
	}
	changed := in
	changed.Mapping = maps.Clone(in.Mapping)
	changed.Mapping["name"], changed.Mapping["price"] = 2, 1
	if _, err := h.panel.Records().ApplyImport(h.actor(), applyKey, changed); !errors.Is(err, operations.ErrImportStale) {
		t.Fatalf("changed mapping: %v", err)
	}
	changed.Request = importRequest(strings.Replace(applyFile, "99", "98", 1))
	if _, err := h.panel.Records().ApplyImport(h.actor(), applyKey, changed); !errors.Is(err, operations.ErrImportStale) {
		t.Fatalf("changed file: %v", err)
	}
	for _, op := range []resource.Operation{resource.List, resource.Import, resource.Create, resource.Update} {
		policy.deny = op
		if _, err := h.panel.Records().ApplyImport(h.actor(), applyKey, in); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("revoked %s: %v", op, err)
		}
	}
	checkImportRollback(t, h, 1)
}

func checkImportRollback(t *testing.T, h historyFixture, thirdRevision int64) {
	t.Helper()
	for _, table := range []string{"audit_events", "audit_versions", "fixture_import_results"} {
		if n, err := db.Table(table).Count(h.actor()); err != nil || n != 0 {
			t.Fatalf("partial %s: %d %v", table, n, err)
		}
	}
	rows, err := model.Query[historyProduct]().OrderBy("id").Get(h.actor())
	if err != nil || len(rows) != 3 || rows[0].Revision != 1 || rows[0].Price != 10 ||
		rows[2].Revision != thirdRevision || rows[2].Price != 20 {
		t.Fatalf("partial writes: %+v %v", rows, err)
	}
}

func TestApplyImportRejectsEarlyHookChangingNextRow(t *testing.T) {
	t.Parallel()
	h := applyFixture(t, &importPolicy{hook: func(ctx context.Context, _ resource.Operation, row historyProduct) error {
		if row.ID == 1 {
			// The next update would appear unchanged, leaving no revision or audit event.
			_, err := db.Exec(ctx, "UPDATE history_products SET price=88 WHERE id=3")
			return err
		}
		return nil
	}})
	in := confirmFile(t, h, "name,price\nOne,99\nThree,88\n")
	got, err := h.panel.Records().ApplyImport(h.actor(), applyKey, in)
	if !errors.Is(err, operations.ErrImportStale) || len(got.Rows) != 2 ||
		got.Rows[0].Status != "not_applied" || got.Rows[1].Status != "conflict" {
		t.Fatalf("expected rollback on second row: %+v %v", got, err)
	}
	checkImportRollback(t, h, 1)
}

func failImportWrite(ctx context.Context, op resource.Operation, stage string) error {
	if op == resource.Create {
		switch stage {
		case "hook":
			return errors.New("last write failed")
		case "late-key":
			_, err := db.Exec(ctx, "UPDATE history_products SET name='Moved' WHERE id=1")
			return err
		case "late-revision":
			_, err := db.Exec(ctx, "UPDATE history_products SET revision=revision+1 WHERE id=1")
			return err
		case "late-price":
			_, err := db.Exec(ctx, "UPDATE history_products SET price=1 WHERE id=1")
			return err
		case "late-delete":
			_, err := db.Exec(ctx, "DELETE FROM history_products WHERE id=3")
			return err
		}
	}
	if op == resource.Update {
		switch stage {
		case "revision":
			_, err := db.Exec(ctx, "UPDATE history_products SET revision=2 WHERE id=3")
			return err
		case "key":
			_, err := db.Exec(ctx, "INSERT INTO history_products (name,price,revision) VALUES ('New',7,1)")
			return err
		}
	}
	return nil
}

func installImportFailure(t *testing.T, ctx context.Context, stage string) func() {
	t.Helper()
	var trigger string
	switch stage {
	case "audit":
		trigger = "BEFORE INSERT ON audit_versions WHEN (SELECT COUNT(*) FROM audit_versions)>0"
	case "receipt":
		trigger = "BEFORE UPDATE ON fixture_import_results"
	default:
		return func() {}
	}
	if _, err := db.Exec(ctx, "CREATE TRIGGER fail_import "+trigger+" BEGIN SELECT RAISE(ABORT, 'stop'); END"); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := db.Exec(ctx, "DROP TRIGGER fail_import"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestApplyImportRollsBackEntireFile(t *testing.T) {
	stages := []string{"hook", "audit", "receipt", "revision", "key", "late-key", "late-revision", "late-price", "late-delete"}
	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			failure := stage
			h := applyFixture(t, &importPolicy{hook: func(ctx context.Context, op resource.Operation, _ historyProduct) error {
				return failImportWrite(ctx, op, failure)
			}})
			in := confirmFile(t, h, applyFile)
			ctx := h.actor()
			clearFailure := installImportFailure(t, ctx, stage)
			got, err := h.panel.Records().ApplyImport(ctx, applyKey, in)
			if err == nil || got.Updated != 0 || got.Created != 0 {
				t.Fatalf("partial success: %+v %v", got, err)
			}
			if (stage == "revision" || stage == "key") && (!errors.Is(err, operations.ErrImportStale) || got.Total != 3 ||
				got.Rows[0].Status != "not_applied" || len(got.Errors) != 1) {
				t.Fatalf("conflict: %+v %v", got, err)
			}
			conflictRow := 0
			if stage == "late-delete" {
				conflictRow = 1
			}
			if strings.HasPrefix(stage, "late-") && (!errors.Is(err, operations.ErrImportStale) || len(got.Rows) != 3 ||
				got.ErrorCount != 1 || len(got.Errors) != 1 || got.Rows[2].Status != "not_applied" ||
				got.Rows[conflictRow].Status != "conflict" || got.Errors[0].Number != conflictRow+2) {
				t.Fatalf("later hook changed earlier record: %+v %v", got, err)
			}
			checkImportRollback(t, h, 1)
			failure = ""
			clearFailure()
			if _, err := h.panel.Records().ApplyImport(ctx, applyKey, in); err != nil {
				t.Fatalf("retry after rollback: %v", err)
			}
		})
	}
}

func TestApplyImportCountsAllErrors(t *testing.T) {
	t.Parallel()
	policy := new(importPolicy)
	h := applyFixture(t, policy)
	var file strings.Builder
	_, _ = file.WriteString("name,price\n")
	for i := range 101 {
		fmt.Fprintf(&file, "Item-%d,100\n", i)
	}
	in := confirmFile(t, h, file.String())
	policy.invalid = true
	got, err := h.panel.Records().ApplyImport(h.actor(), applyKey, in)
	if !errors.Is(err, operations.ErrImportStale) || got.ErrorCount != 101 || len(got.Errors) != 100 ||
		len(got.Rows) != 101 || got.Rows[100].Status != "invalid" {
		t.Fatalf("truncated error count: %+v %v", got, err)
	}
	checkImportRollback(t, h, 1)
}

func TestApplyImportChecksLastRevision(t *testing.T) {
	t.Parallel()
	h := applyFixture(t, new(importPolicy))
	var text strings.Builder
	_, _ = text.WriteString("name,price\n")
	for i := range 65 {
		fmt.Fprintf(&text, "Item-%d,100\n", i)
	}
	_, _ = text.WriteString("Three,20\n")
	in := confirmFile(t, h, text.String())
	if _, err := db.Exec(h.actor(), "UPDATE history_products SET revision=2 WHERE id=3"); err != nil {
		t.Fatal(err)
	}
	got, err := h.panel.Records().ApplyImport(h.actor(), applyKey, in)
	if !errors.Is(err, operations.ErrImportStale) || got.Total != 66 || got.Created != 0 {
		t.Fatalf("stale: %+v %v", got, err)
	}
	checkImportRollback(t, h, 2)
}

func TestConcurrentApplyImport(t *testing.T) {
	t.Parallel()
	h := applyFixture(t, new(importPolicy))
	first := confirmFile(t, h, applyFile)
	second := confirmFile(t, h, applyFile)
	ctx := h.actor()
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 3)
	for _, in := range []operations.ImportApplyRequest{first, first, second} {
		wg.Go(func() {
			<-start
			_, err := h.panel.Records().ApplyImport(ctx, applyKey, in)
			results <- err
		})
	}
	close(start)
	wg.Wait()
	close(results)
	var stale int
	for err := range results {
		if errors.Is(err, operations.ErrImportStale) {
			stale++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if stale < 1 || stale > 2 {
		t.Fatalf("competing imports: %d stale", stale)
	}
	if n, err := db.Table("audit_events").Count(ctx); err != nil || n != 2 {
		t.Fatalf("duplicate writes: %d %v", n, err)
	}
	if n, err := db.Table("fixture_import_results").Count(ctx); err != nil || n != 1 {
		t.Fatalf("duplicate claims: %d %v", n, err)
	}
}

func TestImportPreviewOnlyDoesNotEnableWrites(t *testing.T) {
	t.Parallel()
	allowed := true
	h := importPanel(t, &allowed)
	in := importRequest("name,price\nOne,99\n")
	p, err := h.panel.Records().PreviewImport(h.actor(), applyKey, in)
	if err != nil || !p.Ready || p.ErrorCount != 0 || p.Confirmation != "" {
		t.Fatalf("preview-only: %+v %v", p, err)
	}
	h.client.Get("/manage/catalog").AssertOK().AssertDontSee("importApplyUrl")
	_, err = h.panel.Records().ApplyImport(h.actor(), applyKey, operations.ImportApplyRequest{Request: in, Confirmation: "forged"})
	if !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("preview enabled a write: %v", err)
	}
}

func TestApplyImportReplayDoesNotClaimRollback(t *testing.T) {
	t.Parallel()
	h := applyFixture(t, new(importPolicy))
	in := confirmFile(t, h, applyFile)
	ctx := h.actor()
	if _, err := h.panel.Records().ApplyImport(ctx, applyKey, in); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE history_products SET name='Moved' WHERE name='New'"); err != nil {
		t.Fatal(err)
	}
	report, err := h.panel.Records().ApplyImport(ctx, applyKey, in)
	if !errors.Is(err, operations.ErrImportStale) || report.Total != 0 || len(report.Rows) != 0 {
		t.Fatalf("replay asserted a rollback of a committed file: %+v %v", report, err)
	}
}
