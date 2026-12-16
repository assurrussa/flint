package main

import (
	"context"
	"slices"

	"example.test/flint-consumer/bootstrap"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type TreeCategory struct {
	ID       int64         `db:"id,pk"`
	ParentID *int64        `db:"parent_id"`
	Name     string        `db:"name"`
	Sort     int64         `db:"sort_order"`
	Hidden   bool          `db:"hidden"`
	Revision int64         `db:"revision"`
	Parent   *TreeCategory `model:"belongs_to,foreign_key=parent_id"`
}

func (TreeCategory) TableName() string { return "consumer_tree_categories" }

type TreeDepartment struct {
	ID       int64           `db:"id,pk"`
	ParentID *int64          `db:"parent_id"`
	Name     string          `db:"name"`
	Sort     int64           `db:"sort_order"`
	Visible  bool            `db:"visible"`
	Revision int64           `db:"revision"`
	Parent   *TreeDepartment `model:"belongs_to,foreign_key=parent_id"`
}

func (TreeDepartment) TableName() string { return "consumer_tree_departments" }

type TreeTeam struct {
	ID          int64            `db:"id,pk"`
	Name        string           `db:"name"`
	Revision    int64            `db:"revision"`
	Departments []TreeDepartment `model:"belongs_to_many,table=consumer_tree_team_departments,parent_column=team_id,related_column=department_id"`
}

func (TreeTeam) TableName() string { return "consumer_tree_teams" }

func runTreePickerDemo(env *config.Env) error {
	host, panel := bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
		return append(modules, flint.Module{
			ID: "org.tree_picker",
			Resources: []flint.Registration{
				treeCategoriesResource(),
				treeTeamsResource(),
			},
		})
	})
	host.Migrations = append(host.Migrations,
		db.Migration{Name: "2026_12_16_130000_create_tree_picker_tables", Run: createTreePickerTables},
	)
	host.Seeders = append(slices.Clone(host.Seeders),
		laravel.Seeder{Name: "tree_picker", Run: seedTreePickerData},
	)
	return panel.Run(host)
}

func createTreePickerTables(ctx context.Context) error {
	if err := schema.Create(ctx, "consumer_tree_categories", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("parent_id").Nullable()
		table.String("name")
		table.BigInteger("sort_order").Default(0)
		table.Boolean("hidden").Default(false)
		table.BigInteger("revision").Default(1)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "consumer_tree_departments", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("parent_id").Nullable()
		table.String("name")
		table.BigInteger("sort_order").Default(0)
		table.Boolean("visible").Default(true)
		table.BigInteger("revision").Default(1)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "consumer_tree_teams", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.BigInteger("revision").Default(1)
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "consumer_tree_team_departments", func(table *schema.Blueprint) {
		table.BigInteger("team_id")
		table.BigInteger("department_id")
		table.Primary("team_id", "department_id")
	})
}

func seedTreePickerData(ctx context.Context) error {
	p1 := int64(1)
	p2 := int64(2)
	cats := []TreeCategory{
		{ID: 1, Name: "Electronics", Sort: 1, Revision: 1},
		{ID: 2, ParentID: &p1, Name: "Computers", Sort: 1, Revision: 1},
		{ID: 3, ParentID: &p2, Name: "Laptops", Sort: 1, Revision: 1},
		{ID: 4, Name: "Accessories", Sort: 2, Revision: 1},
		{ID: 5, ParentID: &p1, Name: "Secret Internal", Sort: 3, Hidden: true, Revision: 1},
	}
	for i := range cats {
		if err := model.Create(ctx, &cats[i]); err != nil {
			return err
		}
	}

	depts := []TreeDepartment{
		{ID: 1, Name: "Holding", Sort: 1, Visible: false, Revision: 1},
		{ID: 2, ParentID: &p1, Name: "Engineering", Sort: 1, Visible: true, Revision: 1},
		{ID: 3, ParentID: &p2, Name: "Backend", Sort: 1, Visible: true, Revision: 1},
		{ID: 4, ParentID: &p2, Name: "Frontend", Sort: 2, Visible: true, Revision: 1},
	}
	for i := range depts {
		if err := model.Create(ctx, &depts[i]); err != nil {
			return err
		}
	}

	team := TreeTeam{ID: 1, Name: "Core Platform", Revision: 1}
	return model.Create(ctx, &team)
}

func treeCategoriesResource() flint.Registration {
	visible := func(_ context.Context, q *model.Builder[TreeCategory]) *model.Builder[TreeCategory] {
		return q.WhereEq("hidden", false)
	}
	return flint.Model(flint.Resource[TreeCategory]{
		Key:         "tree-categories",
		Title:       "Tree categories",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
	}, flint.ModelOptions[TreeCategory]{
		Scope:     visible,
		Authorize: func(context.Context, resource.Operation, *TreeCategory) error { return nil },
		Relations: []flint.Relation[TreeCategory]{
			flint.BelongsTo[TreeCategory, TreeCategory](
				"parent", "Parent category", "parent",
				visible, func(c TreeCategory) string { return c.Name },
				fields.Editable(),
				fields.Tree("parent_id", fields.TreeOrderBy("sort_order"), fields.TreeSearchColumn("name")),
			),
		},
	})
}

func treeTeamsResource() flint.Registration {
	visibleDepts := func(_ context.Context, q *model.Builder[TreeDepartment]) *model.Builder[TreeDepartment] {
		return q.WhereEq("visible", true)
	}
	return flint.Model(flint.Resource[TreeTeam]{
		Key:         "tree-teams",
		Title:       "Tree teams",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
	}, flint.ModelOptions[TreeTeam]{
		Scope: func(_ context.Context, q *model.Builder[TreeTeam]) *model.Builder[TreeTeam] {
			return q.WhereGt("id", int64(0))
		},
		Authorize: func(context.Context, resource.Operation, *TreeTeam) error { return nil },
		Relations: []flint.Relation[TreeTeam]{
			flint.BelongsToMany[TreeTeam, TreeDepartment](
				"departments", "Departments", "departments",
				visibleDepts, func(d TreeDepartment) string { return d.Name },
				fields.Editable(),
				fields.Tree("parent_id", fields.TreeLeafOnly(), fields.TreeOrderBy("sort_order"), fields.TreeSearchColumn("name")),
			).AllowAttach(func(context.Context, TreeTeam, TreeDepartment) error { return nil }).
				AllowDetach(func(context.Context, TreeTeam, TreeDepartment) error { return nil }).Build(),
		},
	})
}
