//nolint:testpackage // Exercise a pre-upgrade catalogue and the migration directly.
package adminauth

import (
	"context"
	"testing"

	"github.com/assurrussa/flint/internal/panelstore"
	"go.laravel.com/db"
)

func TestVerificationMigrationAndModes(t *testing.T) {
	if (Settings{EmailVerification: EmailNew}).Validate("https://example.test") == nil {
		t.Fatal("missing delivery accepted")
	}
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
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
		read := func() Account {
			current, err := Find(ctx, a.ID)
			if err != nil {
				t.Fatal(err)
			}
			return current
		}
		for _, required := range []bool{false, true} {
			if required {
				if err := db.Transaction(ctx, func(tx context.Context) error { return RecordEmailPolicy(tx, a.ID, EmailNew, "") }); err != nil {
					t.Fatal(err)
				}
			}
			for _, policy := range []EmailPolicy{EmailOff, EmailNew, EmailOff, EmailNew, EmailRequired} {
				current := read()
				if current.VerifiedEmail != "" || current.NeedsEmail(Settings{EmailVerification: policy}) != (policy == EmailRequired || policy == EmailNew && required) {
					t.Fatalf("wrong persisted verification for %s, required=%v", policy, required)
				}
			}
		}
	})
}
