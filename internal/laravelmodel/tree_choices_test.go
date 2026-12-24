package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type treeCategory struct {
	ID       int64         `db:"id,pk"`
	TenantID int64         `db:"tenant_id"`
	ParentID *int64        `db:"parent_id"`
	Name     string        `db:"name"`
	Sort     int64         `db:"sort_order"`
	Hidden   bool          `db:"hidden"`
	Revision int64         `db:"revision"`
	Parent   *treeCategory `model:"belongs_to,foreign_key=parent_id"`
}

func (treeCategory) TableName() string { return "tree_categories" }

type treeMember struct {
	ID          int64          `db:"id,pk"`
	TenantID    int64          `db:"tenant_id"`
	Name        string         `db:"name"`
	Revision    int64          `db:"revision"`
	Departments []treeCategory `model:"belongs_to_many,table=tree_member_departments,parent_column=member_id,related_column=department_id"` //nolint:lll // struct tag
}

func (treeMember) TableName() string { return "tree_members" }

func setupTreeSchema(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, stmt := range []string{
		`CREATE TABLE tree_categories (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER NOT NULL,
			parent_id INTEGER,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			hidden BOOLEAN NOT NULL DEFAULT 0,
			revision INTEGER NOT NULL DEFAULT 1
		)`,
		`CREATE TABLE tree_members (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			revision INTEGER NOT NULL DEFAULT 1
		)`,
		`CREATE TABLE tree_member_departments (
			member_id INTEGER NOT NULL,
			department_id INTEGER NOT NULL,
			PRIMARY KEY (member_id, department_id)
		)`,
	} {
		if _, err := db.Exec(ctx, stmt); err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
}

func int64Ptr(v int64) *int64 { return &v }

type treeReadOnlyDecision struct{}

func (treeReadOnlyDecision) AllowsMutation() bool { return false }

func (treeReadOnlyDecision) Check(context.Context, string, ...rbac.ScopeRef) error { return nil }

func (treeReadOnlyDecision) Grants(context.Context, string) ([]rbac.ScopeRef, error) {
	return []rbac.ScopeRef{{}}, nil
}

func setupTreeCategoryFixture(t *testing.T) (context.Context, laravelmodel.Compiled, laravelmodel.TreeChoiceSource) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "tree.sqlite"),
	}))
	ctx := client.Context()
	setupTreeSchema(t, ctx)

	// Seed tree:
	// 1: Root A (visible)
	//   2: Branch A1 (visible)
	//     3: Leaf A1a (visible)
	//   4: Hidden Branch A2 (hidden=true)
	//     5: Child under hidden (visible=true, parent=4 hidden)
	// 6: Root B (visible) -> only child 7 is hidden=true (so Root B has NO visible children!)
	// 8 <-> 9: Deliberate DB cycle to test bounded depth + visited guard!
	// 10: Other tenant root (tenant=2)
	rows := []treeCategory{
		{ID: 1, TenantID: 1, Name: "Root A", Sort: 1, Revision: 1},
		{ID: 2, TenantID: 1, ParentID: int64Ptr(1), Name: "Branch A1", Sort: 1, Revision: 1},
		{ID: 3, TenantID: 1, ParentID: int64Ptr(2), Name: "Leaf A1a", Sort: 1, Revision: 1},
		{ID: 4, TenantID: 1, ParentID: int64Ptr(1), Name: "Hidden Branch A2", Sort: 2, Hidden: true, Revision: 1},
		{ID: 5, TenantID: 1, ParentID: int64Ptr(4), Name: "Child Under Hidden", Sort: 1, Revision: 1},
		{ID: 6, TenantID: 1, Name: "Root B", Sort: 2, Revision: 1},
		{ID: 7, TenantID: 1, ParentID: int64Ptr(6), Name: "Hidden Under B", Sort: 1, Hidden: true, Revision: 1},
		{ID: 8, TenantID: 1, ParentID: int64Ptr(9), Name: "Cycle X", Sort: 3, Revision: 1},
		{ID: 9, TenantID: 1, ParentID: int64Ptr(8), Name: "Cycle Y", Sort: 4, Revision: 1},
		{ID: 10, TenantID: 2, Name: "Tenant 2 Root", Sort: 1, Revision: 1},
	}
	for i := range rows {
		if err := model.Create(ctx, &rows[i]); err != nil {
			t.Fatalf("seed category %d: %v", rows[i].ID, err)
		}
	}

	visibleCats := func(_ context.Context, q *model.Builder[treeCategory]) *model.Builder[treeCategory] {
		return q.WhereEq("tenant_id", int64(1)).WhereEq("hidden", false)
	}

	compiledCats, err := laravelmodel.Compile(resource.Definition[treeCategory]{
		Key:         "categories",
		Title:       "Categories",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
	}, laravelmodel.Options[treeCategory]{
		Scope:     visibleCats,
		Authorize: func(context.Context, resource.Operation, *treeCategory) error { return nil },
		Relations: []laravelmodel.Relation[treeCategory]{
			laravelmodel.BelongsTo[treeCategory, treeCategory](
				"parent", "Parent category", "parent",
				visibleCats,
				func(c treeCategory) string { return c.Name },
				fields.Editable(),
				fields.Tree("parent_id", fields.TreeOrderBy("sort_order"), fields.TreeSearchColumn("name"), fields.TreeMaxDepth(8)),
			),
		},
	})
	if err != nil {
		t.Fatalf("Compile categories: %v", err)
	}
	treeSrc, ok := compiledCats.(laravelmodel.TreeChoiceSource)
	if !ok {
		t.Fatal("compiled categories does not implement TreeChoiceSource")
	}
	return ctx, compiledCats, treeSrc
}

