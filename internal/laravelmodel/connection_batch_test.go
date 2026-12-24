//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type multiDBOrder struct {
	ID        int64
	Revision  int64
	Title     string
	Price     int64
	Status    string
	DeletedAt *time.Time
	Lines     []multiDBLine `model:"has_many,foreign_key=order_id"`
}

func (multiDBOrder) TableName() string { return "multidb_orders" }

type multiDBLine struct {
	ID       int64
	OrderID  int64
	Revision int64
	SKU      string
	Qty      int64
}

func (multiDBLine) TableName() string { return "multidb_lines" }

func setupMultiDBTables(t *testing.T, ctx context.Context, prefix string) {
	t.Helper()
	if err := schema.Create(ctx, "multidb_orders", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("revision")
		table.String("title")
		table.BigInteger("price")
		table.String("status")
		table.SoftDeletes()
	}); err != nil {
		t.Fatalf("create multidb_orders (%s): %v", prefix, err)
	}
	if err := schema.Create(ctx, "multidb_lines", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("order_id")
		table.BigInteger("revision")
		table.String("sku")
		table.BigInteger("qty")
	}); err != nil {
		t.Fatalf("create multidb_lines (%s): %v", prefix, err)
	}
	for i := int64(1); i <= 5; i++ {
		order := multiDBOrder{
			ID:       i,
			Revision: 1,
			Title:    prefix + "-order-" + strconv.FormatInt(i, 10),
			Price:    1000 * i,
			Status:   "open",
		}
		if err := model.Create(ctx, &order); err != nil {
			t.Fatalf("seed %s order %d: %v", prefix, i, err)
		}
		line := multiDBLine{
			ID:       i,
			OrderID:  i,
			Revision: 1,
			SKU:      prefix + "-sku-" + strconv.FormatInt(i, 10),
			Qty:      i,
		}
		if err := model.Create(ctx, &line); err != nil {
			t.Fatalf("seed %s line %d: %v", prefix, i, err)
		}
	}
}

func assertAppOrdersUnchanged(t *testing.T, appCtx context.Context) {
	t.Helper()
	for i := int64(1); i <= 5; i++ {
		got, err := model.Query[multiDBOrder]().Find(appCtx, i)
		if err != nil {
			t.Fatalf("app order %d missing: %v", i, err)
		}
		wantTitle := "app-order-" + strconv.FormatInt(i, 10)
		if got.Title != wantTitle || got.Price != 1000*i || got.Status != "open" || got.Revision != 1 || got.DeletedAt != nil {
			t.Fatalf("app DB order %d was mutated: %+v", i, got)
		}
		line, err := model.Query[multiDBLine]().Find(appCtx, i)
		if err != nil {
			t.Fatalf("app line %d missing: %v", i, err)
		}
		if line.SKU != "app-sku-"+strconv.FormatInt(i, 10) || line.Qty != i || line.Revision != 1 {
			t.Fatalf("app DB line %d was mutated: %+v", i, line)
		}
	}
}

