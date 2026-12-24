//go:build !flintfast

package laravelmodel_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type policyOrder struct {
	ID       int64
	Number   string
	Status   string
	Note     string
	Cost     int64
	Margin   int64
	Settled  bool
	Revision int64
}

func (policyOrder) TableName() string { return "policy_orders" }

type fpHarness struct {
	db         *db.DB
	schemaFunc func(context.Context) (resource.FieldPolicy, error)
	recordFunc func(context.Context, policyOrder) (resource.FieldPolicy, error)
	store      laravelmodel.Compiled
	scoped     laravelmodel.FieldScoped
}

func newPolicyDB(t *testing.T) (context.Context, *db.DB) {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{importing.Migration()},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "fp.sqlite"),
		"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
	}))
	app.Command("migrate --force").AssertSuccessful()
	ctx := panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "1"})
	conn := db.From(ctx)
	ddl := `CREATE TABLE policy_orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		number TEXT NOT NULL UNIQUE,
		status TEXT NOT NULL,
		note TEXT NOT NULL,
		cost INTEGER NOT NULL,
		margin INTEGER NOT NULL,
		settled BOOLEAN NOT NULL DEFAULT 0,
		revision INTEGER NOT NULL DEFAULT 1
	)`
	if _, err := db.Exec(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	seed := `INSERT INTO policy_orders (id, number, status, note, cost, margin, settled, revision) VALUES
		(1, 'ORD-001', 'open', 'Rush', 1500, 400, 0, 1),
		(2, 'ORD-002', 'paid', 'Locked', 2500, 700, 1, 1)`
	if _, err := db.Exec(ctx, seed); err != nil {
		t.Fatal(err)
	}
	return ctx, conn
}

func newPolicyHarness(
	t *testing.T, mutateOpts func(*laravelmodel.Options[policyOrder]),
) (context.Context, *fpHarness) {
	t.Helper()
	ctx, conn := newPolicyDB(t)
	h := &fpHarness{
		db: conn,
		schemaFunc: func(context.Context) (resource.FieldPolicy, error) {
			return resource.AllFields(), nil
		},
		recordFunc: func(_ context.Context, row policyOrder) (resource.FieldPolicy, error) {
			if row.Settled {
				return resource.AllFields().ReadOnly("cost"), nil
			}
			return resource.AllFields(), nil
		},
	}
	def := resource.Definition[policyOrder]{
		Key: "orders", Title: "Orders",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Integer("id", "ID"),
			fields.Text("number", "Number", fields.Editable(), fields.Required(), fields.Sortable(), fields.Searchable()),
			fields.Select("status", "Status", []resource.Choice{
				{Value: "open", Label: "Open"}, {Value: "paid", Label: "Paid"},
			}, fields.Editable(), fields.Filterable()),
			fields.Text("note", "Note", fields.Editable(), fields.Searchable()),
			fields.Integer("cost", "Cost", fields.Editable(), fields.Sortable(), fields.Filterable()),
			fields.Integer("margin", "Margin", fields.Sortable()),
			fields.Boolean("settled", "Settled", fields.Editable(), fields.Filterable(), fields.Badges(map[string]resource.Badge{
				"true": {Label: "Settled", Tone: "success"}, "false": {Label: "Open", Tone: "neutral"},
			})),
		},
		BulkUpdates: []resource.BulkUpdate{
			{Key: "zero-cost", Label: "Zero cost", Values: map[string]any{"cost": int64(0)}},
			{Key: "clear-note", Label: "Clear note", Values: map[string]any{"note": "Cleared"}},
		},
		BatchEdit: []string{"note", "cost"},
		Presentation: resource.Presentation{
			TitleField: "number",
			Inline:     []string{"status"},
			Duplicate:  []string{"note", "cost"},
			EditLayout: &resource.FormLayout{
				Tabs: []resource.FormTab{
					{
						Key: "main", Title: "Main",
						Sections: []resource.FormSection{
							{Key: "general", Title: "General", Fields: []string{"number", "status", "note"}, SaveIndependently: true},
							{Key: "finance", Title: "Finance", Fields: []string{"cost"}, SaveIndependently: true},
						},
					},
				},
			},
			Grid: &resource.GridPresentation{
				SummaryFields: []string{"cost", "margin"},
				FilterLinks:   &resource.GridFilterLinks{Key: "settled", Values: []string{"true", "false"}},
			},
		},
	}
	opts := laravelmodel.Options[policyOrder]{
		Scope: func(_ context.Context, q *model.Builder[policyOrder]) *model.Builder[policyOrder] { return q },
		Authorize: func(context.Context, resource.Operation, *policyOrder) error {
			return nil
		},
		AuthorizeFields: func(ctx context.Context) (resource.FieldPolicy, error) {
			return h.schemaFunc(ctx)
		},
		AuthorizeRecordFields: func(ctx context.Context, row policyOrder) (resource.FieldPolicy, error) {
			return h.recordFunc(ctx, row)
		},
		Export: new(laravelmodel.ExportOptions[policyOrder]).
			Fields("number", "status", "cost", "margin").
			Formats(excel.CSV).
			Authorize(func(context.Context) error { return nil }),
		History: laravelmodel.History[policyOrder]().
			Fields("number", "status", "note", "cost", "margin").
			AllowRestore().
			AuthorizeView(func(context.Context, policyOrder) error { return nil }).
			AuthorizeRestore(func(context.Context, policyOrder) error { return nil }),
	}
	if mutateOpts != nil {
		mutateOpts(&opts)
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	h.store = compiled
	h.scoped = asCap[laravelmodel.FieldScoped](t, compiled)
	return ctx, h
}

