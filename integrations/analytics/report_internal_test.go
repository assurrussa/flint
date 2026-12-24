package analytics

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

type readerFunc func(context.Context, GA4Query) (GA4Report, error)

func (fn readerFunc) Read(ctx context.Context, q GA4Query) (GA4Report, error) { return fn(ctx, q) }

func testConfig(reader GA4Reader) Config {
	return Config{
		Cron: "* * * * *",
		CanView: func(r *web.Request, site string) bool {
			return r.Header.Get("X-Test-Role") == "analyst" && site == "travel"
		},
		Sites: []Site{{
			ID: "travel", Hostname: "travel.example", TimeZone: "America/New_York",
			GA4: &GA4{Property: "12345", Version: 1, Reader: reader},
		}},
	}
}

func options(dir, key string, client flint.Client, cfg Config) laravel.Options {
	panel := flint.New(flint.Config{
		Client: client, BasePath: "/office",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			account := r.Header.Get("X-Test-Account")
			if account == "" {
				account = "employee"
			}
			return flint.Principal{Namespace: "test", Subject: account}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.Shell(New(cfg))...)
	return laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_BASE_PATH": dir, "APP_ENV": "testing", "APP_KEY": key,
			"DATABASE_URL": "sqlite:" + filepath.Join(dir, "app.sqlite"),
			"CACHE_STORE":  "database", "QUEUE_CONNECTION": "database", "SESSION_DRIVER": "cookie",
		}),
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "create_cache", Run: cache.CreateTables}, {Name: "create_jobs", Run: queue.CreateTables}},
		Packages:   []laravel.Package{panel},
	}
}

func fixture(t *testing.T, reader GA4Reader) (*laraveltest.Client, binding) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	opts := options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), flint.React, testConfig(reader))
	app := laraveltest.New(t, opts, laraveltest.RefreshDatabase)
	// 1–7 June inclusive in New York, already 8 June in UTC.
	app.TravelTo(time.Date(2026, 6, 8, 3, 59, 0, 0, time.UTC))
	return app, laravel.ServicesOf[*service](app.Context()).sites[0]
}

func runRefresh(t *testing.T, ctx context.Context, b binding) refreshJob {
	t.Helper()
	job, err := b.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = job.refresh(ctx, b); err != nil {
		t.Fatal(err)
	}
	return job
}

func TestNoSource(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	disabled := Config{Sites: []Site{{ID: "travel"}}}
	m := New(disabled)
	if m.Package != nil || len(m.Migrations)+len(m.Routes) != 0 || m.Validate() != nil {
		t.Fatal("unused analytics registered background work, routes or storage")
	}
	opts := options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), flint.Vue, disabled)
	app := laraveltest.New(t, opts, laraveltest.RefreshDatabase)
	app.Get("/office/analytics").AssertStatus(http.StatusNotFound)
	app.Get("/office").AssertOK().AssertDontSee("/office/analytics")
	app.Command("schedule:run").AssertSuccessful()
	if n, err := db.Table("jobs").Count(app.Context()); err != nil || n != 0 {
		t.Fatalf("unexpected jobs %d %v", n, err)
	}
}