// Acceptance P2.3b: Two isolated DBs sharing identical IDs 1..5.
// Single-pool BatchEdit, BulkUpdates, BulkTrash, BulkRestore, Actions, RecordActions,
// RelationManagers, and Repeaters mutate ONLY the business DB, keep policy checks on the app DB,
// and roll back ONLY the business DB when the last hook fails.
func TestResourceConnectionSinglePoolBatchActionsAndRollback(t *testing.T) {
	tmp := t.TempDir()
	appClient := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(tmp, "app.sqlite"),
		"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
	}))
	appCtx := withBatchConfirmCtx(t, appClient.Context())

	// Policy lookup table lives ONLY in the app DB to prove Authorize/RBAC checks never run on business DB.
	if _, err := db.Exec(appCtx, "CREATE TABLE policy_grants (subject TEXT PRIMARY KEY)"); err != nil {
		t.Fatalf("create policy_grants: %v", err)
	}
	if _, err := db.Exec(appCtx, "INSERT INTO policy_grants VALUES ('1')"); err != nil {
		t.Fatalf("seed policy_grants: %v", err)
	}

	bizConn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(tmp, "business.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open business DB: %v", err)
	}
	t.Cleanup(func() { _ = bizConn.Close() })
	bizCtx := bizConn.Context(t.Context())

	setupMultiDBTables(t, appCtx, "app")
	setupMultiDBTables(t, bizCtx, "biz")

	checkAppGrant := func(ctx context.Context) error {
		n, qErr := db.Table("policy_grants").WhereEq("subject", "1").Count(ctx)
		if qErr != nil {
			return qErr
		}
		if n != 1 {
			return resource.ErrForbidden
		}
		return nil
	}

	t.Run("rating policy uses only the app connection", func(t *testing.T) {
		def := resource.Definition[multiDBOrder]{
			Key: "rated", Title: "Rated", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
			Fields: []resource.Field{fields.Rating("price", "Quality", fields.Editable(),
				fields.CanRateUsing(func(ctx context.Context, _ multiDBOrder) bool { return checkAppGrant(ctx) == nil }))},
		}
		compiled, err := laravelmodel.Compile(def, laravelmodel.Options[multiDBOrder]{
			Connection: bizConn,
			Scope:      func(_ context.Context, q *model.Builder[multiDBOrder]) *model.Builder[multiDBOrder] { return q },
			Authorize:  func(context.Context, resource.Operation, *multiDBOrder) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		testRatingAuthority(t, appCtx, bizCtx, compiled)
	})

	var (
		failLastHook atomic.Bool
		afterWrites  atomic.Int32
	)
	errHookAbort := errors.New("last business hook failed")

	markShipped := laravelmodel.Action[multiDBOrder]("ship", "Ship").
		Authorize(func(ctx context.Context, _ multiDBOrder) error { return checkAppGrant(ctx) }).
		Writes("status").AllowBulk().
		Handle(func(context.Context, multiDBOrder) (map[string]any, error) {
			return map[string]any{"status": "shipped"}, nil
		})

	compiledOrders, err := laravelmodel.Compile(resource.Definition[multiDBOrder]{
		Key:         "orders",
		Title:       "Orders",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		SoftDelete:  true,
		BulkTrash:   true,
		BulkRestore: true,
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Currency("RUB"), fields.Editable(), fields.Required()),
			fields.Text("status", "Status"),
		},
		BatchEdit: []string{"title", "price"},
		BulkUpdates: []resource.BulkUpdate{{
			Key:    "discount",
			Label:  "Discount",
			Values: map[string]any{"price": int64(500)},
		}},
	}, laravelmodel.Options[multiDBOrder]{
		Connection: bizConn,
		Scope: func(_ context.Context, q *model.Builder[multiDBOrder]) *model.Builder[multiDBOrder] {
			return q
		},
		Authorize: func(ctx context.Context, _ resource.Operation, _ *multiDBOrder) error {
			return checkAppGrant(ctx)
		},
		Actions: []laravelmodel.RecordAction[multiDBOrder]{
			laravelmodel.Action[multiDBOrder]("bump", "Bump").
				Authorize(func(ctx context.Context, _ multiDBOrder) error { return checkAppGrant(ctx) }).
				Writes("status").
				Handle(func(_ context.Context, _ multiDBOrder) (map[string]any, error) {
					return map[string]any{"status": "confirmed"}, nil
				}),
			markShipped,
		},
		RelationManagers: []laravelmodel.RelationManager[multiDBOrder]{
			laravelmodel.Related[multiDBOrder, multiDBLine]("lines", "lines").AllowCreate().AllowEdit(),
		},
		AfterWrite: func(tx context.Context, _ resource.Operation, row multiDBOrder) error {
			afterWrites.Add(1)
			if db.From(tx).Pool() != bizConn.Pool() {
				return errors.New("AfterWrite did not run on business connection")
			}
			if failLastHook.Load() && row.ID == 2 {
				return errHookAbort
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Compile orders: %v", err)
	}

	compiledLines, err := laravelmodel.Compile(resource.Definition[multiDBLine]{
		Key:         "lines",
		Title:       "Lines",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("sku", "SKU", fields.Editable(), fields.Required()),
			fields.Integer("qty", "Qty", fields.Editable(), fields.Required()),
		},
	}, laravelmodel.Options[multiDBLine]{
		Connection: bizConn,
		Scope:      func(_ context.Context, q *model.Builder[multiDBLine]) *model.Builder[multiDBLine] { return q },
		Authorize:  func(ctx context.Context, _ resource.Operation, _ *multiDBLine) error { return checkAppGrant(ctx) },
	})
	if err != nil {
		t.Fatalf("Compile lines: %v", err)
	}
	if err := laravelmodel.BindManagers(map[string]laravelmodel.Compiled{
		"orders": compiledOrders,
		"lines":  compiledLines,
	}); err != nil {
		t.Fatalf("BindManagers: %v", err)
	}

	assertMultiDBBatchEditAndRollback(t, appCtx, bizCtx, compiledOrders, &failLastHook, &afterWrites, errHookAbort)
	assertMultiDBBulkActionsAndTrash(t, appCtx, bizCtx, compiledOrders)
	assertMultiDBManagersAndRepeater(t, appCtx, bizCtx, bizConn, compiledOrders, checkAppGrant)
	assertAppOrdersUnchanged(t, appCtx)
}

func assertMultiDBBatchEditAndRollback(
	t *testing.T,
	appCtx, bizCtx context.Context,
	compiledOrders laravelmodel.Compiled,
	failLastHook *atomic.Bool,
	afterWrites *atomic.Int32,
	errHookAbort error,
) {
	t.Helper()
	batch := asCap[laravelmodel.BatchEditable](t, compiledOrders)
	batchRecs := []resource.BatchEditRecordInput{
		{ID: "1", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "2500")}},
		{ID: "2", Revision: "1", Values: map[string]json.RawMessage{"price": rawJSON(t, "3500")}},
	}
	prev, err := batch.PreviewBatchEdit(appCtx, batchRecs)
	if err != nil || len(prev.Rows) != 2 || prev.Confirmation == "" {
		t.Fatalf("PreviewBatchEdit on business DB: %+v, err=%v", prev, err)
	}
	failLastHook.Store(true)
	if _, err := batch.ApplyBatchEdit(appCtx, batchRecs, prev.Confirmation); !errors.Is(err, errHookAbort) {
		t.Fatalf("expected rollback error, got %v", err)
	}
	failLastHook.Store(false)
	biz1, _ := model.Query[multiDBOrder]().Find(bizCtx, 1)
	if biz1.Price != 1000 || biz1.Revision != 1 {
		t.Fatalf("business DB row #1 was not rolled back: %+v", biz1)
	}
	assertAppOrdersUnchanged(t, appCtx)

	afterWrites.Store(0)
	res, err := batch.ApplyBatchEdit(appCtx, batchRecs, prev.Confirmation)
	if err != nil || res.Updated != 2 || afterWrites.Load() != 2 {
		t.Fatalf("BatchEdit commit on business DB: res=%+v writes=%d err=%v", res, afterWrites.Load(), err)
	}
	biz1, _ = model.Query[multiDBOrder]().Find(bizCtx, 1)
	biz2, _ := model.Query[multiDBOrder]().Find(bizCtx, 2)
	if biz1.Price != 2500 || biz1.Revision != 2 || biz2.Price != 3500 || biz2.Revision != 2 {
		t.Fatalf("business DB rows after BatchEdit: #1=%+v #2=%+v", biz1, biz2)
	}
	assertAppOrdersUnchanged(t, appCtx)
}