func TestFieldPolicyFailClosedUnknownKey(t *testing.T) {
	t.Parallel()
	ctx, h := newPolicyHarness(t, nil)
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("nonexistent_typo"), nil
	}
	if _, err := h.store.List(ctx, resource.Query{}); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("List with unknown schema field key = %v, want unknown field error", err)
	}

	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields(), nil
	}
	h.recordFunc = func(context.Context, policyOrder) (resource.FieldPolicy, error) {
		return resource.AllFields().ReadOnly("typo_col"), nil
	}
	if _, err := h.store.List(ctx, resource.Query{}); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("List with unknown record field key = %v, want unknown field error", err)
	}
}

func TestFieldPolicyListFilterSortSearchAndDescriptor(t *testing.T) {
	t.Parallel()
	ctx, h := newPolicyHarness(t, nil)
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin"), nil
	}

	desc, err := h.scoped.DescriptorFor(ctx, "", resource.List)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range desc.Fields {
		if f.Key == "cost" || f.Key == "margin" {
			t.Fatalf("hidden field %q leaked in descriptor", f.Key)
		}
	}
	if slices.ContainsFunc(desc.Filters, func(f resource.Filter) bool { return f.Key == "cost" }) {
		t.Fatal("hidden filter cost leaked in descriptor")
	}
	if slices.Contains(desc.BatchEdit, "cost") {
		t.Fatalf("hidden batch edit column leaked: %v", desc.BatchEdit)
	}
	if desc.Presentation.Grid != nil && len(desc.Presentation.Grid.SummaryFields) != 0 {
		t.Fatalf("hidden summary fields leaked: %v", desc.Presentation.Grid.SummaryFields)
	}
	if slices.Contains(desc.Presentation.Duplicate, "cost") {
		t.Fatalf("hidden duplicate field leaked: %v", desc.Presentation.Duplicate)
	}

	// Sort and filter on hidden field fail closed.
	_, err = h.store.List(ctx, resource.Query{Sort: resource.Sort{Key: "cost"}})
	if !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("sort by hidden cost = %v, want ErrInvalidQuery", err)
	}
	_, err = h.store.List(ctx, resource.Query{Filters: map[string]string{"cost": "1500"}})
	if !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("filter by hidden cost = %v, want ErrInvalidQuery", err)
	}

	// Search works on readable fields ("Rush") and hides hidden field ("note" when hidden).
	page, err := h.store.List(ctx, resource.Query{Filters: map[string]string{resource.Search: "Rush"}})
	if err != nil || len(page.Records) != 1 {
		t.Fatalf("search readable note = %+v, %v", page.Records, err)
	}
	if _, leaked := page.Records[0].Values["cost"]; leaked {
		t.Fatal("hidden cost leaked in list record")
	}

	// Hide "note": searching for "Rush" must NOT match the hidden note column!
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin", "note"), nil
	}
	page, err = h.store.List(ctx, resource.Query{Filters: map[string]string{resource.Search: "Rush"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 0 {
		t.Fatalf("search matched hidden note column: %+v", page.Records)
	}
}

func TestFieldPolicyCreateUpdateDuplicateAndValidation(t *testing.T) {
	t.Parallel()
	ctx, h := newPolicyHarness(t, func(opts *laravelmodel.Options[policyOrder]) {
		opts.History = opts.History.TransactionalWriters()
		opts.ValidateUpdate = func(_ context.Context, row policyOrder) (validation.Errors, error) {
			if row.Cost == 9999 {
				return validation.Errors{{Field: "cost", Messages: []string{"secret cost error"}}}, nil
			}
			return nil, nil
		}
		opts.Create = func(ctx context.Context, row *policyOrder) error {
			if row.Number == "" {
				row.Number = "AUTO-999"
			}
			return model.Create(ctx, row)
		}
	})

	// Hidden field on update returns unknown_field on _form (no disclosure).
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin"), nil
	}
	_, err := h.store.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"cost": json.RawMessage(`99`)},
	})
	assertValidationCode(t, err, "_form", "unknown_field")

	// Dynamically denied required create field ("number") can be omitted and filled by BeforeCreate.
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin").DenyCreate("number"), nil
	}
	created, err := h.store.Create(ctx, resource.Mutation{
		Values: map[string]json.RawMessage{
			"status": json.RawMessage(`"open"`), "note": json.RawMessage(`"New"`),
		},
	})
	if err != nil {
		t.Fatalf("create with dynamically denied required field failed: %v", err)
	}
	if created.Values["number"] != "AUTO-999" {
		t.Fatalf("created number = %v, want AUTO-999", created.Values["number"])
	}

	// DuplicateForm drops hidden fields ("cost") and keeps readable/creatable ones ("note").
	dup, err := h.store.DuplicateForm(ctx, "1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, leaked := dup.Values["cost"]; leaked {
		t.Fatal("DuplicateForm leaked hidden cost")
	}
	if dup.Values["note"] != "Rush" {
		t.Fatalf("DuplicateForm note = %v, want Rush", dup.Values["note"])
	}

	// Record-level read-only ("cost" on settled order #2) returns field_readonly.
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields(), nil
	}
	_, err = h.store.Update(ctx, "2", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"cost": json.RawMessage(`5000`)},
	})
	assertValidationCode(t, err, "cost", "field_readonly")

	// Validation error on hidden field collapses to _form.
	if _, err := db.Exec(ctx, "UPDATE policy_orders SET cost = 9999 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost"), nil
	}
	_, err = h.store.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"note": json.RawMessage(`"Trigger validate"`)},
	})
	var verr *resource.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	if _, leaked := verr.Fields["cost"]; leaked || verr.Fields["_form"] == "" {
		t.Fatalf("hidden validation error leaked: %+v", verr.Fields)
	}
}

