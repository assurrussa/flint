package adminauth

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

// Migrations installs Flint's administrator catalog and server-side session store.
func Migrations() []db.Migration {
	return append([]db.Migration{
		{Name: "2026_12_04_000000_create_flint_admin_accounts_table", Run: migrateAccounts},
		{Name: "2026_12_04_000001_create_flint_admin_sessions_table", Run: migrateSessions},
	}, securityMigrations()...)
}

func migrateAccounts(ctx context.Context) error {
	name := panelstore.Table(ctx, panelstore.AdminAccounts)
	exists, err := schema.HasTable(ctx, name)
	if err != nil {
		return err
	}
	if !exists {
		if err := schema.Create(ctx, name, func(table *schema.Blueprint) {
			table.ID()
			table.String("email").Length(maxEmailBytes)
			table.String("password_hash")
		}); err != nil {
			return err
		}
	}

	// MySQL can leave the table in place if creating the unique index fails.
	// Check the index separately so a retry still enforces one row per email.
	index := panelstore.Table(ctx, panelstore.AdminEmailIndex)
	exists, err = schema.HasUnique(ctx, name, index)
	if err != nil || exists {
		return err
	}

	return schema.Alter(ctx, name, func(table *schema.Blueprint) {
		table.Unique("email").Name(index)
	})
}

func migrateSessions(ctx context.Context) error {
	name := panelstore.Table(ctx, panelstore.AdminSessions)
	exists, err := schema.HasTable(ctx, name)
	if err != nil {
		return err
	}
	if !exists {
		if err := schema.Create(ctx, name, func(table *schema.Blueprint) {
			table.String("id").Primary()
			table.BigInteger("user_id").Nullable()
			table.String("ip_address").Length(45).Nullable()
			table.Text("user_agent").Nullable()
			table.LongText("payload")
			table.Timestamp("last_activity")
		}); err != nil {
			return err
		}
	}

	index := panelstore.Table(ctx, panelstore.AdminExpiryIndex)
	exists, err = schema.HasIndex(ctx, name, index)
	if err != nil || exists {
		return err
	}

	return schema.Alter(ctx, name, func(table *schema.Blueprint) {
		table.Index("last_activity").Name(index)
	})
}