func assertMultiDBBulkActionsAndTrash(t *testing.T, appCtx, bizCtx context.Context, compiledOrders laravelmodel.Compiled) {
	t.Helper()
	actions := asCap[laravelmodel.ActionExecutable](t, compiledOrders)
	if err := actions.UpdateMany(appCtx, "discount", []resource.RevisionedID{{ID: "3", Revision: "1"}}); err != nil {
		t.Fatalf("BulkUpdates on business DB: %v", err)
	}
	biz3, _ := model.Query[multiDBOrder]().Find(bizCtx, 3)
	if biz3.Price != 500 || biz3.Revision != 2 {
		t.Fatalf("business row #3 after BulkUpdates: %+v", biz3)
	}

	if out, err := actions.ExecuteAction(appCtx, laravelmodel.ActionRequest{
		Key: "bump", Records: []resource.RevisionedID{{ID: "3", Revision: "2"}},
	}); err != nil || out.Changed != 1 {
		t.Fatalf("ExecuteAction bump on business DB: out=%+v err=%v", out, err)
	}
	if _, err := actions.ExecuteAction(appCtx, laravelmodel.ActionRequest{
		Key: "ship", Bulk: true, Confirmed: true,
		Records: []resource.RevisionedID{{ID: "3", Revision: "3"}, {ID: "4", Revision: "1"}},
	}); err != nil {
		t.Fatalf("Bulk RecordAction on business DB: %v", err)
	}
	biz4, _ := model.Query[multiDBOrder]().Find(bizCtx, 4)
	if biz4.Status != "shipped" || biz4.Revision != 2 {
		t.Fatalf("business row #4 after RecordAction: %+v", biz4)
	}

	if err := compiledOrders.TrashMany(appCtx, []resource.RevisionedID{{ID: "5", Revision: "1"}}); err != nil {
		t.Fatalf("TrashMany on business DB: %v", err)
	}
	biz5, _ := model.Query[multiDBOrder]().Find(bizCtx, 5)
	if biz5.DeletedAt == nil || biz5.Revision != 2 {
		t.Fatalf("business row #5 after TrashMany: %+v", biz5)
	}
	if err := compiledOrders.RestoreMany(appCtx, []resource.RevisionedID{{ID: "5", Revision: "2"}}); err != nil {
		t.Fatalf("RestoreMany on business DB: %v", err)
	}
	biz5, _ = model.Query[multiDBOrder]().Find(bizCtx, 5)
	if biz5.DeletedAt != nil || biz5.Revision != 3 {
		t.Fatalf("business row #5 after RestoreMany: %+v", biz5)
	}
}