func TestFieldPolicySectionsHMACInvalidation(t *testing.T) {
	t.Parallel()
	ctx, h := newPolicyHarness(t, nil)
	sec := asCap[laravelmodel.SectionEditable](t, h.store)

	// Accountant opens edit sections on open order #1: both general and finance exist.
	_, state, err := sec.EditSections(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	finance, ok := state.Sections["finance"]
	if !ok || len(finance.Values) != 1 || finance.Values["cost"] == nil {
		t.Fatalf("finance section = %+v, want updatable cost", finance)
	}

	// Settled order #2 locks cost: finance section must disappear.
	_, settledState, err := sec.EditSections(ctx, "2")
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := settledState.Sections["finance"]; exists {
		t.Fatalf("finance section should be hidden on settled order: %+v", settledState.Sections)
	}

	// Now revoke cost permission after loading the snapshot for order #1!
	// Saving the old finance section snapshot MUST fail closed (ErrForbidden).
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin"), nil
	}
	_, err = sec.SaveSection(ctx, "1", "finance", laravelmodel.SectionInput{
		Snapshot: finance.Snapshot,
		Values:   map[string]json.RawMessage{"cost": json.RawMessage(`1999`)},
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("SaveSection after revoking field permission = %v, want ErrForbidden", err)
	}
}

func TestFieldPolicyBatchEditAndBulkUpdate(t *testing.T) {
	t.Parallel()
	ctx, h := newPolicyHarness(t, nil)
	batch := asCap[laravelmodel.BatchEditable](t, h.store)
	actions := asCap[laravelmodel.ActionExecutable](t, h.store)

	// Manager hides cost -> BatchEditColumnsFor and BulkUpdatesFor omit cost/zero_cost.
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin"), nil
	}
	cols, err := h.scoped.BatchEditColumnsFor(ctx)
	if err != nil || len(cols) != 1 || cols[0].Key != "note" {
		t.Fatalf("BatchEditColumnsFor = %+v, %v", cols, err)
	}
	bulks, err := h.scoped.BulkUpdatesFor(ctx)
	if err != nil || len(bulks) != 1 || bulks[0].Key != "clear-note" {
		t.Fatalf("BulkUpdatesFor = %+v, %v", bulks, err)
	}
	err = actions.UpdateMany(ctx, "zero-cost", []resource.RevisionedID{{ID: "1", Revision: "1"}})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("UpdateMany on hidden cost = %v, want ErrForbidden", err)
	}

	// Accountant has cost in schema, but settled row #2 locks cost via AuthorizeRecordFields!
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields(), nil
	}
	_, err = batch.PreviewBatchEdit(ctx, []resource.BatchEditRecordInput{
		{ID: "2", Revision: "1", Values: map[string]json.RawMessage{"cost": json.RawMessage(`900`)}},
	})
	var batchErr *resource.BatchEditValidationError
	if !errors.As(err, &batchErr) || batchErr.Codes["2"]["cost"] != "field_readonly" {
		t.Fatalf("PreviewBatchEdit on settled row cost = %v, want field_readonly", err)
	}
	err = actions.UpdateMany(ctx, "zero-cost", []resource.RevisionedID{{ID: "2", Revision: "1"}})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("UpdateMany on settled row cost = %v, want ErrForbidden", err)
	}
}

