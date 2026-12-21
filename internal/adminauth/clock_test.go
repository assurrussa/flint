//nolint:testpackage // Verify persisted proof deadlines and credential writes.
package adminauth

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"

	"github.com/assurrussa/flint/internal/panelstore"
)

func TestProofApplicationClock(t *testing.T) {
	mailer := &securityTestMailer{}
	s := Settings{Mail: mailer, EmailVerification: EmailRequired}
	app, ctx, a := setupSecurityTest(t, s)
	now := time.Date(2035, 12, 31, 23, 59, 0, 0, time.UTC)
	app.TravelTo(now)
	id, err := BeginFactor(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := RequestVerification(ctx, s, a); err != nil {
		t.Fatal(err)
	}
	processSecurityDelivery(t, ctx, mailer)
	if !mailer.delivered[0].ExpiresAt.Equal(now.Add(PendingLifetime)) {
		t.Error("wrong delivery expiry")
	}
	if err := BeginReset(ctx, s, a); err != nil {
		t.Fatal(err)
	}
	app.Travel(PendingLifetime)
	for purpose, key := range map[string]string{"factor": id, verificationPurpose: stableProofID(a, verificationPurpose)} {
		if _, err := liveProof(ctx, a, key, purpose); !errors.Is(err, ErrExpired) {
			t.Errorf("live %s after expiry: %v", purpose, err)
		}
	}
	app.Travel(time.Hour)
	if _, err := liveProof(ctx, a, stableProofID(a, "reset"), "reset"); !errors.Is(err, ErrExpired) {
		t.Error("reset retained", err)
	}
}

func TestPasswordRehashOnAuthentication(t *testing.T) {
	_, ctx, a := setupSecurityTest(t, Settings{})
	table := securityTableQuery(ctx, panelstore.AdminAccounts).WhereEq("id", a.ID)
	old, err := hash.Hasher{Rounds: 5}.Make(securityTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := table.Update(ctx, db.Values{accountPasswordHashField: old}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Authenticate(ctx, a.Email, "incorrect"); err != nil || ok {
		t.Fatal(err)
	}
	read := func() string {
		value, err := table.Select(accountPasswordHashField).First[string](ctx)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	if read() != old {
		t.Fatal("failed authentication rewrote hash")
	}
	got, ok, err := Authenticate(ctx, a.Email, securityTestPassword)
	if err != nil || !ok || got != a {
		t.Fatal("authentication changed account", err)
	}
	if value := read(); hash.NeedsRehash(ctx, value) || !hash.Check(securityTestPassword, value) {
		t.Fatal("did not upgrade hash")
	}
}

func TestStaleRehashCannotOverwriteAccount(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		_, ctx, a := setupSecurityDB(t, Settings{}, dsn, driver)
		q := securityTableQuery(ctx, panelstore.AdminAccounts).WhereEq("id", a.ID)
		old, err := q.First[credentials](ctx)
		if err != nil {
			t.Fatal(err)
		}
		const next = "replacement-after-login"
		if err := ChangePassword(ctx, Settings{}, a, "", next, "", true); err != nil {
			t.Fatal(err)
		}
		if ok, err := replacePasswordHash(ctx, old, "stale"); ok || err != nil {
			t.Fatal("overwrote password", err)
		}
		current, ok, err := Authenticate(ctx, a.Email, next)
		if err != nil || !ok {
			t.Fatal("lost replacement", err)
		}
		stale, err := q.First[credentials](ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.Update(ctx, db.Values{"deleted_at": time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
		if ok, err := replacePasswordHash(ctx, stale, "stale"); ok || err != nil {
			t.Fatal("changed deleted account", err)
		}
		if _, err := Find(ctx, current.ID); !db.IsNotFound(err) {
			t.Fatal("revived account", err)
		}
	})
}
