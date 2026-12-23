package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type batchPrice struct {
	ID       int64
	StoreID  int64
	Revision int64
	SKU      string
	Price    int64
	Note     *string
	Tier     string
	Active   bool
	Locked   bool
	EffDate  date.Date
	Rate     numeric.Decimal
}

func (batchPrice) TableName() string { return "batch_prices" }

type batchHookLog struct {
	ID      int64
	PriceID int64
	Action  string
}

func (batchHookLog) TableName() string { return "batch_hook_logs" }

type batchReadOnlyDecision struct{}

func (batchReadOnlyDecision) Check(context.Context, string, ...rbac.ScopeRef) error { return nil }
func (batchReadOnlyDecision) Grants(context.Context, string) ([]rbac.ScopeRef, error) {
	return []rbac.ScopeRef{{}}, nil
}
func (batchReadOnlyDecision) AllowsMutation() bool { return false }

func withBatchConfirmCtx(t *testing.T, ctx context.Context) context.Context {
	t.Helper()
	ctx = panelstore.WithPrefix(ctx, "flint_")
	ctx = panel.WithPrincipal(ctx, panel.Principal{Namespace: "staff", Subject: "1"})
	return ctx
}

func batchPriceDefinition() resource.Definition[batchPrice] {
	return resource.Definition[batchPrice]{
		Key:         "store-prices",
		Title:       "Store prices",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("sku", "SKU"),
			fields.Integer("price", "Price", fields.Currency("RUB"), fields.Editable(), fields.Required()),
			fields.Boolean("active", "Active", fields.Editable()),
			fields.Text("note", "Note", fields.Editable()),
			fields.Select("tier", "Tier", []resource.Choice{
				{Value: "std", Label: "Standard"},
				{Value: "vip", Label: "VIP"},
			}, fields.Editable()),
			fields.Date("eff_date", "Effective date", fields.Editable()),
			fields.Decimal("rate", "Rate", fields.Editable()),
		},
		BatchEdit: []string{"price", "active", "note", "tier", "eff_date", "rate"},
	}
}

func batchPriceOptions(afterWrite func(context.Context, resource.Operation, batchPrice) error) laravelmodel.Options[batchPrice] {
	return laravelmodel.Options[batchPrice]{
		Scope: func(_ context.Context, q *model.Builder[batchPrice]) *model.Builder[batchPrice] {
			return q.WhereEq("store_id", 1)
		},
		Authorize: func(context.Context, resource.Operation, *batchPrice) error { return nil },
		AuthorizeEdit: func(_ context.Context, row batchPrice) error {
			if row.Locked {
				return resource.ErrForbidden
			}
			return nil
		},
		ValidateUpdate: func(_ context.Context, row batchPrice) (validation.Errors, error) {
			var invalid validation.Errors
			if row.Price < 0 || row.Active && row.Price == 0 {
				invalid.Add("price", "Price must be positive for active items.")
			}
			return invalid, nil
		},
		AfterWrite: afterWrite,
	}
}

func setupBatchPriceTable(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := schema.Create(ctx, "batch_prices", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("store_id")
		table.BigInteger("revision")
		table.String("sku")
		table.BigInteger("price")
		table.String("note").Nullable()
		table.String("tier")
		table.Boolean("active")
		table.Boolean("locked")
		table.String("eff_date")
		table.String("rate")
	}); err != nil {
		t.Fatalf("create batch_prices: %v", err)
	}
	if err := schema.Create(ctx, "batch_hook_logs", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("price_id")
		table.String("action")
	}); err != nil {
		t.Fatalf("create batch_hook_logs: %v", err)
	}
}

func mustRate(s string) numeric.Decimal {
	v, err := numeric.Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

func defaultEffDate() date.Date {
	v, err := date.Parse("2026-12-01")
	if err != nil {
		panic(err)
	}
	return v
}

func rawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %v: %v", v, err)
	}
	return b
}

