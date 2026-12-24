//go:build !flintfast

package adminauth_test

import (
	"context"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

func TestCreateCommandProvisionsIndependentAccount(t *testing.T) {
	const (
		prefix      = "staff_"
		password    = "test-long-password"
		email       = "owner@example.test"
		create      = "flint:admin:create " + email
		passwordAsk = "Administrator password"
		confirmAsk  = "Repeat the administrator password"
	)
	migrations := adminauth.Migrations()
	for index, migration := range migrations {
		migrations[index].Run = func(ctx context.Context) error {
			return migration.Run(panelstore.WithPrefix(ctx, prefix))
		}
	}

	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations,
		Commands:   []laravel.Command{adminauth.CreateCommand(prefix)},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite")}))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("migrate --force").AssertSuccessful()
	client.Command(create, laraveltest.Answer(passwordAsk, password), laraveltest.Answer(confirmAsk, "wrong-confirmation")).
		AssertFailed().AssertErrorOutputContains("the passwords do not match").AssertErrorOutputMissing(password)
	answers := []laraveltest.CommandOption{laraveltest.Answer(passwordAsk, password), laraveltest.Answer(confirmAsk, password)}
	client.Command("flint:admin:create OWNER@Example.Test", answers...).
		AssertSuccessful().AssertOutputContains("Created a Flint administrator.").AssertOutputMissing(password)
	client.Command(create, answers...).AssertFailed().
		AssertErrorOutputContains("already uses this email address").AssertErrorOutputMissing(password)

	ctx := panelstore.WithPrefix(client.Context(), prefix)
	account, accepted, err := adminauth.Authenticate(ctx, " OWNER@Example.Test ", password)
	if err != nil || !accepted || account.ID <= 0 || account.Email != email {
		t.Fatalf("authenticate created account: account=%+v accepted=%v err=%v", account, accepted, err)
	}
	if found, err := adminauth.Find(ctx, account.ID); err != nil || found != account {
		t.Fatalf("find created account: account=%+v err=%v", found, err)
	}
	for _, invalidEmail := range []string{email, "unknown@example.test"} {
		record, accepted, err := adminauth.Authenticate(ctx, invalidEmail, "wrong-password")
		if err != nil || accepted || record != (adminauth.Account{}) {
			t.Errorf("invalid credentials: record=%+v accepted=%v err=%v", record, accepted, err)
		}
	}
}