func TestTreeChoicesScopeCyclesSelfRefAndLeafOnly(t *testing.T) {
	t.Parallel()
	ctx, compiledCats, treeSrc := setupTreeCategoryFixture(t)
	if !treeSrc.HasTreeFields() {
		t.Fatal("expected HasTreeFields() == true")
	}

	// 1. Roots return only visible NULL-parent nodes (1, 6); Root B has HasChildren=false (its only child 7 is hidden!).
	roots, err := treeSrc.TreeChoices(ctx, "", resource.Create, "parent", "", "")
	if err != nil {
		t.Fatalf("roots: %v", err)
	}
	if len(roots.Nodes) != 2 || roots.Nodes[0].ID != "1" || !roots.Nodes[0].HasChildren ||
		roots.Nodes[1].ID != "6" || roots.Nodes[1].HasChildren {
		t.Fatalf("unexpected roots: %+v", roots.Nodes)
	}

	// 2. Children of Root A (1) show only visible Branch A1 (2), never hidden Branch A2 (4).
	children1, err := treeSrc.TreeChoices(ctx, "", resource.Create, "parent", "1", "")
	if err != nil || len(children1.Nodes) != 1 || children1.Nodes[0].ID != "2" || !children1.Nodes[0].HasChildren {
		t.Fatalf("unexpected children of 1: %+v, err=%v", children1.Nodes, err)
	}

	// 3. Direct browse under hidden parent (4) or other-tenant parent (10) fails closed with ErrNotFound.
	if _, err := treeSrc.TreeChoices(ctx, "", resource.Create, "parent", "4", ""); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("hidden parent want ErrNotFound, got %v", err)
	}
	if _, err := treeSrc.TreeChoices(ctx, "", resource.Create, "parent", "10", ""); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("other-tenant parent want ErrNotFound, got %v", err)
	}

	// 4. Search terminates cleanly on DB cycle (8 <-> 9) and returns ancestor path for Leaf A1a.
	cycleSearch, err := treeSrc.TreeChoices(ctx, "", resource.Create, "parent", "", "Cycle")
	if err != nil || len(cycleSearch.Nodes) != 2 {
		t.Fatalf("cycle search failed: %+v, err=%v", cycleSearch, err)
	}
	leafSearch, err := treeSrc.TreeChoices(ctx, "", resource.Create, "parent", "", "Leaf A1a")
	if err != nil || len(leafSearch.Nodes) != 1 || !slices.Equal(leafSearch.Nodes[0].Path, []string{"Root A", "Branch A1"}) {
		t.Fatalf("leaf search path mismatch: %+v, err=%v", leafSearch, err)
	}

	// 5. Editing category #1 marks #1 and descendants (#2, #3) non-selectable and rejects self/descendant write with 422!
	editRoots, err := treeSrc.TreeChoices(ctx, "1", resource.Update, "parent", "", "")
	if err != nil || editRoots.Nodes[0].Selectable || !editRoots.Nodes[1].Selectable {
		t.Fatalf("edit #1 roots selectability mismatch: %+v, err=%v", editRoots.Nodes, err)
	}
	editKids, err := treeSrc.TreeChoices(ctx, "1", resource.Update, "parent", "2", "")
	if err != nil || len(editKids.Nodes) != 1 || editKids.Nodes[0].Selectable {
		t.Fatalf("descendant of edited #1 must not be selectable: %+v, err=%v", editKids.Nodes, err)
	}
	for _, badParent := range []string{"1", "2", "3", "4", "10"} {
		_, err := compiledCats.Update(ctx, "1", resource.Mutation{
			Revision: "1",
			Values:   map[string]json.RawMessage{"parent": json.RawMessage(`"` + badParent + `"`)},
		})
		var ve *resource.ValidationError
		if !errors.As(err, &ve) || ve.Fields["parent"] == "" {
			t.Fatalf("parent=%s want ValidationError on parent, got %v", badParent, err)
		}
	}
	// Valid move of #1 under #6 succeeds.
	if _, err := compiledCats.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"parent": json.RawMessage(`"6"`)},
	}); err != nil {
		t.Fatalf("valid parent update failed: %v", err)
	}

	// 6. RolePreview denies TreeChoices with ErrForbidden.
	roCtx := accesscheck.Bind(ctx, treeReadOnlyDecision{})
	if _, err := treeSrc.TreeChoices(roCtx, "", resource.Create, "parent", "", ""); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("RolePreview TreeChoices want ErrForbidden, got %v", err)
	}
}

