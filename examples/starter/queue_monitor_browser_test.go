package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
)

type queueBrowserWorkflow struct{}

func (queueBrowserWorkflow) WorkflowName() string                 { return seeders.MonitorScenario }
func (queueBrowserWorkflow) Handle(*workflow.Run) (string, error) { return "done", nil }

// Seed through Laravel's real dispatcher so the browser sees its actual envelope.
// Completing the run before the scheduled dispatch simulates a stale wake-up.
func TestSeedQueueJobBrowserFixture(t *testing.T) {
	t.Parallel()
	dir := os.Getenv("FLINT_TEST_QUEUE_BROWSER_DIR")
	if dir == "" {
		t.Skip("only used by the disposable browser harness")
	}
	if !filepath.IsAbs(dir) || !strings.HasPrefix(filepath.Base(dir), "flint-browser.") {
		t.Fatal("requires a disposable browser directory")
	}
	values := map[string]string{
		"APP_ENV": "local", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "starter.sqlite"), "QUEUE_CONNECTION": "database", "WORKFLOW_STORE": "database",
	}
	env := config.NewEnv(values)
	options := bootstrap.Options(env)
	options.Workflows = append(options.Workflows, queueBrowserWorkflow{})
	app := laraveltest.New(t, options, laraveltest.Env(values))
	ctx := app.Context()
	id, err := workflow.OnConnection("database").OnQueue("default").Delay(time.Hour).Start(ctx, queueBrowserWorkflow{})
	if err != nil {
		t.Fatal(err)
	}
	store := workflow.From(ctx).Store()
	claim, err := store.Claim(ctx, id, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	outcome := workflow.Outcome{Status: workflow.Completed, Output: "null"}
	if err := store.Release(ctx, id, claim.Lease, outcome, time.Now()); err != nil {
		t.Fatal(err)
	}
}
