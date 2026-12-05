package adminauth

import (
	"context"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panelstore"
)

const otpOutbox = "otp_outbox"

type otpOutboxKey struct{}

func OTPOutboxContext(ctx context.Context, prefix string) context.Context {
	return context.WithValue(panelstore.WithPrefix(ctx, prefix), otpOutboxKey{}, true)
}

func outboxTable(ctx context.Context) string {
	if ctx.Value(otpOutboxKey{}) != nil {
		return panelstore.Table(ctx, otpOutbox)
	}
	return panelstore.Table(ctx, AdminOutbox)
}

func outboxIndex(ctx context.Context, name string) string {
	if ctx.Value(otpOutboxKey{}) != nil {
		return "otp_" + name
	}
	return name
}

func OTPOutboxMigrations(prefix string) []db.Migration {
	migrations := []db.Migration{
		securityTable("010020", otpOutbox, outboxColumns),
		{Name: "2026_12_04_010021_flint_otp_outbox_index", Run: indexActiveOutbox},
		{Name: "2026_12_04_010022_flint_otp_outbox_receipt", Run: addOutboxReceipt},
	}
	for i := range migrations {
		migrations[i].Name += "_" + prefix
		run := migrations[i].Run
		migrations[i].Run = func(ctx context.Context) error { return run(OTPOutboxContext(ctx, prefix)) }
	}
	return migrations
}