func TestFieldPolicyExportAndImport(t *testing.T) {
	t.Parallel()
	baseCtx, h := newPolicyHarness(t, func(opts *laravelmodel.Options[policyOrder]) {
		opts.Import = new(laravelmodel.ImportOptions[policyOrder]).
			Fields("number", "note", "cost").
			MatchBy("number").
			AllowUpdate().
			AllowApply().
			Authorize(func(context.Context) error { return nil })
	})
	ctx, _ := journalFixture(t, baseCtx)
	exp := asCap[laravelmodel.Exportable](t, h.store)
	imp := asCap[laravelmodel.Importable](t, h.store)

	// Export with per-row record policy hiding margin on settled rows.
	h.recordFunc = func(_ context.Context, row policyOrder) (resource.FieldPolicy, error) {
		if row.Settled {
			return resource.AllFields().ReadOnly("cost").Hide("margin"), nil
		}
		return resource.AllFields(), nil
	}
	var buf bytes.Buffer
	if _, err := exp.Export(ctx, resource.Query{}, laravelmodel.ExportSelection{}, excel.CSV, "", &buf, 10); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 || lines[0] != "number,status,cost,margin" || !strings.HasSuffix(lines[2], ",2500,") {
		t.Fatalf("per-row redacted CSV:\n%s", buf.String())
	}

	// Manager hides cost -> Import cannot map cost (ErrInvalid), but can import [number, note].
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin"), nil
	}
	previewFn, err := imp.PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	csvWithCost := "number,note,cost\nORD-001,Updated,999\n"
	_, err = previewFn(importing.Request{
		Reader: strings.NewReader(csvWithCost), Size: int64(len(csvWithCost)),
		Format: excel.CSV, Mapping: map[string]int{"number": 1, "note": 2, "cost": 3},
	})
	if !errors.Is(err, importing.ErrInvalid) {
		t.Fatalf("import mapping hidden cost = %v, want ErrInvalid", err)
	}

	// Allowed subset [number, note] previews and applies cleanly!
	csvAllowed := "number,note\nORD-001,Imported note\n"
	prev, err := previewFn(importing.Request{
		Reader: strings.NewReader(csvAllowed), Size: int64(len(csvAllowed)), Format: excel.CSV,
	})
	if err != nil || !prev.Ready || prev.ErrorCount != 0 || prev.Confirmation == "" {
		t.Fatalf("allowed import preview = %+v, %v", prev, err)
	}

	// Changing field policy between Preview and Apply invalidates confirmation!
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("margin"), nil
	}
	applyFn, err := imp.PrepareImportApply(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = applyFn(importing.ApplyRequest{
		Request: importing.Request{
			Reader: strings.NewReader(csvAllowed), Size: int64(len(csvAllowed)), Format: excel.CSV, Mapping: prev.Mapping,
		},
		Confirmation: prev.Confirmation,
	})
	if err == nil {
		t.Fatal("apply succeeded after schema field policy changed")
	}

	// Accountant tries updating cost on settled ORD-002 -> preview marks operation_denied!
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields(), nil
	}
	previewFn, err = imp.PrepareImport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	csvLocked := "number,note,cost\nORD-002,Locked,9999\n"
	lockedPrev, err := previewFn(importing.Request{
		Reader: strings.NewReader(csvLocked), Size: int64(len(csvLocked)), Format: excel.CSV,
	})
	if err != nil {
		t.Fatal(err)
	}
	if lockedPrev.ErrorCount == 0 || !slices.ContainsFunc(lockedPrev.Errors, func(p importing.Problem) bool {
		return p.Code == "operation_denied"
	}) {
		t.Fatalf("import changing locked cost on settled row = %+v, want operation_denied", lockedPrev)
	}
}