func TestReportLifecycle(t *testing.T) {
	var upstream error
	var empty bool
	calls := 0
	reader := readerFunc(func(_ context.Context, q GA4Query) (GA4Report, error) {
		calls++
		if empty || upstream != nil {
			return GA4Report{}, upstream
		}
		return sample(q), nil
	})
	app, b := fixture(t, reader)
	ctx := app.Context()
	viewer := app.WithHeader("X-Test-Role", "analyst")
	const pageURL = "/office/analytics"
	viewer.Get(pageURL).AssertOK().AssertProp("analytics.status", "pending").AssertProp("analytics.start", "2026-06-01").
		AssertProp("analytics.end", "2026-06-07").AssertPropMissing("analytics.report")
	app.Get(pageURL).AssertStatus(http.StatusForbidden)
	app.Get("/office").AssertOK().AssertDontSee(pageURL)
	viewer.Get(pageURL + "?site=private").AssertStatus(http.StatusForbidden)
	viewer.Get(pageURL + "?days=8").AssertStatus(http.StatusUnprocessableEntity)
	if calls != 0 {
		t.Fatal("a read triggered a refresh")
	}
	first := runRefresh(t, ctx, b)
	if err := first.Handle(ctx); err != nil || calls != 2 {
		t.Fatal("repeated job executed", calls, err)
	}
	viewer.Get(pageURL).AssertOK().AssertInertia(page).AssertProp("analytics.status", "ready").
		AssertProp("analytics.report.activeUsers", 1).AssertProp("analytics.report.daily.0.activeUsers", 1).
		AssertProp("analytics.report.daily.1.activeUsers", 1).AssertProp("analytics.report.daily.2.activeUsers", 0)
	if _, err := b.rows(ctx, month).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	viewer.Get(pageURL+"?days=30").AssertOK().AssertProp("analytics.status", "pending").AssertPropMissing("analytics.report")
	app.Travel(time.Minute)
	viewer.Get(pageURL).AssertOK().AssertProp("analytics.status", "stale").AssertProp("analytics.end", "2026-06-07")
	app.Get(pageURL).AssertStatus(http.StatusForbidden).AssertDontSee("travel.example")
	upstream = errors.New("private credential")
	runRefresh(t, ctx, b)
	visit := viewer.WithHeader("X-Inertia", "true")
	version := visit.Get(pageURL).AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	visit.WithHeader("X-Inertia-Version", version).Get(pageURL).AssertOK().
		AssertJSONPath("props.analytics.status", "failed").AssertJSONPath("props.analytics.report.activeUsers", 1).
		AssertDontSee("private credential")
	viewer.Get(pageURL+"?days=30").AssertOK().AssertProp("analytics.status", "failed").AssertPropMissing("analytics.report")
	upstream, empty = nil, true
	runRefresh(t, ctx, b)
	viewer.Get(pageURL).AssertOK().AssertProp("analytics.status", "empty").AssertPropMissing("analytics.report").
		AssertProp("analytics.start", "2026-06-02")
}

func TestWrongPeriod(t *testing.T) {
	app, b := fixture(t, readerFunc(func(_ context.Context, q GA4Query) (GA4Report, error) {
		return sample(q), nil
	}))
	ctx := app.Context()
	runRefresh(t, ctx, b)
	wrong, err := b.rows(ctx, month).Value[string](ctx, bodyColumn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.rows(ctx, week).Update(ctx, db.Values{bodyColumn: wrong}); err != nil {
		t.Fatal(err)
	}
	viewer := app.WithHeader("X-Test-Role", "analyst")
	for range 2 { // Check both the storage and cache paths.
		viewer.Get("/office/analytics?days=7").AssertStatus(http.StatusServiceUnavailable).AssertDontSee("/catalog")
	}
	viewer.Get("/office/analytics?days=30").AssertOK().AssertProp("analytics.report.views", 24)
}

func TestReportPublication(t *testing.T) {
	app, b := fixture(t, readerFunc(func(_ context.Context, q GA4Query) (GA4Report, error) { return sample(q), nil }))
	publication(t, app.Context(), b)
}

func TestAnalyticsRetryMigration(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	dir := t.TempDir()
	open := func(name string) *db.DB {
		conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(dir, name)}, sqlite.Driver)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	backup := filepath.Join(dir, "backup.sqlite")
	key := checkRetryMigration(t, open("previous.sqlite"), backup)
	restored := open("backup.sqlite")
	old := restored.Context(t.Context())
	if exists, err := schema.HasColumn(old, bindingsTable, retryColumn); err != nil || exists {
		t.Fatal("backup did not restore the previous schema", err)
	}
	if ticket, err := heads(old, key).Value[int64](old, ticketColumn); err != nil || ticket != 7 {
		t.Fatal("backup lost existing binding", ticket, err)
	}
}

