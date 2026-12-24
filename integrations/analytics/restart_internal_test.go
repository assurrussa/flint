package analytics

import (
	"context"
	"flag"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"github.com/assurrussa/flint"
)

func startReportApp(t *testing.T, dir string, client flint.Client) *laravel.App {
	t.Helper()
	cfg := testConfig(nil)
	cfg.Sites[0].GA4.Account.File = filepath.Join(dir, "account.json")
	app, err := laravel.New(options(dir, os.Getenv("FLINT_ANALYTICS_TEST_KEY"), client, cfg))
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func checkPrivate(t *testing.T, raw string) {
	t.Helper()
	for _, secret := range []string{testAccount, "PRIVATE KEY", "fixture-secret", "account.json"} {
		if strings.Contains(raw, secret) {
			t.Fatal("private material escaped its provider")
		}
	}
}

func runProcess(t *testing.T, dir string, args ...string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestReportRestart$", "--", "analytics-child", dir)
	cmd.Args = append(cmd.Args, args...)
	out, err := cmd.CombinedOutput()
	checkPrivate(t, string(out))
	if err != nil {
		t.Fatalf("command %s: %v\n%s", args[0], err, out)
	}
}

func TestReportRestart(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	if args := flag.Args(); len(args) >= 3 && args[0] == "analytics-child" {
		intercept(t, os.Getenv("FLINT_ANALYTICS_TEST_ORIGIN"))
		app := startReportApp(t, args[1], flint.React)
		if err := app.Call(t.Context(), console.New(os.Stdin, os.Stdout, os.Stderr), args[2:]...); err != nil {
			t.Fatal(err)
		}
		if err := app.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	server := googleServer(t)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	credentials(t, dir)
	t.Setenv("FLINT_ANALYTICS_TEST_KEY", crypt.GenerateKey(crypt.AES256CBC))
	t.Setenv("FLINT_ANALYTICS_TEST_ORIGIN", server.URL)
	runProcess(t, dir, "migrate", "--force")
	runProcess(t, dir, "migrate", "--force")
	runProcess(t, dir, "schedule:run")
	app := startReportApp(t, dir, flint.React)
	ctx := app.Context(t.Context())
	payload, err := db.Table("jobs").Value[string](ctx, "payload")
	if err != nil || !strings.Contains(payload, "travel.ga4") {
		t.Fatal("scheduler did not queue binding", err)
	}
	checkPrivate(t, payload)
	runProcess(t, dir, "queue:work", "--queue=default", "--stop-when-empty")
	if n, err := db.Table(reportsTable).WhereNe(successColumn, "").Count(ctx); err != nil || n != 2 {
		t.Fatal("expected two stored periods", n, err)
	}
	if n, err := db.Table("failed_jobs").Count(ctx); err != nil || n != 0 {
		t.Fatal("worker failure", n, err)
	}
	server.Close()
	if err = app.Close(); err != nil {
		t.Fatal(err)
	}

	// No transport is allowed to reach either a real endpoint or the stopped
	// fixture during the new boot, a period change, or a fresh document visit.
	guard := intercept(t, "")
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			restarted := startReportApp(t, dir, client)
			t.Cleanup(func() {
				if err := restarted.Close(); err != nil {
					t.Error(err)
				}
			})
			host := httptest.NewServer(restarted)
			defer host.Close()
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/office/analytics", nil)
			req.Header.Set("X-Test-Role", "analyst")
			rec := httptest.NewRecorder()
			restarted.ServeHTTP(rec, req)
			checkPrivate(t, rec.Body.String())
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), "travel.example") {
				t.Fatal("missing report", rec.Code)
			}
			if os.Getenv("FLINT_TEST_ANALYTICS_BROWSER") == "1" {
				browserCheck(t, host.URL, client, "browser.mjs")
			}
			if n := guard.calls.Load(); n != 0 {
				t.Fatal("outbound attempts after restart", n)
			}
			t.Log("report restored from SQLite, outbound attempts after restart: 0")
		})
	}
}

func browserCheck(t *testing.T, origin string, client flint.Client, script string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script, origin, string(client))
	out, err := cmd.CombinedOutput()
	checkPrivate(t, string(out))
	if err != nil {
		t.Fatalf("browser: %v\n%s", err, out)
	}
	t.Log(string(out))
}