// Mandatory first test #1:
// After preview, row #7's AfterWrite hook mutates row #9's revision inside the same tx.
// Apply must return 409 for #9 and completely roll back #7's edit, the hook side effect,
// and #7's audit history entry.
func TestBatchEditHookMutatingLaterRowRollsBackAtomically(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	var batchEvents []resource.BatchEdited[batchPrice]
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Listeners: []laravel.Listener{
			laravel.Listen(func(_ context.Context, ev resource.BatchEdited[batchPrice]) error {
				batchEvents = append(batchEvents, ev)
				return nil
			}),
		},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "batch-hook-rollback.sqlite"),
	}))
	ctx := withBatchConfirmCtx(t, client.Context())
	ctx, journal := journalFixture(t, ctx)
	setupBatchPriceTable(t, ctx)

	for _, row := range []batchPrice{
		{
			ID: 7, StoreID: 1, Revision: 3, SKU: "A-07", Price: 11000, Tier: "std", Active: true,
			EffDate: defaultEffDate(), Rate: mustRate("1.00"),
		},
		{
			ID: 9, StoreID: 1, Revision: 5, SKU: "B-09", Price: 12000, Tier: "std", Active: true,
			EffDate: defaultEffDate(), Rate: mustRate("1.00"),
		},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatalf("seed row %d: %v", row.ID, err)
		}
	}

	var hookCalls atomic.Int32
	opts := batchPriceOptions(func(tx context.Context, _ resource.Operation, row batchPrice) error {
		hookCalls.Add(1)
		if row.ID == 7 {
			logEntry := batchHookLog{PriceID: row.ID, Action: "mutated-9"}
			if err := model.Create(tx, &logEntry); err != nil {
				return err
			}
			_, err := db.Exec(tx, "UPDATE batch_prices SET revision = revision + 1 WHERE id = ?", int64(9))
			return err
		}
		return nil
	})
	opts.History = laravelmodel.History[batchPrice]().Fields("price", "active").TrackActions().
		AuthorizeView(func(context.Context, batchPrice) error { return nil })

	compiled, err := laravelmodel.Compile(batchPriceDefinition(), opts)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	batch := asCap[laravelmodel.BatchEditable](t, compiled)

	records := []resource.BatchEditRecordInput{
		{ID: "7", Revision: "3", Values: map[string]json.RawMessage{"price": rawJSON(t, "12500")}},
		{ID: "9", Revision: "5", Values: map[string]json.RawMessage{"price": rawJSON(t, "14300"), "active": rawJSON(t, false)}},
	}

	preview, err := batch.PreviewBatchEdit(ctx, records)
	if err != nil {
		t.Fatalf("PreviewBatchEdit: %v", err)
	}
	if len(preview.Rows) != 2 || preview.Confirmation == "" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if hookCalls.Load() != 0 {
		t.Fatalf("preview must not call AfterWrite, got %d", hookCalls.Load())
	}
	historyEvents(t, ctx, journal, 0)

	res, err := batch.ApplyBatchEdit(ctx, records, preview.Confirmation)
	conflict, ok := errors.AsType[*resource.BatchEditConflictError](err)
	if !ok || res.Updated != 0 || len(conflict.Conflicts) != 1 || conflict.Conflicts[0].ID != "9" {
		t.Fatalf("want BatchEditConflictError for row 9, got res=%+v err=%v", res, err)
	}
	if hookCalls.Load() != 1 {
		t.Fatalf("expected row #7 hook to have run once before rollback, got %d", hookCalls.Load())
	}

	row7, err := model.Query[batchPrice]().Find(ctx, 7)
	if err != nil || row7.Price != 11000 || row7.Revision != 3 {
		t.Fatalf("row #7 was not rolled back: %+v, err=%v", row7, err)
	}
	row9, err := model.Query[batchPrice]().Find(ctx, 9)
	if err != nil || row9.Price != 12000 || row9.Revision != 5 || !row9.Active {
		t.Fatalf("row #9 was not rolled back: %+v, err=%v", row9, err)
	}
	logCount, err := model.Query[batchHookLog]().Count(ctx)
	if err != nil || logCount != 0 {
		t.Fatalf("hook side effect was not rolled back: count=%d err=%v", logCount, err)
	}
	historyEvents(t, ctx, journal, 0)
	if len(batchEvents) != 0 {
		t.Fatalf("BatchEdited event must not dispatch on rollback: %+v", batchEvents)
	}
}

