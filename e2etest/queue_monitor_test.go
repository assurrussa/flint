package e2etest_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	flintmonitor "github.com/assurrussa/flint/monitor"
)

const queueSnapshotPath = "/panel/queues"

func TestQueueMonitorHTTP(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			checkQueueMonitor(t, queueMonitorApp(t, client, nil, "", true))
		})
	}
}

func TestQueueMonitorRequiresBothPagesForDatabaseJobs(t *testing.T) {
	cfg := panelConfig()
	monitor := flintmonitor.Queues(flintmonitor.QueueOptions{
		Targets: []flintmonitor.QueueTarget{{Title: "Jobs", DatabaseJobs: true}},
	})
	assertStartupError(t, flint.New(cfg, monitor), `requires page "Flint/Monitor/QueueJobs"`)
	files, ok := cfg.ClientFS.(fstest.MapFS)
	if !ok {
		t.Fatal("test fixture must supply an in-memory client manifest")
	}
	m := files["flint-manifest.json"]
	m.Data = bytes.Replace(m.Data, []byte(`"Host/Report"`), []byte(`"Host/Report","Flint/Monitor/QueueJobs"`), 1)
	assertStartupError(t, flint.New(cfg, monitor), `requires page "Flint/Monitor/Queues"`)
}

func TestQueueJobsUseLaravelDefaultRegardlessOfRequestDatabase(t *testing.T) {
	app := queueMonitorApp(t, flint.React, nil, "", false)
	seedQueueMonitorJobs(t, app)
	reader := app.WithHeader("X-Test-Subject", "reader").WithHeader("X-Test-Reporting-DB", "1")
	reader.Get(queueSnapshotPath).AssertOK().AssertInertia("Flint/Monitor/Queues").
		AssertProp("monitor.rows.0.1.text", "2").AssertPropMissing("monitor.snapshots")
	reader.Get(queueSnapshotPath+"/0/jobs").AssertOK().AssertInertia("Flint/Monitor/QueueJobs").
		AssertProp("monitor.links.0.url", queueSnapshotPath).
		AssertProp("monitor.rows.0.1.key", "Application task").
		AssertProp("monitor.rows.0.3.localTime", true).
		AssertPropMissing("monitor.rows.0.3.note").
		AssertProp("monitor.rows.2.2.key", "Delayed").
		AssertSee("In ")
	reader.WithHeader("X-Test-Russian", "1").Get(queueSnapshotPath + "/0/jobs").AssertOK().AssertSee("Через ")
}

func TestQueueMonitorDatabases(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"PostgreSQL", "FLINT_TEST_QUEUE_MONITOR_POSTGRES_URL", postgres.Driver},
		{"MySQL", "FLINT_TEST_QUEUE_MONITOR_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(fixture.env)
			if dsn == "" {
				t.Skip("requires a disposable database")
			}
			checkQueueMonitor(t, queueMonitorApp(t, flint.React, fixture.driver, dsn, true))
		})
	}
}

func checkQueueMonitor(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	seedQueueMonitorJobs(t, app)
	reader := app.WithHeader("X-Test-Subject", "reader")
	reader.Get("/panel").AssertOK().AssertSee(queueSnapshotPath)
	visit := reader.WithHeader("X-Inertia", "true")
	version := visit.Get("/panel").AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	visit.WithHeader("X-Inertia-Version", version).Get(queueSnapshotPath).
		AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertJSONPath("component", "Flint/Monitor/Queues").
		AssertJSONPath("props.monitor.rows.0.0.text", "Visible jobs").
		AssertJSONPath("props.monitor.rows.0.0.url", queueSnapshotPath+"/0/jobs").
		AssertJSONPath("props.monitor.rows.0.1.text", "2").
		AssertJSONPath("props.monitor.rows.0.2.text", "1").
		AssertJSONPath("props.monitor.rows.0.3.text", "1").
		AssertJSONPath("props.monitor.rows.0.4.time", "2026-01-02T03:04:05Z").
		AssertJSONPath("props.monitor.snapshots.rows.0.0.text", "Laravel Queue").
		AssertJSONPath("props.monitor.snapshots.rows.0.2.text", "2").
		AssertJSONPath("props.monitor.snapshots.rows.0.3.text", "1").
		AssertJSONPath("props.monitor.snapshots.rows.0.4.key", "Dispatched at").
		AssertJSONPath("props.monitor.snapshots.rows.0.4.time", "2026-01-02T03:04:05Z").
		AssertJSONPath("props.monitor.snapshots.rows.1.2.key", "Unavailable").
		AssertJSONPath("props.monitor.snapshots.rows.3.0.text", "Outbox").
		AssertJSONPath("props.monitor.snapshots.rows.3.2.text", "4").
		AssertJSONPath("props.monitor.snapshots.rows.3.3.text", "0").
		AssertJSONPath("props.monitor.snapshots.rows.3.4.key", "Eligible since").
		AssertJSONPath("props.monitor.snapshots.rows.3.4.time", "2026-01-03T04:05:06Z").
		AssertJSONPath("props.monitor.snapshots.rows.4.2.key", "Unavailable").
		AssertJSONPath("props.monitor.snapshots.rows.5.2.key", "Unavailable").
		AssertJSONPath("props.monitor.snapshots.rows.5.3.text", "1").
		AssertDontSee("private-snapshot-error").AssertDontSee(`"text":"999"`).
		AssertSee("Driver does not report queue sizes").AssertSee("Queue status unavailable").
		AssertDontSee("private-test-backend").AssertDontSee("private-driver-error").
		AssertDontSee("private-payload").AssertDontSee("hidden")
	member := app.WithHeader("X-Test-Subject", "member")
	member.Get("/panel").AssertOK().AssertDontSee(queueSnapshotPath)
	member.Get(queueSnapshotPath).AssertStatus(http.StatusForbidden)
}

