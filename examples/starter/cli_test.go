package main_test

import (
	"path/filepath"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestStarterFlintCLIHelp(t *testing.T) {
	for _, independent := range []string{"false", "true"} {
		t.Run(independent, func(t *testing.T) {
			app := starterCLI(t, independent)
			for _, listing := range []string{"--help", "list"} {
				result := app.Command(listing).AssertSuccessful().AssertOutputMissing("flint:access:bootstrap")
				for _, name := range []string{
					"flint:install", "flint:upgrade", "flint:prepare-ui",
					"flint:admin:create", "flint:admin:owner", "flint:admin:password",
					"flint:admin:list", "flint:admin:mfa:reset",
					"flint:admin:access:bootstrap", "flint:invitations:recover",
				} {
					result.AssertOutputContains(name)
				}
			}
			app.Command("flint:admin:create --help").AssertSuccessful().AssertOutputContains("EMAIL")
			app.Command("flint:admin:access:bootstrap --help").AssertSuccessful().AssertOutputContains("SUBJECT")
			app.Command("flint:access:bootstrap staff 1").AssertFailed().AssertErrorOutputContains("unknown command")
		})
	}
}

func TestStarterFlintCLIDisabledOperations(t *testing.T) {
	t.Parallel()
	app := starterCLI(t, "false")
	app.Command("migrate --force").AssertSuccessful()
	for _, command := range []string{"flint:admin:create", "flint:admin:owner", "flint:admin:password", "flint:admin:mfa:reset"} {
		app.Command(command + " editor@example.test").AssertExitCode(1).AssertErrorOutputContains("IndependentAuth").
			AssertOutputMissing("Administrator password")
	}
	app.Command("flint:admin:list").AssertExitCode(1).AssertErrorOutputContains("IndependentAuth")
	app.Command("flint:admin:access:bootstrap staff 1").AssertExitCode(1).AssertErrorOutputContains("built-in Flint Access")
	app.Command("flint:invitations:recover").AssertExitCode(1).AssertErrorOutputContains("AdminInvitations")
	app.Command("migrate:status").AssertSuccessful().AssertOutputMissing("create_flint_admin_accounts_table")
	app.Command("schedule:list").AssertSuccessful().AssertOutputMissing("flint:invitations:recover")
}

func starterCLI(t *testing.T, independent string) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, bootstrap.Options(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "cli.sqlite"), "SESSION_DRIVER": "cookie",
		"FLINT_INDEPENDENT_AUTH": independent,
	})))
}