// Mandatory first test #2:
// External modification of row #9 after preview and before apply must return 409,
// preserve external changes to #9, and leave #7 untouched.
func TestBatchEditExternalUpdatePreservedAndRollsBack(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "batch-external-conflict.sqlite"),
	}))
	ctx := withBatchConfirmCtx(t, client.Context())
	ctx, journal := journalFixture(t, ctx)
	setupBatchPriceTable(t, ctx)

	for _, row := range []batchPrice{
		{
			ID: 7, StoreID: 1, Revision: 3, SKU: "A-07", Price: 11000, Tier: "std", Active: true,
			EffDate: defaultEffDate(), Rate: mustRate("1.00"),
		},
		{
			ID: 9, StoreID: 1, Revision: 5, SKU: "B-09", Price: 12000, Tier: "std", Active: true,
			EffDate: defaultEffDate(), Rate: mustRate("1.00"),
		},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatalf("seed row %d: %v", row.ID, err)
		}
	}

	var hookCalls atomic.Int32
	opts := batchPriceOptions(func(context.Context, resource.Operation, batchPrice) error {
		hookCalls.Add(1)
		return nil
	})
	opts.History = laravelmodel.History[batchPrice]().Fields("price", "active").TrackActions().
		AuthorizeView(func(context.Context, batchPrice) error { return nil })

	compiled, err := laravelmodel.Compile(batchPriceDefinition(), opts)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	batch := asCap[laravelmodel.BatchEditable](t, compiled)

	records := []resource.BatchEditRecordInput{
		{ID: "7", Revision: "3", Values: map[string]json.RawMessage{"price": rawJSON(t, "12500")}},
		{ID: "9", Revision: "5", Values: map[string]json.RawMessage{"price": rawJSON(t, "14300")}},
	}
	preview, err := batch.PreviewBatchEdit(ctx, records)
	if err != nil {
		t.Fatalf("PreviewBatchEdit: %v", err)
	}

	if _, err := db.Exec(
		ctx,
		"UPDATE batch_prices SET price = ?, revision = ? WHERE id = ?",
		int64(19900), int64(6), int64(9),
	); err != nil {
		t.Fatalf("external update: %v", err)
	}

	res, err := batch.ApplyBatchEdit(ctx, records, preview.Confirmation)
	conflict, ok := errors.AsType[*resource.BatchEditConflictError](err)
	if !ok || res.Updated != 0 || len(conflict.Conflicts) != 1 {
		t.Fatalf("want conflict on #9, got res=%+v err=%v", res, err)
	}
	c := conflict.Conflicts[0]
	if c.ID != "9" || c.Revision != "6" || c.Values["price"] != "19900" {
		t.Fatalf("unexpected conflict details: %+v", c)
	}
	if hookCalls.Load() != 0 {
		t.Fatalf("preflight conflict must prevent writes, got %d hooks", hookCalls.Load())
	}

	row7, err := model.Query[batchPrice]().Find(ctx, 7)
	if err != nil || row7.Price != 11000 || row7.Revision != 3 {
		t.Fatalf("row #7 must remain untouched: %+v, err=%v", row7, err)
	}
	row9, err := model.Query[batchPrice]().Find(ctx, 9)
	if err != nil || row9.Price != 19900 || row9.Revision != 6 {
		t.Fatalf("external change on row #9 must be preserved: %+v, err=%v", row9, err)
	}
	historyEvents(t, ctx, journal, 0)
}

// Mandatory first test #3 + 100-row single-query preview + unchanged/tamper checks across SQLite/Postgres/MySQL.
func TestBatchEditDatabasesConcurrentOverlapAndSingleQueryPreview(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	resourceDatabases(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		var queries atomic.Int32
		conn, err := db.Open(db.Config{URL: dsn, Listener: func(context.Context, db.ExecutedQuery) { queries.Add(1) }}, driver)
		if err != nil {
			t.Fatalf("db.Open: %v", err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
			"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "crypt-host.sqlite"),
			"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
		}))
		ctx := withBatchConfirmCtx(t, conn.Context(app.Context()))
		seed100BatchPrices(t, ctx)

		compiled, err := laravelmodel.Compile(batchPriceDefinition(), batchPriceOptions(nil))
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		batch := asCap[laravelmodel.BatchEditable](t, compiled)

		assertBatchSingleQueryPreview(t, ctx, batch, &queries)
		assertBatchConcurrentOverlap(t, ctx, batch)
	})
}

