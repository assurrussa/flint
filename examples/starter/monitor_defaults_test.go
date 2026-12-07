package main_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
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
				"FLINT_INDEPENDENT_AUTH": "true",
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
				strings.Count(queues.body, ">0</td>") != 3 ||
				!strings.Contains(workflows.body, "No runs yet")) {
				t.Fatal("default monitors did not load the native database backends")
			}
		})
	}
}
