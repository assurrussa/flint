package adminauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	adminMailBudget      = "admin_mail_cap"
	adminMailBudgetIndex = "mail_budget_exp_idx"
	codeSendLimit        = 3
	codeResendDelay      = time.Minute
	codeSendsField       = "sends"
	codeLastSentField    = "last_sent_at"
)

func mailLimitMigrations() []db.Migration {
	return []db.Migration{
		{Name: "2026_12_05_010110_flint_admin_code_sends", Run: addProofSendCounter},
		securityTable("010111", adminMailBudget, func(b *schema.Blueprint) {
			b.String("id").Length(64).Primary()
			b.BigInteger(codeSendsField).Default(0)
			b.BigInteger(expiryField).Default(0)
		}),
		{Name: "2026_12_05_010112_flint_admin_budget_expiry", Run: addMailBudgetIndex},
	}
}

func addProofSendCounter(ctx context.Context) error {
	table := panelstore.Table(ctx, AdminProofs)
	for _, column := range []string{codeSendsField, codeLastSentField} {
		if exists, err := schema.HasColumn(ctx, table, column); err != nil {
			return err
		} else if !exists {
			if err := schema.Alter(ctx, table, func(b *schema.Blueprint) { b.BigInteger(column).Default(0) }); err != nil {
				return err
			}
		}
	}
	return nil
}

func addMailBudgetIndex(ctx context.Context) error {
	table := panelstore.Table(ctx, adminMailBudget)
	name := panelstore.Table(ctx, adminMailBudgetIndex)
	if exists, err := schema.HasIndex(ctx, table, name); err != nil || exists {
		return err
	}
	return schema.Alter(ctx, table, func(b *schema.Blueprint) { b.Index(expiryField).Name(name) })
}

func reserveAdminCodeSend(ctx context.Context, recipient string, now time.Time) error {
	sum := sha256.Sum256([]byte("flint/admin/email/v1\x00" + recipient))
	id := hex.EncodeToString(sum[:])
	budgets := securityTableQuery(ctx, adminMailBudget)
	if _, err := budgets.InsertOrIgnore(ctx, db.Values{"id": id}); err != nil {
		return err
	}
	budget, err := budgets.WhereEq("id", id).LockForUpdate().First[struct{ Sends, ExpiresAt int64 }](ctx)
	if err != nil {
		return err
	}
	if budget.ExpiresAt <= now.Unix() {
		budget.Sends, budget.ExpiresAt = 0, now.Add(PendingLifetime).Unix()
	}
	if budget.Sends >= codeSendLimit {
		return ErrSendLimited
	}
	_, err = budgets.WhereEq("id", id).Update(ctx, db.Values{codeSendsField: budget.Sends + 1, expiryField: budget.ExpiresAt})
	return err
}
