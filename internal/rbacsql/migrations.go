package rbacsql

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

// Migrations installs the authoritative access catalog.
func Migrations() []db.Migration {
	return []db.Migration{{Name: "2026_12_04_000010_create_flint_access_catalog", Run: migrateCatalog}}
}

func migrateCatalog(ctx context.Context) error {
	tables := []struct {
		suffix string
		define func(*schema.Blueprint)
	}{
		{generationTable, func(table *schema.Blueprint) {
			table.Integer("singleton_id").Primary()
			table.BigInteger("generation")
		}},
		{membersTable, func(table *schema.Blueprint) {
			table.String("member_key").Length(64).Primary()
			table.String("member_namespace").Length(128)
			table.Text("member_subject")
		}},
		{rolesTable, func(table *schema.Blueprint) {
			table.String("role_id").Length(128).Primary()
			table.String("display_name")
		}},
		{permissionsTable, func(table *schema.Blueprint) {
			table.String("permission_id").Length(64).Primary()
			table.String("role_id").Length(128)
			table.String("permission_key").Length(128)
		}},
		{assignmentsTable, func(table *schema.Blueprint) {
			table.String("assignment_key").Length(64).Primary()
			table.String("member_key").Length(64)
			table.String("role_id").Length(128)
			table.String("scope_kind").Length(128)
			table.Text("scope_id")
		}},
	}
	dialect := db.From(ctx).Dialect()
	for _, table := range tables {
		if err := ensureTable(ctx, dialect, panelstore.Table(ctx, table.suffix), table.define); err != nil {
			return err
		}
	}
	query := db.Table(panelstore.Table(ctx, generationTable)).On(db.From(ctx).Writer())
	exists, err := query.Where("singleton_id", "=", 1).Exists(ctx)
	if err != nil || exists {
		return err
	}
	return query.Insert(ctx, db.Values{"singleton_id": 1, "generation": 0})
}

func ensureTable(ctx context.Context, dialect db.Dialect, name string, define func(*schema.Blueprint)) error {
	// Retrying a MySQL migration must also work after partially applied DDL.
	exists, err := schema.HasTable(ctx, name)
	if err != nil || exists {
		return err
	}
	return schema.Create(ctx, name, func(table *schema.Blueprint) {
		if dialect == db.MySQL || dialect == db.MariaDB {
			table.Engine("InnoDB")
		}
		define(table)
	})
}
