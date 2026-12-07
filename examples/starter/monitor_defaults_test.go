package main_test

import (
	"maps"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
)

func TestStarterMonitorDefaults(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		name := "enabled"
		if disabled {
			name = "explicitly-disabled"
		}
		t.Run(name, func(t *testing.T) {
			env := map[string]string{
				"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
				"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "starter.sqlite"), "SESSION_DRIVER": "cookie",
			}
			want := http.StatusOK
			if disabled {
				env["FLINT_QUEUE_MONITOR"], env["FLINT_WORKFLOW_MONITOR"] = "false", "false"
				want = http.StatusNotFound
			}
			options := bootstrap.Options(config.NewEnv(env))
			setup := laraveltest.New(t, options)
			setup.Command("migrate --force").AssertSuccessful()
			setup.Command("flint:admin:create "+independentEmail,
				laraveltest.Answer("Administrator password", independentSecret),
				laraveltest.Answer("Repeat the administrator password", independentSecret),
			).AssertSuccessful()
			panel, ok := options.Packages[0].(*flint.Panel)
			if !ok {
				t.Fatal("starter did not register its Flint panel")
			}
			browser := openStarterBrowser(t, options, panel)
			browser.loginAdmin("")
			queues, workflows := browser.get("/admin/queues"), browser.get("/admin/workflows")
			queues.wantStatus(t, want)
			workflows.wantStatus(t, want)
			if !disabled && (!strings.Contains(queues.body, "Default queue") ||
				!strings.Contains(queues.body, "Flint/Monitor/Queues") ||
				!strings.Contains(workflows.body, "Flint/Monitor/Workflows")) {
				t.Fatal("default monitors did not load the native database backends")
			}
		})
	}
}

func TestStarterMonitorDemoSeeder(t *testing.T) {
	env := map[string]string{
		"APP_ENV": "local", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "starter.sqlite"), "SESSION_DRIVER": "cookie",
		"FLINT_MONITOR_DEMO": "true",
	}
	options := bootstrap.Options(config.NewEnv(env))
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret),
	).AssertSuccessful()
	setup.Command("db:seed demo-monitoring").AssertSuccessful()
	setup.Command("db:seed demo-monitoring").AssertSuccessful()

	counts, supported, err := queue.From(setup.Context()).Sizes(setup.Context(), "database", seeders.MonitorQueue)
	if err != nil || !supported || counts.Pending != 3 || counts.Delayed != 2 {
		t.Fatalf("want exactly 3 pending and 2 delayed demo jobs after rerun: %v %v %v", counts, supported, err)
	}
	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		t.Fatal("starter did not register its Flint panel")
	}
	browser := openStarterBrowser(t, options, panel)
	browser.loginAdmin("")
	queues, workflows := browser.get("/admin/queues"), browser.get("/admin/workflows")
	queues.wantStatus(t, http.StatusOK)
	workflows.wantStatus(t, http.StatusOK)
	if !strings.Contains(queues.body, "Demo jobs") || strings.Count(workflows.body, "Demo order") != 3 {
		t.Fatal("demo fixtures are missing from the monitor pages")
	}

	for _, blocked := range []struct {
		key, value string
	}{
		{"APP_ENV", "production"},
		{"DATABASE_URL", "postgres://test.invalid/db"},
		{"DB_CONNECTION", "other"},
		{"DB_WRITE_URL", "postgres://test.invalid/db"},
		{"DB_READ_HOSTS", "postgres://test.invalid/db"},
		{"DB_QUEUE_CONNECTION", "other"},
		{"DB_WORKFLOW_CONNECTION", "other"},
	} {
		t.Run(blocked.key, func(t *testing.T) {
			configured := maps.Clone(env)
			configured[blocked.key] = blocked.value
			for _, seeder := range bootstrap.Options(config.NewEnv(configured)).Seeders {
				if seeder.Name == seeders.Monitoring.Name {
					t.Fatalf("the demo seeder must not register with %s=%q", blocked.key, blocked.value)
				}
			}
		})
	}
}
