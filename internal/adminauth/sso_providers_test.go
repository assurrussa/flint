//nolint:testpackage // Exercise the existing security database matrix and migration fixtures.
package adminauth

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

func TestConcurrentSSOLinksHaveOneOwner(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		client, ctx, first := setupSecurityDB(t, Settings{}, dsn, driver)
		for _, migration := range SSOMigrations(false) {
			if err := migration.Run(ctx); err != nil {
				t.Fatal(err)
			}
		}
		const email = "second@example.test"
		client.Command("flint:admin:create "+email, securityPasswordAnswers(securityTestPassword)...).AssertSuccessful()
		second, err := FindEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		const issuer = "https://work.example.test"
		var group sync.WaitGroup
		var results [2]error
		start := make(chan struct{})
		for i, account := range []Account{first, second} {
			group.Go(func() {
				<-start
				results[i] = LinkSSO(ctx, Settings{}, account, rand.Text(), "work", issuer, "Case",
					func(context.Context) error { return nil })
			})
		}
		close(start)
		group.Wait()
		identity, err := FindSSOLink(ctx, issuer, "Case")
		if err != nil {
			t.Fatal(err)
		}
		for i, account := range []Account{first, second} {
			if identity.AccountID == account.ID {
				if results[i] != nil {
					t.Fatal(results[i])
				}
			} else if !errors.Is(results[i], ErrInvalid) {
				t.Fatalf("other account was not denied: %v", results)
			}
		}
		if (results[0] == nil) == (results[1] == nil) {
			t.Fatalf("expected one successful link: %v", results)
		}
	})
}

func TestSSOProviderMigration(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}},
			laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
		ctx, install, repair := ssoIndexFixture(client.Context())
		runSSOIndexMigrations(t, ctx, 2, install, repair)
		for _, suffix := range []string{AdminSSOLinks, ssoKeys, ssoLinks} {
			defer func() {
				if err := schema.DropIfExists(ctx, panelstore.Table(ctx, suffix)); err != nil {
					t.Error(err)
				}
			}()
		}
		first := SSOLink{AccountID: 7, ProviderKey: DefaultSSOProvider, Issuer: "https://sso.example.test", Subject: "Ana"}
		putLegacy := func() {
			t.Helper()
			values := first.values()
			delete(values, ssoKeyField)
			if err := securityTableQuery(ctx, AdminSSOLinks).Insert(ctx, values); err != nil {
				t.Fatal(err)
			}
		}
		putLegacy()
		if err := migrateSSOProviders(ctx, false); err == nil {
			t.Fatal("guessed a legacy provider")
		}
		// Drive the real migrator. Calling Run directly leaves out the
		// framework transaction and can hide implicit DDL commits on MySQL.
		steps := SSOMigrations(true)[2:]
		for i := range steps {
			steps[i].Name += "_" + install.Name
		}
		checkSSOCopyRollback(t, ctx, steps)
		runSSOIndexMigrations(t, ctx, 1, steps...)
		runSSOIndexMigrations(t, ctx, 0, steps...)
		assertSSOIdentity(t, ctx, first)
		// Recreate the source left by an interruption after the copy committed.
		if err := install.Run(ctx); err != nil {
			t.Fatal(err)
		}
		putLegacy()
		if err := migrateSSOProviders(ctx, true); err != nil {
			t.Fatal(err)
		}
		if err := migrateSSOProviders(ctx, true); err != nil {
			t.Fatal(err)
		}
		assertSSOIdentity(t, ctx, first)
		other := checkUniqueSSO(t, ctx, first)
		checkSSORetirement(t, ctx)
		assertSSOIdentity(t, ctx, other)
		// Simulate a restore of the original schema and data, then migrate again.
		for _, suffix := range []string{ssoKeys, ssoLinks} {
			if err := schema.Drop(ctx, panelstore.Table(ctx, suffix)); err != nil {
				t.Fatal(err)
			}
		}
		if err := install.Run(ctx); err != nil {
			t.Fatal(err)
		}
		putLegacy()
		for i := range steps {
			steps[i].Name += "_restored"
		}
		runSSOIndexMigrations(t, ctx, len(steps), steps...)
		assertSSOIdentity(t, ctx, first)
		if _, err := FindSSOLink(ctx, other.Issuer, other.Subject); !db.IsNotFound(err) {
			t.Fatalf("unexpected link after snapshot restore: %v", err)
		}
	})
}

