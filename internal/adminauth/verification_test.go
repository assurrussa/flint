//nolint:testpackage // Exercise a pre-upgrade catalogue and the migration directly.
package adminauth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panelstore"
)

func TestVerificationMigrationAndModes(t *testing.T) {
	if (Settings{EmailVerification: EmailNew}).Validate("https://example.test") == nil {
		t.Fatal("missing delivery accepted")
	}
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		_, ctx, a := setupSecurityDB(t, Settings{}, dsn, driver)
		table := panelstore.Table(ctx, panelstore.AdminAccounts)
		for _, field := range []string{emailRequiredField, verifiedEmailField} {
			if _, err := db.Exec(ctx, "ALTER TABLE "+table+" DROP COLUMN "+field); err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			if err := migrateVerification(ctx); err != nil {
				t.Fatal(err)
			}
		}
		checkModes(t, ctx, a)
	})
}

func checkModes(t *testing.T, ctx context.Context, a Account) {
	t.Helper()
	read := func() Account {
		current, err := Find(ctx, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		return current
	}
	for _, required := range []bool{false, true} {
		if required {
			if err := db.Transaction(ctx, func(tx context.Context) error {
				return RecordEmailPolicy(tx, a.ID, EmailNew, "")
			}); err != nil {
				t.Fatal(err)
			}
		}
		for _, policy := range []EmailPolicy{EmailOff, EmailNew, EmailOff, EmailNew, EmailRequired} {
			current := read()
			want := policy == EmailRequired || policy == EmailNew && required
			if current.VerifiedEmail != "" || current.NeedsEmail(Settings{EmailVerification: policy}) != want {
				t.Fatalf("wrong persisted verification for %s, required=%v", policy, required)
			}
		}
	}
}

func TestVerificationRetryAfterRejection(t *testing.T) {
	mailer := &securityTestMailer{firstResult: errors.New("rejected")}
	settings := Settings{EmailVerification: EmailRequired, Mail: mailer}
	app, ctx, a := setupSecurityTest(t, settings)
	code := func(i int) string {
		t.Helper()
		if len(mailer.delivered) <= i || mailer.delivered[i].Event != "verify_email_code" {
			t.Fatal("missing verification mail")
		}
		return strings.TrimSuffix(strings.TrimPrefix(mailer.delivered[i].Text, "Your Flint confirmation code is "), ".")
	}
	for i := range 2 {
		if err := RequestVerification(ctx, settings, a); err != nil {
			t.Fatal(err)
		}
		processSecurityDelivery(t, ctx, mailer)
		if current, err := Find(ctx, a.ID); err != nil || current != a {
			t.Fatal("sending mail changed verification", err)
		}
		if i == 0 {
			if err := RequestVerification(ctx, settings, a); !errors.Is(err, ErrSendLimited) {
				t.Fatal("resend bypassed cooldown", err)
			}
			app.Travel(codeResendDelay + time.Second)
		}
	}
	if err := VerifyCurrentEmail(ctx, settings, a, code(0)); !IsDenied(err) {
		t.Fatal("superseded code accepted", err)
	}
	if err := VerifyCurrentEmail(ctx, settings, a, code(1)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyCurrentEmail(ctx, settings, a, code(1)); !IsDenied(err) {
		t.Fatal("verification replay", err)
	}
}