func TestFieldPolicyHistoryAndRestore(t *testing.T) {
	t.Parallel()
	baseCtx, h := newPolicyHarness(t, nil)
	ctx, j := journalFixture(t, baseCtx)
	aud := asCap[laravelmodel.Auditable](t, h.store)

	// Accountant updates cost on open order #1 -> creates journal entry.
	if _, err := h.store.Update(ctx, "1", resource.Mutation{
		Revision: "1", Values: map[string]json.RawMessage{"cost": json.RawMessage(`1800`)},
	}); err != nil {
		t.Fatal(err)
	}
	events := historyEvents(t, ctx, j, 1)

	// Manager opens HistoryAccess -> cost and margin omitted from Fields/Current/Restorable and placed in Masked.
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin"), nil
	}
	access, err := aud.HistoryAccess(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(access.Fields, "cost") ||
		slices.Contains(access.Restorable, "cost") ||
		!slices.Contains(access.Masked, "cost") {
		t.Fatalf("HistoryAccess leaked cost: fields=%v restorable=%v masked=%v", access.Fields, access.Restorable, access.Masked)
	}
	if _, leaked := access.Current["cost"]; leaked {
		t.Fatal("HistoryAccess.Current leaked cost")
	}

	// Direct WithHistoryRestore attempt on hidden cost MUST fail closed with ErrForbidden.
	restoreCtx := laravelmodel.WithHistoryRestore(ctx, events[0].ID, access.Scope)
	_, err = h.store.UpdateWithOutcome(restoreCtx, "1", resource.Mutation{
		Revision: "2", Values: map[string]json.RawMessage{"cost": json.RawMessage(`1800`)},
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("restore hidden field = %v, want ErrForbidden", err)
	}
}

func TestFieldPolicyMCPReadSummaryAndProposals(t *testing.T) {
	t.Parallel()
	baseCtx, h := newPolicyHarness(t, nil)
	ctx, _ := journalFixture(t, baseCtx)
	spec := laravelmodel.ReadSpec{
		Key: "orders", List: []string{"id", "number", "cost"}, Detail: []string{"id", "number", "note", "cost"},
		Summary: []string{"cost"}, Sorts: []string{"cost"}, Filters: []string{"cost"},
		ProposeUpdate: []string{"note", "cost"},
	}
	readPlan, err := laravelmodel.CompileRead(h.store, spec)
	if err != nil {
		t.Fatal(err)
	}
	propPlan, err := laravelmodel.CompileProposals(
		h.store, spec, map[string]laravelmodel.Compiled{"orders": h.store}, []laravelmodel.ReadSpec{spec},
	)
	if err != nil {
		t.Fatal(err)
	}

	// Manager hides cost -> ReadCatalogFor omits cost from List, Detail, Summary, Sorts, Filters.
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields().Hide("cost", "margin"), nil
	}
	cat, err := laravelmodel.ReadCatalogFor(ctx, readPlan)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Summary) != 0 || len(cat.Sorts) != 0 || len(cat.Filters) != 0 {
		t.Fatalf("ReadCatalogFor leaked hidden cost controls: %+v", cat)
	}
	page, err := readPlan.List(ctx, resource.Query{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("ReadPlan.List = %+v, %v", page, err)
	}
	if _, leaked := page.Items[0]["cost"]; leaked {
		t.Fatal("ReadPlan.List leaked cost")
	}
	if _, err := laravelmodel.Summarize(ctx, readPlan, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("Summarize hidden cost = %v, want ErrForbidden", err)
	}
	propFields, err := laravelmodel.ProposalFieldsFor(ctx, propPlan, resource.Update)
	if err != nil || len(propFields) != 1 || propFields[0].Key != "note" {
		t.Fatalf("ProposalFieldsFor = %+v, %v", propFields, err)
	}
	if _, err := propPlan.Prepare(ctx, resource.Update, "1", map[string]any{"cost": "99"}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("Prepare hidden cost = %v, want ErrForbidden", err)
	}

	// Accountant prepares cost proposal on open order #1, then order #1 becomes settled before Apply -> Apply fails closed!
	h.schemaFunc = func(context.Context) (resource.FieldPolicy, error) {
		return resource.AllFields(), nil
	}
	cand, err := propPlan.Prepare(ctx, resource.Update, "1", map[string]any{"cost": "1900"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE policy_orders SET settled = 1 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		_, err := propPlan.Apply(tx, cand, "prop-1", func() error { return nil })
		return err
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("Apply after record locked cost = %v, want ErrForbidden", err)
	}

	// Summarize fails closed when AuthorizeRecordFields hides summed cost on any matching row.
	h.recordFunc = func(_ context.Context, row policyOrder) (resource.FieldPolicy, error) {
		if row.Settled {
			return resource.AllFields().Hide("cost"), nil
		}
		return resource.AllFields(), nil
	}
	if _, err := laravelmodel.Summarize(ctx, readPlan, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("Summarize with per-row hidden cost = %v, want ErrForbidden", err)
	}
}

func TestFieldPolicyIsolatedConnectionAuthority(t *testing.T) {
	t.Parallel()
	appCtx, appDB := newPolicyDB(t)
	_, bizDB := newPolicyDB(t)
	if _, err := db.Exec(appCtx, "CREATE TABLE staff_flags (allow_cost BOOLEAN NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(appCtx, "INSERT INTO staff_flags (allow_cost) VALUES (0)"); err != nil {
		t.Fatal(err)
	}

	var sawAppDB bool
	compiled, err := laravelmodel.Compile(resource.Definition[policyOrder]{
		Key: "orders", Title: "Orders",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Integer("id", "ID"),
			fields.Text("number", "Number", fields.Editable()),
			fields.Integer("cost", "Cost", fields.Editable()),
		},
	}, laravelmodel.Options[policyOrder]{
		Connection: bizDB,
		Scope:      func(_ context.Context, q *model.Builder[policyOrder]) *model.Builder[policyOrder] { return q },
		Authorize:  func(context.Context, resource.Operation, *policyOrder) error { return nil },
		AuthorizeFields: func(ctx context.Context) (resource.FieldPolicy, error) {
			if db.From(ctx).Pool() != appDB.Pool() {
				return resource.NoFields(), errors.New("AuthorizeFields did not receive app connection")
			}
			allow, err := db.SelectOne[bool](ctx, "SELECT allow_cost FROM staff_flags LIMIT 1")
			if err != nil {
				return resource.NoFields(), err
			}
			sawAppDB = true
			if allow {
				return resource.AllFields(), nil
			}
			return resource.AllFields().Hide("cost"), nil
		},
		AuthorizeRecordFields: func(ctx context.Context, _ policyOrder) (resource.FieldPolicy, error) {
			if db.From(ctx).Pool() != appDB.Pool() {
				return resource.NoFields(), errors.New("AuthorizeRecordFields did not receive app connection")
			}
			return resource.AllFields(), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiled.List(appCtx, resource.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if !sawAppDB || len(page.Records) != 2 {
		t.Fatalf("sawAppDB=%v records=%d", sawAppDB, len(page.Records))
	}
	if _, leaked := page.Records[0].Values["cost"]; leaked {
		t.Fatal("cost leaked across isolated connection")
	}
	_, err = compiled.Update(appCtx, "1", resource.Mutation{
		Revision: "1", Values: map[string]json.RawMessage{"cost": json.RawMessage(`99`)},
	})
	assertValidationCode(t, err, "_form", "unknown_field")
}

func assertValidationCode(t *testing.T, err error, field, wantCode string) {
	t.Helper()
	var coded interface{ FieldErrorCodes() map[string]string }
	if !errors.As(err, &coded) {
		t.Fatalf("got error %v, want coded ValidationError with %s=%s", err, field, wantCode)
	}
	if got := coded.FieldErrorCodes()[field]; got != wantCode {
		t.Fatalf("FieldErrorCodes()[%q] = %q (all=%v), want %q", field, got, coded.FieldErrorCodes(), wantCode)
	}
}
