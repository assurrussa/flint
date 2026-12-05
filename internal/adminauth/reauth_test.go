//nolint:testpackage // The regression checks the durable proof attempt budget.
package adminauth

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
)

func TestEmailReauthenticationExhaustionKeepsAccountUnchanged(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		mailer := &securityTestMailer{}
		settings := Settings{MFA: Required, EmailFactor: true, Mail: mailer}
		_, ctx, account := setupSecurityDB(t, settings, dsn, driver)
		if _, err := configureFactor(ctx, account, FactorEmail, "", 0); err != nil {
			t.Fatal(err)
		}
		assertEmailReauthenticationBudget(t, ctx, settings, account, mailer)
	})
}

func assertEmailReauthenticationBudget(
	t *testing.T, ctx context.Context, settings Settings, account Account, mailer *securityTestMailer,
) {
	t.Helper()
	const nextPassword = "replacement-flint-password"
	code := issueTestReauthenticationCode(t, ctx, settings, account, mailer)
	for attempt := int64(1); attempt <= MaxAttempts; attempt++ {
		wrong := "000000"
		if code == wrong {
			wrong = "000001"
		}
		if err := ChangePassword(ctx, settings, account, securityTestPassword, nextPassword, wrong, false); !IsDenied(err) {
			t.Fatalf("attempt %d did not deny the protected operation: %v", attempt, err)
		}
		if attempt == 1 {
			if _, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", ReauthID(account)).
				Update(ctx, db.Values{codeLastSentField: time.Now().Add(-codeResendDelay).UnixMilli()}); err != nil {
				t.Fatal(err)
			}
			code = issueTestReauthenticationCode(t, ctx, settings, account, mailer)
		}
		proof, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", ReauthID(account)).First[Proof](ctx)
		if err != nil || proof.Attempts != attempt {
			t.Fatalf("attempt %d was not recorded across the protected rollback and resend: attempts=%d err=%v",
				attempt, proof.Attempts, err)
		}
	}
	if err := ChangePassword(ctx, settings, account, securityTestPassword, nextPassword, code, false); !IsDenied(err) {
		t.Fatalf("correct code after exhaustion did not deny the protected operation: %v", err)
	}
	current, ok, err := Authenticate(ctx, account.Email, securityTestPassword)
	if err != nil || !ok || current != account {
		t.Fatalf("denied reauthentication changed the account or password: %v", err)
	}
	if _, ok, err := Authenticate(ctx, account.Email, nextPassword); err != nil || ok {
		t.Fatalf("denied reauthentication installed the proposed password: %v", err)
	}
}

func issueTestReauthenticationCode(
	t *testing.T, ctx context.Context, settings Settings, account Account, mailer *securityTestMailer,
) string {
	t.Helper()
	before := len(mailer.delivered)
	if err := BeginReauth(ctx, settings, account, securityTestPassword); err != nil {
		t.Fatal(err)
	}
	processSecurityDelivery(t, ctx, mailer)
	if len(mailer.delivered) != before+1 {
		t.Fatal("expected a new verification message")
	}
	words := strings.Fields(mailer.delivered[before].Text)
	if len(words) == 0 {
		t.Fatal("verification message was empty")
	}
	code := strings.TrimSuffix(words[len(words)-1], ".")
	if !validOTP(code) {
		t.Fatal("verification message lacked a six-digit code")
	}
	return code
}