func assertMultiDBManagersAndRepeater(
	t *testing.T,
	appCtx, bizCtx context.Context,
	bizConn *db.DB,
	compiledOrders laravelmodel.Compiled,
	checkAppGrant func(context.Context) error,
) {
	t.Helper()
	mgr := asCap[laravelmodel.ManagerHost](t, compiledOrders).Managers()[0]
	createdLine, err := mgr.Create(appCtx, "1", resource.Mutation{
		Values: map[string]json.RawMessage{"sku": rawJSON(t, "biz-extra"), "qty": rawJSON(t, "9")},
	})
	if err != nil || createdLine.Values["sku"] != "biz-extra" {
		t.Fatalf("RelationManager Create on business DB: %+v, err=%v", createdLine, err)
	}
	lineCountBiz, _ := model.Query[multiDBLine]().Count(bizCtx)
	lineCountApp, _ := model.Query[multiDBLine]().Count(appCtx)
	if lineCountBiz != 6 || lineCountApp != 5 {
		t.Fatalf("RelationManager wrote wrong DB: biz=%d app=%d", lineCountBiz, lineCountApp)
	}

	compiledRepeater, err := laravelmodel.Compile(resource.Definition[multiDBOrder]{
		Key:         "repeater-orders",
		Title:       "Repeater orders",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
		},
	}, laravelmodel.Options[multiDBOrder]{
		Connection: bizConn,
		Scope:      func(_ context.Context, q *model.Builder[multiDBOrder]) *model.Builder[multiDBOrder] { return q },
		Authorize:  func(ctx context.Context, _ resource.Operation, _ *multiDBOrder) error { return checkAppGrant(ctx) },
		Repeaters: []laravelmodel.Group[multiDBOrder]{
			laravelmodel.Repeater[multiDBOrder, multiDBLine]("lines", "Lines").
				Fields(
					fields.Text("sku", "SKU", fields.Editable(), fields.Required()),
					fields.Integer("qty", "Qty", fields.Editable(), fields.Required()),
				).
				Authorize(func(ctx context.Context, _ resource.Operation, _ multiDBOrder, _ *multiDBLine) error {
					return checkAppGrant(ctx)
				}),
		},
	})
	if err != nil {
		t.Fatalf("Compile repeater on business DB: %v", err)
	}
	_, err = compiledRepeater.Update(appCtx, "4", resource.Mutation{
		Revision: "2",
		Values:   map[string]json.RawMessage{"title": rawJSON(t, "biz-order-4-rep")},
		Repeaters: map[string][]resource.RowInput{
			"lines": {
				{ID: "4", Revision: "1", Values: map[string]json.RawMessage{"sku": rawJSON(t, "biz-sku-4-rep"), "qty": rawJSON(t, "44")}},
			},
		},
	})
	if err != nil {
		t.Fatalf("Repeater update on business DB: %v", err)
	}
	bizLine4, _ := model.Query[multiDBLine]().Find(bizCtx, 4)
	if bizLine4.SKU != "biz-sku-4-rep" || bizLine4.Qty != 44 || bizLine4.Revision != 2 {
		t.Fatalf("business line #4 after repeater update: %+v", bizLine4)
	}
}