func checkSSOCopyRollback(t *testing.T, ctx context.Context, steps []db.Migration) {
	t.Helper()
	// A malformed second row must roll back the already copied first row.
	legacy := securityTableQuery(ctx, AdminSSOLinks)
	if err := legacy.Insert(ctx, db.Values{
		accountIDField: 8, issuerField: "https://work.example.test", "subject": "second",
		identityKeyField: subjectKey("https://work.example.test", "mismatch"),
	}); err != nil {
		t.Fatal(err)
	}
	m := db.Migrator{DB: db.From(ctx).Writer(), Migrations: steps}
	applied, err := m.Migrate(ctx)
	if applied != len(steps)-1 || err == nil || !strings.Contains(err.Error(), "invalid legacy SSO identity") {
		t.Fatalf("expected a pending copy and a committed schema: applied=%d err=%v", applied, err)
	}
	if count, err := securityTableQuery(ctx, ssoLinks).Count(ctx); err != nil || count != 0 {
		t.Fatalf("partial copy: rows=%d err=%v", count, err)
	}
	if count, err := securityTableQuery(ctx, AdminSSOLinks).Count(ctx); err != nil || count != 2 {
		t.Fatalf("source changed: rows=%d err=%v", count, err)
	}
	if _, err := securityTableQuery(ctx, AdminSSOLinks).WhereEq(accountIDField, 8).Delete(ctx); err != nil {
		t.Fatal(err)
	}
}

func checkUniqueSSO(t *testing.T, ctx context.Context, first SSOLink) SSOLink {
	t.Helper()
	other := first
	other.ProviderKey, other.Subject = "work", "ana"
	if err := securityTableQuery(ctx, ssoLinks).Insert(ctx, other.values()); err != nil {
		t.Fatal(err)
	}
	assertSSOIdentity(t, ctx, other)
	duplicate := other
	duplicate.Subject = "third"
	if err := securityTableQuery(ctx, ssoLinks).Insert(ctx, duplicate.values()); !db.IsUniqueViolation(err) {
		t.Fatalf("duplicate pair: %v", err)
	}
	duplicate = first
	duplicate.ProviderKey, duplicate.AccountID = "alias", 9
	if err := securityTableQuery(ctx, ssoLinks).Insert(ctx, duplicate.values()); !db.IsUniqueViolation(err) {
		t.Fatalf("duplicate identity: %v", err)
	}
	return other
}

func assertSSOIdentity(t *testing.T, ctx context.Context, want SSOLink) {
	t.Helper()
	if got, err := FindSSOLink(ctx, want.Issuer, want.Subject); err != nil || got != want {
		t.Fatalf("migrated link = %+v, err = %v", got, err)
	}
}

func checkSSORetirement(t *testing.T, ctx context.Context) {
	t.Helper()
	epoch := func(key string) string {
		t.Helper()
		value, err := SSOEpoch(ctx, key)
		if err != nil || value == "" {
			t.Fatalf("epoch for %s: %v", key, err)
		}
		return value
	}
	a, b := epoch("work"), epoch("other")
	if err := RetireSSOProviders(ctx, []string{"other"}); err != nil {
		t.Fatal(err)
	}
	if a == epoch("work") || b != epoch("other") {
		t.Error("wrong sessions survived re-enabling a provider")
	}
	if ok, err := ActiveSSOEpoch(ctx, "work", a); err != nil || ok {
		t.Fatalf("retired epoch: %v %v", ok, err)
	}
	if err := RetireSSOProviders(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if ok, err := ActiveSSOEpoch(ctx, "other", b); err != nil || ok {
		t.Fatalf("disabled SSO: %v %v", ok, err)
	}
}
