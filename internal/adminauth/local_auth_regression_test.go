//nolint:testpackage // These regressions seed and inspect internal factor and proof state.
package adminauth

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
)

func TestStoredRecoveryCodesWorkWhenEmailFactorDeliveryDisabled(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		settings := Settings{MFA: Optional}
		_, ctx, a := setupSecurityDB(t, settings, dsn, driver)
		codes, err := configureFactor(ctx, a, FactorEmail, "", -1)
		if err != nil {
			t.Fatal(err)
		}
		required, err := RequiresSessionMFA(ctx, settings, a.ID)
		if err != nil || !required {
			t.Fatalf("optional MFA should keep a previously enrolled account protected: %v", err)
		}
		challenge, err := BeginFactor(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		if err := CompleteLogin(ctx, a, settings, challenge, "000000"); !errors.Is(err, ErrInvalid) {
			t.Fatal("disabled email factor accepted an ordinary email code")
		}
		if err := CompleteLogin(ctx, a, settings, challenge, codes[0]); err != nil {
			t.Fatalf("disabled email factor denied the saved recovery code: %v", err)
		}
		challenge, err = BeginFactor(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		if err := CompleteLogin(ctx, a, settings, challenge, codes[0]); !errors.Is(err, ErrInvalid) {
			t.Fatal("used recovery code was reusable")
		}
		if _, err := BeginMFAChange(ctx, settings, a, securityTestPassword, codes[1]); err != nil {
			t.Fatalf("saved recovery code should permit authorized factor replacement: %v", err)
		}
	})
}

func TestPruneExpiredProofsBoundsEachBatch(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		_, ctx, a := setupSecurityDB(t, Settings{}, dsn, driver)
		for range proofCleanupBatch + 1 {
			proof, err := BeginFactor(ctx, a)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", proof).
				Update(ctx, db.Values{expiryField: time.Now().Unix() - 1}); err != nil {
				t.Fatal(err)
			}
		}
		live, err := BeginFactor(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		if err := pruneExpiredProofs(ctx); err != nil {
			t.Fatal(err)
		}
		remaining, err := securityTableQuery(ctx, AdminProofs).Select("id").Get[struct{ ID string }](ctx)
		if err != nil || len(remaining) != 2 {
			t.Fatalf("first prune left %d proofs, want 2: %v", len(remaining), err)
		}
		if err := pruneExpiredProofs(ctx); err != nil {
			t.Fatal(err)
		}
		remaining, err = securityTableQuery(ctx, AdminProofs).Select("id").Get[struct{ ID string }](ctx)
		if err != nil || len(remaining) != 1 || remaining[0].ID != live {
			t.Fatalf("second prune did not preserve the live proof: %v", err)
		}
	})
}
