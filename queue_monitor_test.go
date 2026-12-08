package flint_test

import (
	"bytes"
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
)

const queueSnapshotPath = "/panel/queues"

func TestQueueMonitorHTTP(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			checkQueueMonitor(t, queueMonitorApp(t, client, nil, "", false), false)
		})
	}
}

func TestQueueMonitorLegacyHTTP(t *testing.T) {
	checkQueueMonitor(t, queueMonitorApp(t, flint.React, nil, "", true), true)
}

func TestQueueJobsUseLaravelDefaultRegardlessOfRequestDatabase(t *testing.T) {
	app := queueMonitorApp(t, flint.React, nil, "", false)
	seedQueueMonitorJobs(t, app)
	reader := app.WithHeader("X-Test-Subject", "reader").WithHeader("X-Test-Reporting-DB", "1")
	reader.Get(queueSnapshotPath).AssertOK().AssertInertia("Flint/Monitor/Queues").
		AssertProp("monitor.rows.0.1.text", "2")
	reader.Get(queueSnapshotPath+"/0/jobs").AssertOK().AssertInertia("Flint/Monitor/QueueJobs").
		AssertProp("monitor.rows.0.1.key", "Application task")
}

func TestQueueMonitorDatabases(t *testing.T) {
	for _, fixture := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"PostgreSQL", "FLINT_TEST_QUEUE_MONITOR_POSTGRES_URL", postgres.Driver},
		{"MySQL", "FLINT_TEST_QUEUE_MONITOR_MYSQL_URL", mysql.Driver},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			dsn := os.Getenv(fixture.env)
			if dsn == "" {
				t.Skip("requires a disposable database")
			}
			checkQueueMonitor(t, queueMonitorApp(t, flint.React, fixture.driver, dsn, false), false)
		})
	}
}

func checkQueueMonitor(t *testing.T, app *laraveltest.Client, legacy bool) {
	t.Helper()
	seedQueueMonitorJobs(t, app)
	reader := app.WithHeader("X-Test-Subject", "reader")
	reader.Get("/panel").AssertOK().AssertSee(queueSnapshotPath)
	if legacy {
		reader.Get(queueSnapshotPath+"?queue=hidden").AssertOK().AssertHeader("Cache-Control", "private, no-store").
			AssertSee("Visible jobs").AssertSee("<td>2</td><td>1</td><td>1</td>").
			AssertSee("2026-01-02T03:04:05Z").AssertSee("This driver does not report queue sizes").
			AssertSee("Queue status is currently unavailable").AssertDontSee("private-test-backend").AssertDontSee("private-driver-error").
			AssertDontSee("private-payload").AssertDontSee("hidden")
		reader.WithHeader("X-Inertia", "true").Get(queueSnapshotPath).AssertStatus(http.StatusConflict).
			AssertHeaderContains("X-Inertia-Location", queueSnapshotPath)
	} else {
		visit := reader.WithHeader("X-Inertia", "true")
		version := visit.Get("/panel").AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
		visit.WithHeader("X-Inertia-Version", version).Get(queueSnapshotPath).
			AssertOK().AssertHeader("Cache-Control", "private, no-store").
			AssertJSONPath("component", "Flint/Monitor/Queues").
			AssertJSONPath("props.monitor.rows.0.0.text", "Visible jobs").
			AssertJSONPath("props.monitor.rows.0.1.text", "2").
			AssertJSONPath("props.monitor.rows.0.2.text", "1").
			AssertJSONPath("props.monitor.rows.0.3.text", "1").
			AssertJSONPath("props.monitor.rows.0.4.time", "2026-01-02T03:04:05Z").
			AssertSee("Driver does not report queue sizes").AssertSee("Queue status unavailable").
			AssertDontSee("private-test-backend").AssertDontSee("private-driver-error").
			AssertDontSee("private-payload").AssertDontSee("hidden")
	}
	member := app.WithHeader("X-Test-Subject", "member")
	member.Get("/panel").AssertOK().AssertDontSee(queueSnapshotPath)
	member.Get(queueSnapshotPath).AssertStatus(http.StatusForbidden)
}

func queueMonitorApp(
	t *testing.T, client flint.Client, driver db.Driver, dsn string, legacy bool, oldQueues ...bool,
) *laraveltest.Client {
	t.Helper()
	member, reader := flint.Principal{Namespace: "staff", Subject: "member"}, flint.Principal{Namespace: "staff", Subject: "reader"}
	access := &flint.AccessConfig{Source: readOnlyAccessSource{flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{member, reader},
		Roles:       []flint.AccessRole{{ID: "viewer", Name: "Viewer", Permissions: []string{flint.QueuesView}}},
		Assignments: []flint.AccessAssignment{{Principal: reader, RoleID: "viewer"}},
	}}}
	cfg := flint.Config{
		BasePath: "/panel", Client: client, Access: access,
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			subject := r.Header.Get("X-Test-Subject")
			return flint.Principal{Namespace: "staff", Subject: subject}, subject != "", nil
		},
	}
	if legacy {
		cfg.ClientFS = testClient(4)
		if len(oldQueues) > 0 && oldQueues[0] {
			files, ok := cfg.ClientFS.(fstest.MapFS)
			if !ok {
				t.Fatal("legacy test fixture must supply an in-memory client manifest")
			}
			m := files["flint-manifest.json"]
			m.Data = bytes.Replace(m.Data, []byte(`"Host/Report"`), []byte(`"Host/Report","Flint/Monitor/Queues"`), 1)
		}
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
	panel := flint.NewWithModules(cfg, flint.Sidebar(), locale, flint.QueueMonitor(
		flint.QueueMonitorTarget{Title: "Visible jobs", DatabaseJobs: true},
		flint.QueueMonitorTarget{Title: "Inline jobs", Connection: "sync"},
		flint.QueueMonitorTarget{Title: "Unconfigured driver", Connection: "private-test-backend"},
	))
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
	if err := panel.StartAccess(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)
	return app
}

func seedQueueMonitorJobs(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	now := time.Now().UTC()
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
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
		err := db.Table("native_test_jobs").Insert(app.Context(), db.Values{
			"queue": job.queue, "payload": "private-payload", "created_at": created,
			"available_at": job.available, "reserved_at": job.reserved,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestOldQueueMonitorClientUsesNativeJobDetails(t *testing.T) {
	app := queueMonitorApp(t, flint.React, nil, "", true, true)
	reader := app.WithHeader("X-Test-Subject", "reader")
	list := reader.Get(queueSnapshotPath).AssertOK()
	list.AssertSee("Flint/Monitor/Queues").AssertSee(queueSnapshotPath + "/0/jobs")
	reader.Get(queueSnapshotPath + "/0/jobs").AssertOK().AssertSee("No queued tasks").AssertDontSee("data-page=")
	seedQueueMonitorJobs(t, app)
	reader.WithHeader("X-Test-Russian", "1").Get(queueSnapshotPath + "/0/jobs").AssertOK().
		AssertSee("ID задачи").AssertSee("Задача приложения").AssertDontSee("Application task")
	reader.WithHeader("X-Inertia", "true").Get(queueSnapshotPath+"/0/jobs").AssertStatus(http.StatusConflict).
		AssertHeaderContains("X-Inertia-Location", queueSnapshotPath+"/0/jobs")
}
