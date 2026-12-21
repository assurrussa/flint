package adminauth

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	lastUsedStepField = "last_used_step"
	issuerField       = "issuer"
	operationField    = "operation"
)

// Migrations installs Flint's administrator catalog and server-side session store.
func Migrations() []db.Migration {
	migrations := []db.Migration{
		{Name: "2026_12_04_000000_create_flint_admin_accounts_table", Run: migrateAccounts},
		{Name: "2026_12_04_000001_create_flint_admin_sessions_table", Run: migrateSessions},
	}
	migrations = append(migrations, securityMigrations()...)
	migrations = append(migrations, mailLimitMigrations()...)
	migrations = append(migrations, ProfileMigration)
	return append(migrations,
		db.Migration{Name: "2026_12_04_010010_flint_admin_proof_indexes", Run: migrateProofIndexes},
		db.Migration{Name: "2026_12_06_230000_flint_admin_trash", Run: migrateTrash},
		db.Migration{Name: "2026_12_05_010100_flint_admin_session_deadlines", Run: migrateSessionDeadlines},
		db.Migration{Name: "2026_12_21_000001_flint_admin_verification", Run: migrateVerification},
	)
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

func migrateProofIndexes(ctx context.Context) error {
	table := panelstore.Table(ctx, AdminProofs)
	indexes := []struct {
		name    string
		columns []string
	}{
		{"admin_proof_at", []string{expiryField, "id"}},
		{"admin_proof_q", []string{purposeField, digestField}},
	}
	for _, index := range indexes {
		name := panelstore.Table(ctx, index.name)
		exists, err := schema.HasIndex(ctx, table, name)
		if err != nil {
			return err
		}
		if !exists {
			err = schema.Alter(ctx, table, func(table *schema.Blueprint) {
				table.Index(index.columns...).Name(name)
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func migrateTrash(ctx context.Context) error {
	table := panelstore.Table(ctx, panelstore.AdminAccounts)
	if exists, err := schema.HasColumn(ctx, table, "deleted_at"); err != nil || exists {
		return err
	}
	return schema.Alter(ctx, table, func(b *schema.Blueprint) { b.Timestamp("deleted_at").Nullable() })
}

// RequiredTables describes the columns used by the independent account and session stores.
func RequiredTables(sso bool) map[string][]string {
	tables := map[string][]string{
		panelstore.AdminSessions: {
			"id", "user_id", "ip_address", "user_agent", payloadField, "last_activity", absoluteColumn, idleColumn,
		},
		panelstore.AdminAccounts: {
			"id", accountEmailField, accountPasswordHashField, "security_version", "display_name", "deleted_at",
			emailRequiredField, verifiedEmailField,
		},
		AdminFactors: {accountIDField, "kind", "revision", secretField, lastUsedStepField},
		AdminCodes:   {digestField, accountIDField, "used_at"},
		AdminProofs: {
			"id", accountIDField, purposeField, versionField, expiryField, attemptsField,
			digestField, targetField, deliveryIDField, codeSendsField, codeLastSentField,
		},
		AdminSpent: {digestField, accountIDField},
		AdminAudit: {"id", operationField, accountIDField, "action", "outcome", "created_at"},
		AdminOutbox: {
			"id", operationField, "event", payloadField, secretField, statusField, leaseField,
			mailDueField, expiryField, attemptsField, mailReceiptField,
		},
		adminMailBudget: {"id", codeSendsField, expiryField},
	}
	if sso {
		tables[ssoLinks] = []string{accountIDField, identityKeyField, ssoKeyField, issuerField, "subject"}
		tables[ssoKeys] = []string{ssoKeyField, "epoch"}
	}
	return tables
}