func seed100BatchPrices(t *testing.T, ctx context.Context) {
	t.Helper()
	const ddl = `CREATE TABLE batch_prices (
		id BIGINT PRIMARY KEY,
		store_id BIGINT NOT NULL,
		revision BIGINT NOT NULL,
		sku VARCHAR(64) NOT NULL,
		price BIGINT NOT NULL,
		note VARCHAR(255),
		tier VARCHAR(32) NOT NULL,
		active BOOLEAN NOT NULL,
		locked BOOLEAN NOT NULL,
		eff_date VARCHAR(32) NOT NULL,
		rate VARCHAR(32) NOT NULL
	)`
	if _, err := db.Exec(ctx, ddl); err != nil {
		t.Fatalf("DDL: %v", err)
	}
	for i := int64(1); i <= 100; i++ {
		row := batchPrice{
			ID: i, StoreID: 1, Revision: 1, SKU: "SKU-" + strconv.FormatInt(i, 10),
			Price: 10000 + i*100, Tier: "std", Active: true, EffDate: defaultEffDate(), Rate: mustRate("1.00"),
		}
		if err := model.Create(ctx, &row); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
}

func assertBatchSingleQueryPreview(
	t *testing.T, ctx context.Context, batch laravelmodel.BatchEditable, queries *atomic.Int32,
) {
	t.Helper()
	input100 := make([]resource.BatchEditRecordInput, 0, 100)
	for i := int64(1); i <= 100; i++ {
		nextPrice := 10000 + i*100
		if i > 1 {
			nextPrice += 500
		}
		input100 = append(input100, resource.BatchEditRecordInput{
			ID:       strconv.FormatInt(i, 10),
			Revision: "1",
			Values:   map[string]json.RawMessage{"price": rawJSON(t, strconv.FormatInt(nextPrice, 10))},
		})
	}
	queries.Store(0)
	preview100, err := batch.PreviewBatchEdit(ctx, input100)
	if err != nil {
		t.Fatalf("PreviewBatchEdit(100): %v", err)
	}
	if queries.Load() != 1 {
		t.Fatalf("want 1 SQL query for 100-row preview, got %d", queries.Load())
	}
	if len(preview100.Rows) != 99 || preview100.UnchangedCount != 1 || preview100.Confirmation == "" {
		t.Fatalf("unexpected 100-row preview: rows=%d unchanged=%d conf=%q",
			len(preview100.Rows), preview100.UnchangedCount, preview100.Confirmation)
	}
	noChangePreview, err := batch.PreviewBatchEdit(ctx, []resource.BatchEditRecordInput{input100[0]})
	if err != nil {
		t.Fatalf("PreviewBatchEdit(unchanged): %v", err)
	}
	if len(noChangePreview.Rows) != 0 || noChangePreview.UnchangedCount != 1 || noChangePreview.Confirmation != "" {
		t.Fatalf("expected empty confirmation on unchanged batch: %+v", noChangePreview)
	}
}

func assertBatchConcurrentOverlap(t *testing.T, ctx context.Context, batch laravelmodel.BatchEditable) {
	t.Helper()
	batchA := []resource.BatchEditRecordInput{
		{ID: "7", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "15000")}},
		{ID: "9", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "16000")}},
	}
	batchB := []resource.BatchEditRecordInput{
		{ID: "9", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "17000")}},
		{ID: "10", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "18000")}},
	}
	prevA, err := batch.PreviewBatchEdit(ctx, batchA)
	if err != nil {
		t.Fatalf("preview A: %v", err)
	}
	prevB, err := batch.PreviewBatchEdit(ctx, batchB)
	if err != nil {
		t.Fatalf("preview B: %v", err)
	}
	tampered := []resource.BatchEditRecordInput{
		{ID: "7", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "15001")}},
		batchA[1],
	}
	if _, err := batch.ApplyBatchEdit(ctx, tampered, prevA.Confirmation); !errors.Is(err, resource.ErrInvalidConfirmation) {
		t.Fatalf("tampered apply want ErrInvalidConfirmation, got %v", err)
	}

	var wg sync.WaitGroup
	var results [2]resource.BatchEditApplyResult
	var errs [2]error
	wg.Go(func() { results[0], errs[0] = batch.ApplyBatchEdit(ctx, batchA, prevA.Confirmation) })
	wg.Go(func() { results[1], errs[1] = batch.ApplyBatchEdit(ctx, batchB, prevB.Confirmation) })
	wg.Wait()

	winner := 0
	if errs[0] != nil {
		winner = 1
	}
	loser := 1 - winner
	if errs[winner] != nil || results[winner].Updated != 2 {
		t.Fatalf("winner failed: results=%+v errs=%v", results, errs)
	}
	conflict, ok := errors.AsType[*resource.BatchEditConflictError](errs[loser])
	if !ok || len(conflict.Conflicts) == 0 || conflict.Conflicts[0].ID != "9" {
		t.Fatalf("loser want BatchEditConflictError on #9, got %v", errs[loser])
	}
	assertConcurrentOverlapWinnerState(t, ctx, winner)
}