func checkRetryMigration(t *testing.T, conn *db.DB, backup string) string {
	t.Helper()
	ctx := conn.Context(t.Context())
	legacy := migrations()[:2]
	m := db.Migrator{DB: conn, Migrations: legacy}
	n, err := m.Migrate(ctx)
	if err != nil || n != len(legacy) && n != 0 {
		t.Fatal("first schema", n, err)
	}
	// A developer may rerun TestReportSQL on the same disposable database.
	// The release fixtures always start with an empty database.
	alreadyMigrated, err := schema.HasColumn(ctx, bindingsTable, retryColumn)
	if err != nil || alreadyMigrated && n != 0 {
		t.Fatal("unexpected initial schema", err)
	}
	key := strings.ToLower(rand.Text()) + ".ga4"
	data := db.Values{keyColumn: key, scopeColumn: "previous", "version": 1, ticketColumn: 7}
	if err := db.Table(bindingsTable).Insert(ctx, data); err != nil {
		t.Fatal(err)
	}
	if backup != "" {
		if _, err := db.Exec(ctx, "VACUUM INTO ?", backup); err != nil {
			t.Fatal(err)
		}
	}
	m.Migrations = migrations()
	pending := len(m.Migrations) - len(legacy)
	if alreadyMigrated {
		pending = 0
	}
	for _, want := range []int{pending, 0} {
		if n, err := m.Migrate(ctx); err != nil || n != want {
			t.Fatal("additive migration", n, err)
		}
	}
	got, err := heads(ctx, key).First[head](ctx)
	if err != nil || got != (head{Version: 1, Ticket: 7, ScopeKey: "previous"}) {
		t.Fatal("existing binding changed", got, err)
	}
	// The previous writer omits retry_after, as does the v1 upgrade fixture.
	data[keyColumn] = "other-" + key
	if err := db.Table(bindingsTable).Insert(ctx, data); err != nil {
		t.Fatal(err)
	}
	return key
}

func TestLatestDuringPublication(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	reader := readerFunc(func(_ context.Context, q GA4Query) (GA4Report, error) { return sample(q), nil })
	opts := options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), flint.React, testConfig(reader))
	// Publish after the metadata query has closed its rows and before the
	// empty cache causes the reader to request the body.
	var armed atomic.Bool
	var publish func()
	opts.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
		if strings.Contains(q.SQL, successColumn) && strings.Contains(q.SQL, failedColumn) && armed.Swap(false) {
			publish()
		}
	}
	app := laraveltest.New(t, opts, laraveltest.RefreshDatabase)
	ctx := app.Context()
	b := laravel.ServicesOf[*service](ctx).sites[0]
	runRefresh(t, ctx, b)
	publish = func() {
		b.reader = readerFunc(func(_ context.Context, q GA4Query) (GA4Report, error) {
			report := sample(q)
			report.Views++
			return report, nil
		})
		runRefresh(t, ctx, b)
	}
	armed.Store(true)
	for range 2 {
		saved, failed, err := b.latest(ctx, week)
		if armed.Load() || err != nil || failed || saved == nil || saved.Report.Views != 9 {
			t.Fatalf("lost a committed snapshot during publication: %#v, failed=%t, err=%v", saved, failed, err)
		}
	}
}

func TestReportSQL(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, engine := range []struct {
		name   string
		driver db.Driver
	}{{"POSTGRES", postgres.Driver}, {"MYSQL", mysql.Driver}} {
		t.Run(engine.name, func(t *testing.T) {
			name := "FLINT_TEST_ANALYTICS_" + engine.name + "_URL"
			url := os.Getenv(name)
			if url == "" {
				t.Skip("set " + name + " to a dedicated disposable database")
			}
			t.Run("retry-migration", func(t *testing.T) {
				conn, err := db.Open(db.Config{URL: url}, engine.driver)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = conn.Close() })
				checkRetryMigration(t, conn, "")
			})
			for _, client := range []flint.Client{flint.React, flint.Vue} {
				t.Run(string(client), func(t *testing.T) {
					cfg := testConfig(readerFunc(func(_ context.Context, q GA4Query) (GA4Report, error) { return sample(q), nil }))
					id := "site-" + strings.ToLower(rand.Text())
					cfg.Sites[0].ID = id
					p := fakeGoogle(t)
					group := twoSites(t)
					cfg.Google, cfg.CanManage = group.Google, group.CanManage
					agency := group.Sites[1]
					agency.ID = "b-" + id
					cfg.Sites = append(cfg.Sites, agency)
					cfg.CanView = func(_ *web.Request, site string) bool { return site == id }
					opts := options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), client, cfg)
					opts.Drivers = append(opts.Drivers, engine.driver)
					opts.Env = opts.Env.With(map[string]string{"DATABASE_URL": url})
					app := laraveltest.New(t, opts)
					app.Command("migrate --force").AssertSuccessful()
					app.Command("migrate --force").AssertSuccessful()
					ctx := app.Context()
					b := laravel.ServicesOf[*service](ctx).sites[0]
					runRefresh(t, ctx, b)
					app.Get("/office/analytics").AssertOK().AssertProp("analytics.report.views", 8)
					app.Get("/office/analytics?days=30").AssertOK().AssertProp("analytics.report.views", 24)
					publication(t, ctx, b)
					svc := laravel.ServicesOf[*service](ctx)
					authorized := activate(t, ctx, svc.sites[1], "12345", true)
					checkRotation(t, ctx, authorized)
					p.reportStatus.Store(429)
					runRefresh(t, ctx, authorized)
					if next, err := authorized.next(ctx); err != nil || next.Ticket != 0 || p.gaCalls.Load() != 5 {
						t.Fatal("missing quota delay", err, p.gaCalls.Load())
					}
					searchBinding := activate(t, ctx, svc.sites[2], searchID, false)
					runRefresh(t, ctx, searchBinding)
					report, failed, err := searchBinding.latest(ctx, month)
					if err != nil || failed || report == nil || report.Search.Totals.CTR != 0.19 {
						t.Fatal("SQL search", err)
					}
					app.Get("/office/analytics").AssertOK().AssertPropMissing("analytics.report")
				})
			}
		})
	}
}