func TestTreeChoicesBelongsToManyLeafOnlyAndScopedSubtree(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "tree-many.sqlite"),
	}))
	ctx := client.Context()
	setupTreeSchema(t, ctx)

	// Company (1, hidden from manager) -> Engineering (2, visible root) -> Backend (3, visible leaf), Frontend (4, visible leaf)
	for _, c := range []treeCategory{
		{ID: 1, TenantID: 1, Name: "Company", Sort: 1, Hidden: true, Revision: 1},
		{ID: 2, TenantID: 1, ParentID: int64Ptr(1), Name: "Engineering", Sort: 1, Revision: 1},
		{ID: 3, TenantID: 1, ParentID: int64Ptr(2), Name: "Backend", Sort: 1, Revision: 1},
		{ID: 4, TenantID: 1, ParentID: int64Ptr(2), Name: "Frontend", Sort: 2, Revision: 1},
	} {
		row := c
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	member := treeMember{ID: 1, TenantID: 1, Name: "Alice", Revision: 1}
	if err := model.Create(ctx, &member); err != nil {
		t.Fatal(err)
	}

	scopedDepts := func(_ context.Context, q *model.Builder[treeCategory]) *model.Builder[treeCategory] {
		return q.WhereEq("tenant_id", int64(1)).WhereEq("hidden", false)
	}
	compiled, err := laravelmodel.Compile(resource.Definition[treeMember]{
		Key:         "members",
		Title:       "Members",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("name", "Name", fields.Editable(), fields.Required())},
	}, laravelmodel.Options[treeMember]{
		Scope: func(_ context.Context, q *model.Builder[treeMember]) *model.Builder[treeMember] {
			return q.WhereEq("tenant_id", int64(1))
		},
		Authorize: func(context.Context, resource.Operation, *treeMember) error { return nil },
		Relations: []laravelmodel.Relation[treeMember]{
			laravelmodel.BelongsToMany[treeMember, treeCategory](
				"departments", "Departments", "departments",
				scopedDepts,
				func(c treeCategory) string { return c.Name },
				fields.Editable(),
				fields.Tree("parent_id", fields.TreeLeafOnly(), fields.TreeOrderBy("sort_order"), fields.TreeSearchColumn("name")),
			).AllowAttach(func(context.Context, treeMember, treeCategory) error { return nil }).
				AllowDetach(func(context.Context, treeMember, treeCategory) error { return nil }).Build(),
		},
	})
	if err != nil {
		t.Fatalf("Compile members: %v", err)
	}
	treeSrc, ok := compiled.(laravelmodel.TreeChoiceSource)
	if !ok {
		t.Fatal("compiled members does not implement TreeChoiceSource")
	}

	// Scoped subtree root surfaces Engineering (2) with HasChildren=true, Selectable=false (LeafOnly!).
	roots, err := treeSrc.TreeChoices(ctx, "1", resource.Update, "departments", "", "")
	if err != nil || len(roots.Nodes) != 1 || roots.Nodes[0].ID != "2" || !roots.Nodes[0].HasChildren || roots.Nodes[0].Selectable {
		t.Fatalf("unexpected subtree roots: %+v, err=%v", roots.Nodes, err)
	}
	kids, err := treeSrc.TreeChoices(ctx, "1", resource.Update, "departments", "2", "")
	if err != nil || len(kids.Nodes) != 2 || !kids.Nodes[0].Selectable || !kids.Nodes[1].Selectable {
		t.Fatalf("unexpected subtree leaves: %+v, err=%v", kids.Nodes, err)
	}

	// Submitting non-leaf Engineering (2) directly is rejected server-side with 422!
	_, err = compiled.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"departments": json.RawMessage(`["2"]`)},
	})
	var ve *resource.ValidationError
	if !errors.As(err, &ve) || ve.Fields["departments"] == "" {
		t.Fatalf("non-leaf BelongsToMany want ValidationError, got %v", err)
	}

	// Submitting leaf IDs (3, 4) succeeds and persists exact IDs.
	if _, err := compiled.Update(ctx, "1", resource.Mutation{
		Revision: "1",
		Values:   map[string]json.RawMessage{"departments": json.RawMessage(`["3","4"]`)},
	}); err != nil {
		t.Fatalf("valid leaf BelongsToMany update failed: %v", err)
	}
	formRec, err := compiled.Form(ctx, "1", resource.Update)
	if err != nil || !slices.Contains(formRec.TreeFields, "departments") {
		t.Fatalf("expected departments in TreeFields: %+v, err=%v", formRec.TreeFields, err)
	}
}