func assertConcurrentOverlapWinnerState(t *testing.T, ctx context.Context, winner int) {
	t.Helper()
	row7, _ := model.Query[batchPrice]().Find(ctx, 7)
	row9, _ := model.Query[batchPrice]().Find(ctx, 9)
	row10, _ := model.Query[batchPrice]().Find(ctx, 10)
	if winner == 0 {
		if row7.Price != 15000 || row9.Price != 16000 || row10.Price != 11000 || row10.Revision != 1 {
			t.Fatalf("winner=0 inconsistent DB: #7=%+v #9=%+v #10=%+v", row7, row9, row10)
		}
		return
	}
	if row7.Price != 10700 || row7.Revision != 1 || row9.Price != 17000 || row10.Price != 18000 {
		t.Fatalf("winner=1 inconsistent DB: #7=%+v #9=%+v #10=%+v", row7, row9, row10)
	}
}

func TestBatchEditValidationAuthorizationAndPostCommitEvent(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	var events []resource.BatchEdited[batchPrice]
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Listeners: []laravel.Listener{
			laravel.Listen(func(_ context.Context, ev resource.BatchEdited[batchPrice]) error {
				events = append(events, ev)
				return nil
			}),
		},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "batch-valid-auth.sqlite"),
	}))
	ctx := withBatchConfirmCtx(t, client.Context())
	setupBatchPriceTable(t, ctx)

	noteVal := "initial"
	for _, row := range []batchPrice{
		{
			ID: 1, StoreID: 1, Revision: 1, SKU: "A-01", Price: 1000, Note: &noteVal, Tier: "std", Active: true,
			EffDate: defaultEffDate(), Rate: mustRate("1.25"),
		},
		{
			ID: 2, StoreID: 1, Revision: 1, SKU: "A-02", Price: 2000, Tier: "std", Active: true, Locked: true,
			EffDate: defaultEffDate(), Rate: mustRate("1.25"),
		},
		{
			ID: 3, StoreID: 2, Revision: 1, SKU: "B-03", Price: 3000, Tier: "std", Active: true,
			EffDate: defaultEffDate(), Rate: mustRate("1.25"),
		},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatalf("seed %d: %v", row.ID, err)
		}
	}

	compiled, err := laravelmodel.Compile(batchPriceDefinition(), batchPriceOptions(nil))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	batch := asCap[laravelmodel.BatchEditable](t, compiled)

	assertBatchEditDescribeAndRejections(t, ctx, batch)
	assertBatchEditApplyAndEvent(t, ctx, batch, &events)
}

func assertBatchEditDescribeAndRejections(t *testing.T, ctx context.Context, batch laravelmodel.BatchEditable) {
	t.Helper()
	refs := []resource.RevisionedID{{ID: "1", Revision: "1"}, {ID: "2", Revision: "1"}, {ID: "3", Revision: "1"}}
	desc, err := batch.DescribeBatchEdit(ctx, refs)
	if err != nil || desc == nil || len(desc.Rows) != 1 || desc.Rows["1"].Values["price"] != "1000" {
		t.Fatalf("DescribeBatchEdit: %+v, err=%v", desc, err)
	}
	roCtx := accesscheck.Bind(ctx, batchReadOnlyDecision{})
	if roDesc, err := batch.DescribeBatchEdit(roCtx, refs); err != nil || roDesc != nil {
		t.Fatalf("RolePreview DescribeBatchEdit: %+v, %v", roDesc, err)
	}
	if _, err := batch.PreviewBatchEdit(roCtx, []resource.BatchEditRecordInput{
		{ID: "1", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "1500")}},
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("RolePreview PreviewBatchEdit want ErrForbidden, got %v", err)
	}
	if _, err := batch.PreviewBatchEdit(ctx, []resource.BatchEditRecordInput{
		{ID: "1", Revision: "1", Values: map[string]json.RawMessage{"sku": rawJSON(t, "HACK")}},
	}); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("unknown batch field want ErrInvalidQuery, got %v", err)
	}
	if _, err := batch.PreviewBatchEdit(ctx, []resource.BatchEditRecordInput{
		{ID: "2", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "1500")}},
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("locked row want ErrForbidden, got %v", err)
	}
	if _, err := batch.PreviewBatchEdit(ctx, []resource.BatchEditRecordInput{
		{ID: "3", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "1500")}},
	}); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("out-of-scope row want ErrNotFound, got %v", err)
	}

	_, err = batch.PreviewBatchEdit(ctx, []resource.BatchEditRecordInput{
		{ID: "1", Revision: "1", Values: map[string]json.RawMessage{
			"price": rawJSON(t, "0"),
			"tier":  rawJSON(t, "bogus"),
		}},
	})
	valErr, ok := errors.AsType[*resource.BatchEditValidationError](err)
	if !ok || valErr.Rows["1"]["tier"] == "" {
		t.Fatalf("want BatchEditValidationError on tier, got %v", err)
	}
	_, err = batch.PreviewBatchEdit(ctx, []resource.BatchEditRecordInput{
		{ID: "1", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "0")}},
	})
	valErr, ok = errors.AsType[*resource.BatchEditValidationError](err)
	if !ok || valErr.Rows["1"]["price"] == "" {
		t.Fatalf("want ValidateUpdate error on price, got %v", err)
	}
}