func queueMonitorApp(
	t *testing.T, client flint.Client, driver db.Driver, dsn string, snapshots bool,
) *laraveltest.Client {
	t.Helper()
	member, reader := flint.Principal{Namespace: "staff", Subject: "member"}, flint.Principal{Namespace: "staff", Subject: "reader"}
	access := flintaccess.Module(flintaccess.Config{Headless: true, Source: readOnlyAccessSource{flintaccess.Snapshot{
		Generation: 1, Members: []flint.Principal{member, reader},
		Roles:       []flintaccess.Role{{ID: "viewer", Name: "Viewer", Permissions: []string{flintmonitor.QueuesView}}},
		Assignments: []flintaccess.Assignment{{Principal: reader, RoleID: "viewer"}},
	}}})
	cfg := flint.Config{
		BasePath: "/panel", Client: client,
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			subject := r.Header.Get("X-Test-Subject")
			return flint.Principal{Namespace: "staff", Subject: subject}, subject != "", nil
		},
	}
	locale := flint.Module{
		ID: "test.queue.locale",
		Share: func(r *web.Request, state *flint.PanelState) error {
			if r.Header.Get("X-Test-Russian") == "1" {
				state.Locale = "ru"
			}
			return nil
		},
	}
	// Both outbox readers reuse one counter, including on a failed read.
	var ready int64
	sources := []flintmonitor.QueueSnapshotSource{
		{Backend: "Outbox", Title: "Email delivery", Read: func(context.Context) (flintmonitor.QueueSnapshot, error) {
			ready = 4
			return flintmonitor.QueueSnapshot{
				Ready: &ready, Active: new(int64(0)), OldestEligibleAt: time.Date(2026, 1, 3, 4, 5, 6, 0, time.UTC),
			}, nil
		}},
		{Backend: "Outbox", Title: "Unavailable fixture", Read: func(context.Context) (flintmonitor.QueueSnapshot, error) {
			ready = 999
			return flintmonitor.QueueSnapshot{Ready: &ready}, errors.New("private-snapshot-error")
		}},
		{Backend: "Other", Title: "Only active known", Read: func(context.Context) (flintmonitor.QueueSnapshot, error) {
			active := int64(1)
			return flintmonitor.QueueSnapshot{Active: &active}, nil
		}},
	}
	targets := []flintmonitor.QueueTarget{
		{Title: "Visible jobs", DatabaseJobs: true},
		{Title: "Inline jobs", Connection: "sync"},
		{Title: "Unconfigured driver", Connection: "private-test-backend"},
	}
	monitorOpts := flintmonitor.QueueOptions{Targets: targets}
	if snapshots {
		monitorOpts.Snapshots = sources
	}
	monitor := flintmonitor.Queues(monitorOpts)
	panel := flint.New(cfg, access, flint.Sidebar(), locale, monitor)
	opts := appearanceAppOptions(t, panel, "queue_"+string(client)+"_")
	if dsn == "" {
		reporting := "sqlite:" + filepath.Join(t.TempDir(), "reporting.sqlite")
		opts.Configure = func(cfg *config.Config, _ *config.Env) {
			cfg.Database.Connections = map[string]config.Connection{"reporting": {URL: reporting}}
		}
		opts.Middleware = func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Prepend(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				if r.Header.Get("X-Test-Reporting-DB") == "1" {
					r = r.WithContext(db.Connection(r, "reporting"))
				}
				return next(r)
			}))
		}
	}
	opts.QueueConnections = map[string]queue.Connection{
		"private-test-backend": {Driver: queue.Unavailable(errors.New("private-driver-error")), Queue: "default"},
	}
	opts.Migrations = []db.Migration{{Name: "2026_12_07_000000_fixture_queue_tables", Run: queue.CreateTables}}
	env := map[string]string{"QUEUE_CONNECTION": "database", "DB_QUEUE_TABLE": "native_test_jobs", "DB_QUEUE": "visible"}
	if dsn != "" {
		opts.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	app := laraveltest.New(t, opts, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	return app
}

func seedQueueMonitorJobs(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	now := time.Now().UTC()
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	// An earlier-dispatched but still-delayed job must not determine the displayed ready timestamp.
	for _, job := range []struct {
		queue     string
		available time.Time
		reserved  *time.Time
	}{
		{"visible", now.Add(-time.Hour), nil},
		{"visible", now.Add(-time.Hour), new(now.Add(-2 * queue.Lease))},
		{"visible", now.Add(time.Hour), nil},
		{"visible", now.Add(-time.Hour), &now},
		{"hidden", now.Add(-time.Hour), nil},
	} {
		dispatched := created
		if job.available.After(now) {
			dispatched = created.Add(-24 * time.Hour)
		}
		err := db.Table("native_test_jobs").Insert(app.Context(), db.Values{
			"queue": job.queue, "payload": "private-payload", "created_at": dispatched,
			"available_at": job.available, "reserved_at": job.reserved,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
