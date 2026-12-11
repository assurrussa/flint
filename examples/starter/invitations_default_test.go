package main_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestStarterInvitationsFollowMailConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, setting, mailer, store string
		hideMonitors                 bool
		enabled                      bool
	}{
		{name: "mail-ready", mailer: "mailpit", enabled: true},
		{name: "monitors-hidden", mailer: "mailpit", hideMonitors: true, enabled: true},
		{name: "monitors-hidden-explicit", setting: "true", mailer: "mailpit", hideMonitors: true, enabled: true},
		{name: "compose-auto", setting: "auto", mailer: "mailpit", enabled: true},
		{name: "explicitly-disabled", setting: "false", mailer: "mailpit"},
		{name: "no-mail"},
		{name: "memory-workflows", mailer: "mailpit", store: "memory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{
				"APP_ENV": "local", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
				"SERVER_HOST": "127.0.0.1", "BCRYPT_ROUNDS": "4", "DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "demo.sqlite"),
				"SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
			}
			for key, value := range map[string]string{
				"FLINT_ADMIN_INVITATIONS": tc.setting, "FLINT_AUTH_MAILER": tc.mailer, "WORKFLOW_STORE": tc.store,
			} {
				if value != "" {
					env[key] = value
				}
			}
			if tc.hideMonitors {
				env["FLINT_QUEUE_MONITOR"], env["FLINT_WORKFLOW_MONITOR"] = "false", "false"
			}
			options, panel := bootstrap.Build(config.NewEnv(env), bootstrap.DemoVideo{})
			if options.Env.String("QUEUE_CONNECTION", "") != "database" {
				t.Fatal("queue driver changed with monitor selection")
			}
			app := laraveltest.New(t, options)
			app.Command("migrate --force").AssertSuccessful()
			app.Command("flint:admin:create "+independentEmail,
				laraveltest.Answer("Administrator password", independentSecret),
				laraveltest.Answer("Repeat the administrator password", independentSecret)).AssertSuccessful()
			browser := openStarterBrowser(t, options, panel)
			browser.loginAdmin("")
			directory := browser.get("/admin/access/administrators")
			directory.wantStatus(t, http.StatusOK)
			const route = "/admin/settings/admin-invitations"
			if strings.Contains(directory.body, route) != tc.enabled {
				t.Fatal("invitation entry does not match application configuration")
			}
			if tc.enabled {
				browser.get(route).wantStatus(t, http.StatusOK)
				app.Command("schedule:list").AssertSuccessful().AssertOutputContains("flint:invitations:recover")
			} else {
				browser.get(route).wantStatus(t, http.StatusNotFound)
				app.Command("schedule:list").AssertSuccessful().AssertOutputMissing("flint:invitations:recover")
			}
		})
	}
}