func assertBatchEditApplyAndEvent(
	t *testing.T, ctx context.Context, batch laravelmodel.BatchEditable, events *[]resource.BatchEdited[batchPrice],
) {
	t.Helper()
	validRecords := []resource.BatchEditRecordInput{{
		ID: "1", Revision: "1",
		Values: map[string]json.RawMessage{
			"price":    rawJSON(t, "0"),
			"active":   rawJSON(t, false),
			"note":     json.RawMessage("null"),
			"tier":     rawJSON(t, "vip"),
			"eff_date": rawJSON(t, "2026-12-31"),
			"rate":     rawJSON(t, "2.50"),
		},
	}}
	prev, err := batch.PreviewBatchEdit(ctx, validRecords)
	if err != nil || len(prev.Rows) != 1 || prev.Confirmation == "" {
		t.Fatalf("valid preview failed: %+v, %v", prev, err)
	}
	applyRes, err := batch.ApplyBatchEdit(ctx, validRecords, prev.Confirmation)
	if err != nil || applyRes.Updated != 1 || applyRes.Revisions["1"] != "2" {
		t.Fatalf("valid apply failed: %+v, %v", applyRes, err)
	}
	updated, err := model.Query[batchPrice]().Find(ctx, 1)
	if err != nil || updated.Price != 0 || updated.Active || updated.Note != nil || updated.Tier != "vip" ||
		updated.EffDate.String() != "2026-12-31" || updated.Rate.String() != "2.50" || updated.Revision != 2 {
		t.Fatalf("stored row mismatch: %+v, err=%v", updated, err)
	}
	if len(*events) != 1 || (*events)[0].Resource != "store-prices" || len((*events)[0].IDs) != 1 ||
		(*events)[0].IDs[0] != "1" || (*events)[0].Revisions["1"] != "2" || len((*events)[0].Records) != 1 {
		t.Fatalf("BatchEdited event mismatch: %+v", *events)
	}
}

