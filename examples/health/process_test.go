package healthpanel_test

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	health "github.com/spatie/laravel-health-go"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"github.com/assurrussa/flint"
)

// Keep the real, cross-process expiry test short. The example guide uses the
// production check intervals and a separately configured report lifetime.
const signalLifetime = 6 * time.Second

func options(dir string) laravel.Options {
	return laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_BASE_PATH": dir, "APP_ENV": "testing", "APP_KEY": os.Getenv("FLINT_HEALTH_TEST_KEY"),
			"DATABASE_URL": "sqlite:" + filepath.Join(dir, "app.sqlite"),
			"CACHE_STORE":  "database", "QUEUE_CONNECTION": "database", "SESSION_DRIVER": "cookie",
		}),
		Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{
			{Name: "create_cache", Run: cache.CreateTables},
			{Name: "create_jobs", Run: queue.CreateTables},
		},
		Packages: []laravel.Package{health.New(func(cfg *health.Config) {
			cfg.NotificationsEnabled = false
			cfg.Checks = []health.Registration{
				health.Register("Queue", health.QueueCheck{MaxAge: signalLifetime}),
				health.Register("Schedule", health.ScheduleCheck{MaxAge: signalLifetime}),
			}
		})},
		Schedule: func(_ context.Context, s *schedule.Schedule) {
			s.Command("health:queue-check-dispatch-jobs").EveryMinute()
			s.Command("health:schedule-check-heartbeat").EveryMinute()
		},
	}
}

func openApp(t *testing.T, opts laravel.Options) *laravel.App {
	t.Helper()
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	return app
}

// A child test process runs exactly one ordinary Laravel command. No daemon,
// test clock, extra application binary or public monitoring endpoint is needed.
func TestProcesses(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	if args := flag.Args(); len(args) >= 3 && args[0] == "health-process" {
		opts := options(args[1])
		if args[2] == "migrate" {
			opts.Packages = append(opts.Packages, panel(flint.React, false, 0, testWorkspace()))
		}
		app := openApp(t, opts)
		if err := app.Call(t.Context(), console.New(os.Stdin, os.Stdout, os.Stderr), args[2:]...); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	t.Setenv("FLINT_HEALTH_TEST_KEY", crypt.GenerateKey(crypt.AES256CBC))
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := func(command ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestProcesses$", "--", "health-process", dir)
		cmd.Args = append(cmd.Args, command...)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, output)
		}
	}
	run("migrate", "--force")
	ctx := openApp(t, options(dir)).Context(t.Context())
	store := health.From(ctx)
	if first, err := store.Latest(ctx); err != nil || first != nil {
		t.Fatalf("expected no snapshot: %v %v", first, err)
	}
	checkPages(t, dir, "empty")
	jobs := func(want int) {
		t.Helper()
		count, err := db.Table("jobs").Count(ctx)
		if err != nil || count != want {
			t.Fatalf("want %d jobs, got %d: %v", want, count, err)
		}
	}
	check := func(stage string, queueStatus, scheduleStatus health.Status) *health.Snapshot {
		t.Helper()
		run("health:check", "--no-notification")
		snapshot, err := store.Latest(ctx)
		if err != nil || snapshot == nil || len(snapshot.CheckResults) != 2 {
			t.Fatalf("%s: no stored report: %v", stage, err)
		}
		q, s := snapshot.CheckResults[0], snapshot.CheckResults[1]
		if q.Name != "Queue" || q.Status != queueStatus || s.Name != "Schedule" || s.Status != scheduleStatus {
			t.Fatalf("%s: unexpected results %+v", stage, snapshot)
		}
		t.Logf("%s: queue=%s scheduler=%s", stage, q.Status, s.Status)
		return snapshot
	}
	worker := func() {
		t.Helper()
		run("queue:work", "--queue=default", "--stop-when-empty")
		jobs(0)
	}
	run("schedule:run")
	jobs(1)
	check("before worker", health.Failed, health.OK)
	worker()
	last := check("worker finished", health.OK, health.OK)
	time.Sleep(signalLifetime + time.Second)
	stored, err := store.Latest(ctx)
	if err != nil || stored == nil || stored.FinishedAt != last.FinishedAt ||
		time.Since(time.Unix(stored.FinishedAt, 0)) <= signalLifetime {
		t.Fatal("expected the previous successful, expired snapshot")
	}
	checkPages(t, dir, "stale")

	run("schedule:run")
	jobs(1)
	check("worker stopped", health.Failed, health.OK)
	checkPages(t, dir, "delayed")
	jobs(1)
	worker()
	run("health:schedule-check-heartbeat")
	check("new worker", health.OK, health.OK)
	time.Sleep(signalLifetime + time.Second)
	run("health:queue-check-dispatch-jobs")
	worker()
	check("scheduler stopped", health.OK, health.Failed)
	checkPages(t, dir, "missing")
	run("schedule:run")
	worker()
	current := check("both recovered", health.OK, health.OK)
	checkPages(t, dir, "off")
	checkPages(t, dir, "recovered")
	jobs(0)
	retained, err := store.Latest(ctx)
	if err != nil || retained == nil || retained.FinishedAt != current.FinishedAt {
		t.Fatal("reading or disabling a widget changed the stored results")
	}
	if n, err := db.Table("failed_jobs").Count(ctx); err != nil || n != 0 {
		t.Fatalf("unexpected failed jobs: %d %v", n, err)
	}
}
