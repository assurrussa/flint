package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type proposalProduct struct {
	ID         int64
	Name       string
	Price      int64
	CategoryID int64
	Category   *relatedCategory `model:"belongs_to"`
	Revision   int64
	Active     bool
}

type proposalFixture struct {
	spec                             laravelmodel.ReadSpec
	categories                       laravelmodel.ReadSpec
	models                           map[string]laravelmodel.Compiled
	hooks                            int
	changePrice, denyEdit, staleHook bool
	revokeDuringValidation           bool
	onCreateValidation               func()
	createCalls                      int
}

func proposalModel(t *testing.T) *proposalFixture {
	t.Helper()
	fixture := &proposalFixture{
		spec: laravelmodel.ReadSpec{
			Key: "products", Detail: []string{"id", "name", "price", "active"},
			ProposeCreate: []string{"name", "price", "category"}, ProposeUpdate: []string{"price", "active"},
		},
		categories: laravelmodel.ReadSpec{Key: "categories", List: []string{"id", "name"}, Detail: []string{"id", "name"}},
	}
	categories, err := laravelmodel.Compile(resource.Definition[relatedCategory]{
		Key: "categories", Title: "Categories", Presentation: resource.Presentation{TitleField: "name"},
		Fields: []resource.Field{fields.Integer("id", "ID"), fields.Text("name", "Name")},
	}, laravelmodel.Options[relatedCategory]{
		Authorize: func(context.Context, resource.Operation, *relatedCategory) error { return nil },
		Scope: func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
			return q.WhereNe("name", "Hidden")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture.models = map[string]laravelmodel.Compiled{"categories": categories, "products": fixture.product(t)}
	return fixture
}

func (f *proposalFixture) product(t *testing.T) laravelmodel.Compiled {
	t.Helper()
	validate := func(_ context.Context, row proposalProduct) (validation.Errors, error) {
		var invalid validation.Errors
		if row.Price < 0 {
			invalid.Add("price", "negative price")
		}
		return invalid, nil
	}
	products, err := laravelmodel.Compile(resource.Definition[proposalProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Presentation: resource.Presentation{TitleField: "name"},
		Fields: []resource.Field{
			fields.Integer("id", "ID"), fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable(), fields.Currency("KWD")),
			fields.Boolean("active", "Active", fields.Editable()),
		},
	}, laravelmodel.Options[proposalProduct]{
		Scope: func(_ context.Context, q *model.Builder[proposalProduct]) *model.Builder[proposalProduct] { return q },
		Authorize: func(_ context.Context, op resource.Operation, row *proposalProduct) error {
			if op == resource.Update && row == nil {
				t.Fatal("missing row for update policy")
			}
			return nil
		},
		Create: func(ctx context.Context, row *proposalProduct) error {
			f.createCalls++
			return model.Create(ctx, row)
		},
		ValidateCreate: func(ctx context.Context, row proposalProduct) (validation.Errors, error) {
			if f.onCreateValidation != nil {
				f.onCreateValidation()
			}
			return validate(ctx, row)
		},
		ValidateUpdate: func(ctx context.Context, row proposalProduct) (validation.Errors, error) {
			if f.revokeDuringValidation {
				f.denyEdit = true
			}
			return validate(ctx, row)
		},
		AuthorizeEdit: func(context.Context, proposalProduct) error {
			if f.denyEdit {
				return resource.ErrForbidden
			}
			return nil
		},
		AfterWrite: func(ctx context.Context, _ resource.Operation, row proposalProduct) error {
			f.hooks++
			if f.staleHook {
				return laravelmodel.ErrProposalStale
			}
			if f.changePrice {
				return model.Update(ctx, &row, db.Values{"price": int64(123)})
			}
			return nil
		},
		History: laravelmodel.History[proposalProduct]().Fields("price", "name", "active").TrackActions().TransactionalWriters(),
		Relations: []laravelmodel.Relation[proposalProduct]{
			laravelmodel.BelongsTo[proposalProduct]("category", "Category", "category",
				func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
					return q.WhereEq("available", true)
				},
				func(relatedCategory) string { return "private form label" }, fields.Required(), fields.Editable(), fields.HideOnDetail()),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return products
}

func (f *proposalFixture) compile(t *testing.T) laravelmodel.ProposalPlan {
	t.Helper()
	plan, err := laravelmodel.CompileProposals(f.models["products"], f.spec, f.models, []laravelmodel.ReadSpec{f.spec, f.categories})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func proposalDB(t *testing.T) context.Context {
	t.Helper()
	ctx := relationDB(t).Context(t.Context())
	if err := schema.Create(ctx, "proposal_products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.BigInteger("price")
		table.BigInteger("category_id")
		table.BigInteger("revision")
		table.Boolean("active")
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []relatedCategory{
		{Name: "Visible", Available: true}, {Name: "Unavailable"}, {Name: "Hidden", Available: true},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	return ctx
}

func TestProposalRegistration(t *testing.T) {
	t.Parallel()
	f := proposalModel(t)
	plan := f.compile(t)
	catalog := plan.Fields(resource.Create)
	if len(catalog) != 3 || catalog[2].Target != "categories" ||
		catalog[1].FractionDigits == nil || *catalog[1].FractionDigits != 3 {
		t.Fatalf("bad proposal metadata %+v", catalog)
	}
	for _, keys := range [][]string{{"id"}, {"category"}, {"price", "price"}, {"unknown"}, {"revision"}, {}} {
		spec := f.spec
		spec.ProposeUpdate = keys
		targets := []laravelmodel.ReadSpec{f.categories}
		if _, err := laravelmodel.CompileProposals(f.models["products"], spec, f.models, targets); err == nil {
			t.Fatalf("allowed unsupported fields: %q", keys)
		}
	}
	for _, targets := range [][]laravelmodel.ReadSpec{
		nil, {f.categories, f.categories}, {{Key: "categories", List: []string{"id", "name"}}},
	} {
		if _, err := laravelmodel.CompileProposals(f.models["products"], f.spec, f.models, targets); err == nil {
			t.Fatalf("allowed unsafe target: %+v", targets)
		}
	}
}

func TestProposalPreviewDoesNotWrite(t *testing.T) {
	t.Parallel()
	ctx := proposalDB(t)
	f := proposalModel(t)
	plan := f.compile(t)
	for _, values := range []map[string]any{
		{"name": "X", "price": "10", "category": "2"},
		{"name": "X", "price": "10", "category": "3"},
		{"name": "X", "price": "10", "category": "01"},
		{"name": "X", "price": 10, "category": "1"},
		{"name": "X", "price": "10", "category_id": "1"},
		{"name": "X", "category": "1"},
		{"name": "X", "price": "-1", "category": "1"},
	} {
		if _, err := plan.Prepare(ctx, resource.Create, "", values); err == nil {
			t.Fatalf("allowed %+v", values)
		}
	}
	grants := exportGrants{"resource.products.list": {{}}, "resource.products.create": {{}}, "resource.categories.list": {{}}}
	restricted := accesscheck.Bind(ctx, previewOnlyGrants{grants})
	c, err := plan.Prepare(restricted, resource.Create, "", map[string]any{"name": "X", "price": "0", "category": "1"})
	if err != nil || len(c.Changes) != 3 || c.Changes[2].DisplayAfter != "Visible" || c.Changes[2].After != "1" {
		t.Fatal(c, err)
	}
	if title, err := plan.Review(restricted, c, ""); err != nil || title != "X" {
		t.Fatal(title, err)
	}
	delete(grants, "resource.categories.list")
	if _, err = plan.Review(restricted, c, ""); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal(err)
	}
	if rows, err := model.Query[proposalProduct]().Get(ctx); err != nil || len(rows) != 0 || f.hooks != 0 {
		t.Fatal(rows, err)
	}
}

func applyProposal(ctx context.Context, plan laravelmodel.ProposalPlan, c laravelmodel.ProposalCandidate) (string, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (string, error) {
		return plan.Apply(tx, c, "p_123", func() error { return nil })
	})
}

func TestProposalConfirmedWrites(t *testing.T) {
	t.Parallel()
	ctx, j := journalFixture(t, proposalDB(t))
	f := proposalModel(t)
	plan := f.compile(t)
	values := map[string]any{"name": "X", "price": "9007199254740993", "category": "1"}
	c, err := plan.Prepare(ctx, resource.Create, "", values)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var stored laravelmodel.ProposalCandidate
	if err = json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	f.changePrice = true
	if _, err = applyProposal(ctx, plan, stored); err == nil || errors.Is(err, laravelmodel.ErrProposalStale) {
		t.Fatal(err)
	}
	historyEvents(t, ctx, j, 0)
	f.changePrice = false
	id, err := applyProposal(ctx, plan, stored)
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	if title, err := plan.Review(ctx, stored, id); err != nil || title != "X" {
		t.Fatal(title, err)
	}
	events := historyEvents(t, ctx, j, 1)
	if events[0].Metadata["proposal_id"] != "p_123" || events[0].Revision != "1" {
		t.Fatal(events)
	}
	update, err := plan.Prepare(ctx, resource.Update, id, map[string]any{"price": "1234", "active": true})
	if err != nil || update.Changes[0].Before != "9007199254740993" {
		t.Fatal(update, err)
	}
	f.changePrice = true
	if _, err = applyProposal(ctx, plan, update); err == nil || errors.Is(err, laravelmodel.ErrProposalStale) {
		t.Fatal(err)
	}
	historyEvents(t, ctx, j, 1)
	f.changePrice = false
	if _, err = applyProposal(ctx, plan, update); err != nil {
		t.Fatal(err)
	}
	events = historyEvents(t, ctx, j, 2)
	if events[0].Metadata["proposal_id"] != "p_123" || events[0].Revision != "2" {
		t.Fatal(events)
	}
	if _, err = applyProposal(ctx, plan, update); !errors.Is(err, laravelmodel.ErrProposalStale) {
		t.Fatal(err)
	}
	noop, err := plan.Prepare(ctx, resource.Update, id, map[string]any{"price": "1234"})
	if err != nil || len(noop.Changes) != 0 {
		t.Fatal(noop, err)
	}
	if title, err := plan.Review(ctx, noop, ""); err != nil || title != "X" {
		t.Fatal(title, err)
	}
	noop.Scope = "other"
	if _, err := plan.Review(ctx, noop, ""); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	historyEvents(t, ctx, j, 2)
}

func TestProposalHookCannotCommitAStaleDecision(t *testing.T) {
	t.Parallel()
	ctx, j := journalFixture(t, proposalDB(t))
	f := proposalModel(t)
	plan := f.compile(t)
	c, err := plan.Prepare(ctx, resource.Create, "", map[string]any{"name": "X", "price": "120", "category": "1"})
	if err != nil {
		t.Fatal(err)
	}
	restricted := accesscheck.Bind(ctx, previewOnlyGrants{exportGrants{
		"resource.products.list": {{}}, "resource.products.create": {{}}, "resource.categories.list": {{}},
	}})
	if _, err = applyProposal(restricted, plan, c); !errors.Is(err, resource.ErrForbidden) || f.hooks != 0 {
		t.Fatal(err)
	}
	f.staleHook = true
	if _, err = applyProposal(ctx, plan, c); err == nil || errors.Is(err, laravelmodel.ErrProposalStale) {
		t.Fatal(err)
	}
	if rows, err := model.Query[proposalProduct]().Get(ctx); err != nil || len(rows) != 0 || f.hooks != 1 {
		t.Fatal(rows, err)
	}
	historyEvents(t, ctx, j, 0)
}

func TestProposalRechecksCreateBeforeWriter(t *testing.T) {
	for _, permission := range []string{"resource.products.create", "resource.products.list", "resource.categories.list"} {
		t.Run(permission, func(t *testing.T) {
			ctx, journal := journalFixture(t, proposalDB(t))
			f := proposalModel(t)
			plan := f.compile(t)
			grants := exportGrants{
				"resource.products.list": {{}}, "resource.products.create": {{}}, "resource.categories.list": {{}},
			}
			ctx = accesscheck.Bind(ctx, grants)
			values := map[string]any{"name": "X", "price": "120", "category": "1"}
			candidate, err := plan.Prepare(ctx, resource.Create, "", values)
			if err != nil {
				t.Fatal(err)
			}
			f.onCreateValidation = func() { delete(grants, permission) }
			if _, err = applyProposal(ctx, plan, candidate); err == nil || f.createCalls != 0 {
				t.Fatalf("writer called %d times after permission withdrawal, error %v", f.createCalls, err)
			}
			historyEvents(t, ctx, journal, 0)
		})
	}
}

func TestProposalRechecksExactSourceAndRights(t *testing.T) {
	t.Parallel()
	ctx, j := journalFixture(t, proposalDB(t))
	f := proposalModel(t)
	plan := f.compile(t)
	c, err := plan.Prepare(ctx, resource.Create, "", map[string]any{"name": "X", "price": "120", "category": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Table("related_categories").WhereEq("id", 1).Update(ctx, db.Values{"name": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	if _, err = applyProposal(ctx, plan, c); !errors.Is(err, laravelmodel.ErrProposalStale) {
		t.Fatal(err)
	}
	row := proposalProduct{Name: "X", Price: 120, Revision: 1, CategoryID: 1}
	if err = model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	u, err := plan.Prepare(ctx, resource.Update, "1", map[string]any{"price": "115"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := errors.New("expired before writing")
	err = db.Transaction(ctx, func(tx context.Context) error {
		_, err := plan.Apply(tx, u, "p_123", func() error { return deadline })
		return err
	})
	if !errors.Is(err, deadline) {
		t.Fatal(err)
	}
	f.denyEdit = true
	if _, err = applyProposal(ctx, plan, u); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err = plan.Review(ctx, u, ""); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal(err)
	}
	f.denyEdit = false
	if err = model.Update(ctx, &row, db.Values{"price": int64(100)}); err != nil {
		t.Fatal(err)
	}
	if _, err = applyProposal(ctx, plan, u); !errors.Is(err, laravelmodel.ErrProposalStale) {
		t.Fatal(err)
	}
	if f.hooks != 0 {
		t.Fatalf("unexpected writes: %d", f.hooks)
	}
	historyEvents(t, ctx, j, 0)
}

func TestProposalRechecksEditPolicyAfterValidation(t *testing.T) {
	t.Parallel()
	ctx, journal := journalFixture(t, proposalDB(t))
	f := proposalModel(t)
	plan := f.compile(t)
	row := proposalProduct{Name: "X", Price: 120, Revision: 1, CategoryID: 1}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	change, err := plan.Prepare(ctx, resource.Update, "1", map[string]any{"price": "115"})
	if err != nil {
		t.Fatal(err)
	}
	f.revokeDuringValidation = true
	_, err = applyProposal(ctx, plan, change)
	if !f.denyEdit || !errors.Is(err, resource.ErrForbidden) || f.hooks != 0 {
		t.Fatalf("revoked during validation: denied=%t, hooks=%d, err=%v", f.denyEdit, f.hooks, err)
	}
	stored, err := model.Query[proposalProduct]().Find(ctx, "1")
	if err != nil || stored.Price != 120 || stored.Revision != 1 {
		t.Fatal("denied proposal changed the record", stored, err)
	}
	historyEvents(t, ctx, journal, 0)
}