func TestResourceConnectionRejectsCrossPoolManagersAnd2PCFeatures(t *testing.T) {
	t.Parallel()
	connA := relationDB(t)
	connB := relationDB(t)

	// Cross-pool RelationManager (parent on connA, child on connB) must fail at BindManagers.
	parent, err := laravelmodel.Compile(resource.Definition[multiDBOrder]{
		Key:         "orders",
		Title:       "Orders",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("title", "Title", fields.Editable())},
	}, laravelmodel.Options[multiDBOrder]{
		Connection: connA,
		Scope:      func(_ context.Context, q *model.Builder[multiDBOrder]) *model.Builder[multiDBOrder] { return q },
		Authorize:  func(context.Context, resource.Operation, *multiDBOrder) error { return nil },
		RelationManagers: []laravelmodel.RelationManager[multiDBOrder]{
			laravelmodel.Related[multiDBOrder, multiDBLine]("lines", "lines").AllowCreate(),
		},
	})
	if err != nil {
		t.Fatalf("compile parent: %v", err)
	}
	child, err := laravelmodel.Compile(resource.Definition[multiDBLine]{
		Key:         "lines",
		Title:       "Lines",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("sku", "SKU", fields.Editable())},
	}, laravelmodel.Options[multiDBLine]{
		Connection: connB,
		Scope:      func(_ context.Context, q *model.Builder[multiDBLine]) *model.Builder[multiDBLine] { return q },
		Authorize:  func(context.Context, resource.Operation, *multiDBLine) error { return nil },
	})
	if err != nil {
		t.Fatalf("compile child: %v", err)
	}
	if err := laravelmodel.BindManagers(map[string]laravelmodel.Compiled{"orders": parent, "lines": child}); err == nil {
		t.Fatal("expected cross-pool RelationManager bind error")
	}

	// Separate queued imports still require history on the business writer.
	_, err = laravelmodel.Compile(resource.Definition[multiDBOrder]{
		Key:         "orders-hist",
		Title:       "Orders",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("title", "Title", fields.Editable())},
	}, laravelmodel.Options[multiDBOrder]{
		Connection: connA,
		Scope:      func(_ context.Context, q *model.Builder[multiDBOrder]) *model.Builder[multiDBOrder] { return q },
		Authorize:  func(context.Context, resource.Operation, *multiDBOrder) error { return nil },
		Import: new(laravelmodel.ImportOptions[multiDBOrder]).Fields("title").MatchBy("title").
			AllowCreate().AllowQueue().AllowApply(),
	})
	if err == nil || !strings.Contains(err.Error(), "revisions and history") {
		t.Fatalf("expected required history, got %v", err)
	}
}

func testRatingAuthority(t *testing.T, appCtx, bizCtx context.Context, c laravelmodel.Compiled) {
	t.Helper()
	row := multiDBOrder{ID: 99, Revision: 1, Title: "Sample", Status: "open"}
	if err := model.Create(bizCtx, &row); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Update(appCtx, "99", resource.Mutation{
		Revision: "1", Values: map[string]json.RawMessage{"price": json.RawMessage("4")},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(bizCtx, "DELETE FROM multidb_orders WHERE id = 99"); err != nil {
		t.Fatal(err)
	}
}