func publication(t *testing.T, ctx context.Context, b binding) {
	t.Helper()
	for _, change := range []bool{false, true} {
		slow := b
		started, release := make(chan struct{}), make(chan struct{})
		slow.reader = delayedReader(started, release)
		job, err := slow.next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- job.refresh(ctx, slow) }()
		select {
		case <-started:
		case err = <-done:
			t.Fatal("worker stopped", err)
		case <-time.After(5 * time.Second):
			t.Fatal("worker never started")
		}
		if change {
			b.version++
			b.property = "88888"
		}
		runRefresh(t, ctx, b)
		close(release)
		if err = <-done; err != nil {
			t.Fatal(err)
		}
		saved, failed, err := b.latest(ctx, week)
		if err != nil || failed || saved == nil || saved.Report.ActiveUsers != 1 || saved.Property != b.property {
			t.Fatal("stale publication", saved, failed, err)
		}
		if change {
			old, _, err := slow.latest(ctx, week)
			if err != nil || old != nil {
				t.Fatal("old binding remains readable", err)
			}
			prior, err := db.Table(reportsTable).WhereEq(scopeColumn, slow.scope()).WhereEq("days", week).Value[int64](ctx, ticketColumn)
			if err != nil || prior >= job.Ticket {
				t.Fatal("old worker wrote after rebind", prior, err)
			}
			retired, err := slow.next(ctx)
			if err != nil || retired.Ticket != 0 {
				t.Fatal("retired scheduler reactivated", err)
			}
		}
	}
}

func TestReportBounds(t *testing.T) {
	q := GA4Query{Start: "2026-06-01", End: "2026-06-07", Limit: 2}
	report := GA4Report{Pages: []Ranking{{"B", 3}, {"C", 1}, {"A", 3}}}
	if err := report.normalize(q); err != nil || !reflect.DeepEqual(report.Pages, []Ranking{{"A", 3}, {"B", 3}}) {
		t.Fatal("ordering or limit", report.Pages, err)
	}
	for _, invalid := range []GA4Report{
		{Views: -1},
		{Daily: []Day{{Date: "2026-06-08"}}},
		{Daily: []Day{{Date: q.Start}, {Date: q.Start}}},
		{Countries: []Ranking{{Value: -1}}},
	} {
		if invalid.normalize(q) == nil {
			t.Fatal("accepted invalid report")
		}
	}
}

func delayedReader(started chan struct{}, release <-chan struct{}) GA4Reader {
	return readerFunc(func(ctx context.Context, _ GA4Query) (GA4Report, error) {
		select {
		case <-started:
			return GA4Report{}, errors.New("stale work for the second period")
		default:
			close(started)
		}
		select {
		case <-ctx.Done():
			return GA4Report{}, ctx.Err()
		case <-release:
			return GA4Report{ActiveUsers: 999}, nil
		}
	})
}