func TestBatchEditCompileRejectsIncompatibleDeclarations(t *testing.T) {
	type invalidModel struct {
		ID       int64
		Revision int64
		Name     string
		Body     string
		At       time.Time
		Status   string
		FileKey  string
	}
	baseOpts := func() laravelmodel.Options[invalidModel] {
		return laravelmodel.Options[invalidModel]{
			Scope:     func(_ context.Context, q *model.Builder[invalidModel]) *model.Builder[invalidModel] { return q },
			Authorize: func(context.Context, resource.Operation, *invalidModel) error { return nil },
		}
	}
	baseDef := func() resource.Definition[invalidModel] {
		return resource.Definition[invalidModel]{
			Key:         "items",
			Title:       "Items",
			Concurrency: resource.Concurrency{RevisionColumn: "revision"},
			Fields: []resource.Field{
				fields.Text("name", "Name", fields.Editable()),
				fields.Text("status", "Status", fields.Editable()),
			},
			BatchEdit: []string{"name"},
		}
	}

	cases := []struct {
		name string
		edit func(*resource.Definition[invalidModel], *laravelmodel.Options[invalidModel])
	}{
		{
			name: "missing revision",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Concurrency = resource.Concurrency{LastWriteWins: true}
			},
		},
		{
			name: "snapshot mode",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Concurrency = resource.Concurrency{Snapshot: true}
			},
		},
		{
			name: "custom update writer",
			edit: func(_ *resource.Definition[invalidModel], o *laravelmodel.Options[invalidModel]) {
				o.Update = func(context.Context, *invalidModel, db.Values) error { return nil }
			},
		},
		{
			name: "load more pagination",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Pagination = datagrid.Pagination{Style: datagrid.LoadMore}
			},
		},
		{
			name: "duplicate key",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.BatchEdit = []string{"name", "name"}
			},
		},
		{
			name: "unknown key",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.BatchEdit = []string{"missing"}
			},
		},
		{
			name: "hidden on index",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Fields[0].HideOnIndex = true
			},
		},
		{
			name: "computed display text",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Fields[0] = fields.Text(
					"name", "Name", fields.Editable(),
					fields.DisplayUsing(func(m invalidModel) string { return m.Name }),
				)
			},
		},
		{
			name: "unsupported kind textarea",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Fields = append(d.Fields, fields.Textarea("body", "Body", fields.Editable()))
				d.BatchEdit = []string{"body"}
			},
		},
		{
			name: "unsupported kind datetime",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Fields = append(d.Fields, fields.DateTime("at", "At", fields.Editable()))
				d.BatchEdit = []string{"at"}
			},
		},
		{
			name: "conditional presentation rule",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Presentation.Rules = map[string]resource.FieldRules{
					"name": {EditableWhen: &resource.When{Field: "status", Equals: "open"}},
				}
			},
		},
		{
			name: "column owned by record action",
			edit: func(d *resource.Definition[invalidModel], o *laravelmodel.Options[invalidModel]) {
				o.Actions = []laravelmodel.RecordAction[invalidModel]{
					laravelmodel.Action[invalidModel]("close", "Close").Writes("status").
						Authorize(func(context.Context, invalidModel) error { return nil }).
						Handle(func(context.Context, invalidModel) (map[string]any, error) {
							return map[string]any{"status": "closed"}, nil
						}),
				}
				d.BatchEdit = []string{"status"}
			},
		},
		{
			name: "upload field",
			edit: func(d *resource.Definition[invalidModel], _ *laravelmodel.Options[invalidModel]) {
				d.Fields = append(d.Fields, fields.File("file_key", "File", resource.Upload{
					MaxBytes: 1024, MediaTypes: []string{"text/plain"},
				}, fields.Editable()))
				d.BatchEdit = []string{"file_key"}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, o := baseDef(), baseOpts()
			tc.edit(&d, &o)
			if _, err := laravelmodel.Compile(d, o); err == nil {
				t.Fatalf("expected compile error for %s", tc.name)
			}
		})
	}
}

func TestBatchHistoryFiltersActionWithoutStoringIt(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "batch-history.sqlite"),
	}))
	ctx, j := journalFixture(t, withBatchConfirmCtx(t, client.Context()))
	setupBatchPriceTable(t, ctx)
	row := batchPrice{
		ID: 7, StoreID: 1, Revision: 3, SKU: "A-07", Price: 11000, Tier: "std", Active: true,
		EffDate: defaultEffDate(), Rate: mustRate("1.00"),
	}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	opts := batchPriceOptions(nil)
	opts.History = laravelmodel.History[batchPrice]().Fields("price").When(func(_ context.Context, _, action string) bool {
		return action != "batch_edit"
	})
	compiled, err := laravelmodel.Compile(batchPriceDefinition(), opts)
	if err != nil {
		t.Fatal(err)
	}
	batch := asCap[laravelmodel.BatchEditable](t, compiled)
	records := []resource.BatchEditRecordInput{
		{ID: "7", Revision: "3", Values: map[string]json.RawMessage{"price": rawJSON(t, "12500")}},
	}
	preview, err := batch.PreviewBatchEdit(ctx, records)
	if err != nil {
		t.Fatal(err)
	}
	result, err := batch.ApplyBatchEdit(ctx, records, preview.Confirmation)
	if err != nil || result.Updated != 1 {
		t.Fatalf("batch apply: %+v %v", result, err)
	}
	historyEvents(t, ctx, j, 0)
}
