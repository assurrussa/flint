package e2etest_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	inboxURL   = "/office/notifications"
	itemsURL   = inboxURL + "/items"
	summaryURL = inboxURL + "/summary"
)

type inboxFixture struct {
	client *laraveltest.Client
	panel  *flint.Panel
	tenant *reportTenant
}

func inboxApp(t *testing.T, dsn string, modules ...flint.Module) inboxFixture {
	t.Helper()
	cfg := flint.Config{BasePath: "/office"}
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		user := r.Header.Get("X-Test-Account")
		ns := "host"
		if r.Header.Get("X-External") != "" {
			ns = "external"
		}
		return flint.Principal{Namespace: ns, Subject: user}, user != "", nil
	}
	cfg.Authorize = func(_ context.Context, p flint.Principal) error {
		if p.Subject == "disabled" {
			return resource.ErrForbidden
		}
		return nil
	}
	p := flint.New(cfg, modules...)
	app := appearanceAppOptions(t, p, "team_")
	app.Env = app.Env.With(map[string]string{"DATABASE_URL": dsn, "QUEUE_CONNECTION": "database"})
	app.Drivers = []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}
	app.Migrations = []db.Migration{{Name: "2026_12_01_000000_queue", Run: queue.CreateTables}}
	c := laraveltest.New(t, app)
	c.Command("migrate --force").AssertSuccessful()
	return inboxFixture{client: c, panel: p}
}

func testInbox(t *testing.T, dsn, tenant string) inboxFixture {
	t.Helper()
	scope := &reportTenant{current: tenant}
	center := flint.NotificationCenter(flint.NotificationCenterOptions{
		Scope: scope,
		ResolveReference: func(r *web.Request, dest, ref string) string {
			if dest != "reviews" || r.Header.Get("X-No-Row") != "" {
				return ""
			}
			if ref == "bad" {
				return "//outside.test/office"
			}
			return flint.PanelURL(r, "/reviews/"+ref)
		},
	})
	reviews := flint.Module{ID: "reviews", Routes: []flint.Route{(flint.Route{
		Method: http.MethodGet, Path: "/reviews", Page: flint.InfoPage, Authorize: func(r *web.Request) error {
			if r.Header.Get("X-No-Reviews") != "" {
				return resource.ErrForbidden
			}
			return nil
		}, Handler: func(r *web.Request) *web.Response { return flint.Info(r, "Reviews", "New reviews") },
	}).WithNavigation(flint.Navigation{ID: "reviews", Title: "Reviews"})}}
	f := inboxApp(t, dsn, flint.Sidebar(), flint.Breadcrumbs(), reviews, center)
	f.tenant = scope
	return f
}

func (f inboxFixture) actor() context.Context {
	return flint.WithPrincipal(f.client.Context(), flint.Principal{Namespace: "host", Subject: "one"})
}

func inboxMessage(key string) flint.InboxMessage {
	return flint.InboxMessage{
		Kind: "review.created", Title: "Review " + key, Message: "<b>plain text</b>",
		IdempotencyKey: "created-" + key, Destination: "reviews", Reference: key,
	}
}

func (f inboxFixture) send(t *testing.T, key string) {
	t.Helper()
	if err := f.panel.Inbox().Notify(f.actor(), inboxMessage(key)); err != nil {
		t.Fatal(err)
	}
}

type inboxPageResult struct {
	Items []struct {
		ReadURL string `json:"readUrl"`
		URL     string `json:"url"`
		Title   string `json:"title"`
		ReadAt  string `json:"readAt"`
	} `json:"items"`
	Unread     int    `json:"unread"`
	ReadAllURL string `json:"readAllUrl"`
	Next       string `json:"next"`
}

func TestInboxStorage(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "inbox.sqlite")
			if driver != "sqlite" {
				key := "FLINT_TEST_INBOX_" + strings.ToUpper(driver) + "_URL"
				dsn = os.Getenv(key)
				if dsn == "" {
					t.Skip(key + " requires an isolated database")
				}
			}
			f := testInbox(t, dsn, rand.Text())
			f.client.Command("migrate --force").AssertSuccessful()
			f.testDelivery(t)
			f.testIsolation(t)
			f.testReadBoundary(t)
			f.testConcurrentReads(t)
		})
	}
}

func (f inboxFixture) testDelivery(t *testing.T) {
	t.Helper()
	ctx := f.actor()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if err := f.panel.Inbox().Notify(ctx, inboxMessage("1")); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	conflict := inboxMessage("1")
	conflict.Title = "Different"
	if err := f.panel.Inbox().Notify(ctx, conflict); !errors.Is(err, flint.ErrInboxConflict) {
		t.Fatalf("conflict: %v", err)
	}
	rollback := errors.New("rollback")
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := f.panel.Inbox().Notify(tx, inboxMessage("2")); err != nil {
			return err
		}
		if err := f.panel.Inbox().Queue(tx, inboxMessage("3")); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	c := f.client.WithHeader("X-Test-Account", "one")
	if err := f.panel.Inbox().Queue(ctx, inboxMessage("4")); err != nil {
		t.Fatal(err)
	}
	c.GetJSON(summaryURL).AssertOK().AssertJSONPath("unread", 1)
	f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	c.GetJSON(summaryURL).AssertOK().AssertJSONPath("unread", 2)
	c.Get(inboxURL).AssertOK().AssertInertia("Flint/Notifications").AssertProp("notificationCenter.unread", 2).
		AssertProp("notificationCenter.intervalSeconds", 30).AssertProp("notificationCenter.url", inboxURL)
	c.Get("/office").AssertOK().AssertDontSee("Review 4").AssertInertia("Flint/Root").AssertProp("notificationCenter.unread", 2)
}

func (f inboxFixture) testIsolation(t *testing.T) {
	t.Helper()
	c := f.client.WithHeader("X-Test-Account", "one")
	page := c.GetJSON(itemsURL + "?limit=1").AssertOK().JSON[inboxPageResult]()
	if len(page.Items) != 1 || page.Next == "" || page.Items[0].URL != "/office/reviews/4" || page.Items[0].ReadAt != "" {
		t.Fatalf("unexpected page: %+v", page)
	}
	c.GetJSON(itemsURL+"?after="+page.Next).AssertOK().AssertJSONPath("items.0.title", "Review 1")
	for _, header := range []string{"X-No-Row", "X-No-Reviews"} {
		c.WithHeader(header, "1").GetJSON(itemsURL).AssertOK().AssertDontSee("/office/reviews/4")
	}
	f.client.GetJSON(itemsURL).AssertStatus(401)
	f.client.WithHeader("X-Test-Account", "disabled").GetJSON(itemsURL).AssertStatus(403)
	f.client.WithHeader("X-Test-Account", "two").PostJSON(page.Items[0].ReadURL, nil).AssertStatus(404)
	c.WithHeader("X-External", "yes").GetJSON(summaryURL).AssertOK().AssertJSONPath("unread", 0)
	original := f.tenant.current
	f.tenant.current = original + "new"
	c.GetJSON(summaryURL).AssertOK().AssertJSONPath("unread", 0)
	c.PostJSON(page.Items[0].ReadURL, nil).AssertStatus(404)
	c.PostJSON(page.ReadAllURL, nil).AssertStatus(404)
	f.tenant.current = original
	c.GetJSON(summaryURL).AssertOK().AssertJSONPath("unread", 2)
}

func (f inboxFixture) testReadBoundary(t *testing.T) {
	t.Helper()
	c := f.client.WithHeader("X-Test-Account", "one")
	first := c.GetJSON(itemsURL).AssertOK().JSON[inboxPageResult]()
	for range 2 {
		c.PostJSON(first.Items[0].ReadURL, nil).AssertOK().AssertJSONPath("unread", 1)
	}
	f.send(t, "4")
	c.GetJSON(itemsURL+"?unread=1").AssertJSONPath("items.0.title", "Review 1")
	f.send(t, "5")
	c.PostJSON(first.ReadAllURL, nil).AssertOK().AssertJSONPath("unread", 1)
	c.PostJSON(first.ReadAllURL, nil).AssertOK().AssertJSONPath("unread", 1)
	unread := c.GetJSON(itemsURL + "?unread=1").AssertOK().JSON[inboxPageResult]()
	if len(unread.Items) != 1 || unread.Items[0].Title != "Review 5" {
		t.Fatalf("read all exceeded snapshot: %+v", unread)
	}
	c.GetJSON(itemsURL + "?limit=500").AssertStatus(400)
	c.GetJSON(itemsURL + "?after=invalid").AssertStatus(400)
	c.PostJSON(inboxURL+"/read-all", nil).AssertStatus(400)
}

func TestInboxRestartAndDisable(t *testing.T) {
	dsn := "sqlite:" + filepath.Join(t.TempDir(), "persistent.sqlite")
	f := testInbox(t, dsn, "team")
	f.send(t, "bad")
	f.client.WithHeader("X-Test-Account", "one").GetJSON(itemsURL).AssertOK().AssertDontSee("outside.test")
	disabled := inboxApp(t, dsn)
	disabled.client.WithHeader("X-Test-Account", "one").GetJSON(itemsURL).AssertStatus(404)
	disabled.client.WithHeader("X-Test-Account", "one").Get("/office").
		AssertInertia("Flint/Root").AssertPropMissing("notificationCenter")
	if err := disabled.panel.Inbox().Notify(disabled.actor(), inboxMessage("1")); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatal(err)
	}
	off := 0
	enabled := inboxApp(t, dsn, flint.NotificationCenter(flint.NotificationCenterOptions{
		IntervalSeconds: &off, Scope: f.tenant,
	}))
	c := enabled.client.WithHeader("X-Test-Account", "one")
	c.Get(inboxURL).AssertInertia("Flint/Notifications").AssertProp("notificationCenter.intervalSeconds", 0)
	c.GetJSON(itemsURL).AssertOK().AssertJSONPath("unread", 1).AssertJSONPath("items.0.title", "Review bad")
}

func TestInboxStaleTab(t *testing.T) {
	f := testInbox(t, "sqlite:"+filepath.Join(t.TempDir(), "tabs.sqlite"), "north")
	c := f.client.WithHeader("X-Test-Account", "one")
	f.send(t, "a")
	f.send(t, "b")
	page := c.Get("/office").AssertOK().AssertInertia("Flint/Root")
	items := page.Prop[string]("notificationCenter.itemsUrl")
	summary := page.Prop[string]("notificationCenter.summaryUrl")
	list := c.GetJSON(items + "&limit=1").AssertOK().JSON[inboxPageResult]()
	c.GetJSON(summary).AssertOK().AssertJSONPath("unread", 2)
	f.tenant.current = "south"
	f.send(t, "other")
	c.GetJSON(itemsURL).AssertOK().AssertJSONPath("items.0.title", "Review other")
	for _, target := range []string{summary, items, items + "&after=" + list.Next} {
		c.GetJSON(target).AssertStatus(http.StatusForbidden).AssertJSONPath("code", "inbox_scope_changed")
	}
	c.GetJSON(itemsURL + "?after=" + list.Next).AssertStatus(http.StatusBadRequest)
	f.tenant.current = "north"
	c.WithHeader("X-External", "yes").GetJSON(summary).AssertStatus(http.StatusForbidden)
	c.GetJSON(items+"&after="+list.Next).AssertOK().AssertJSONPath("items.0.title", "Review a")
}

func (f inboxFixture) testConcurrentReads(t *testing.T) {
	t.Helper()
	c := f.client.WithHeader("X-Test-Account", "one")
	snapshot := c.GetJSON(itemsURL).AssertOK().JSON[inboxPageResult]()
	var group sync.WaitGroup
	for _, target := range []string{snapshot.Items[0].ReadURL, snapshot.ReadAllURL, snapshot.Items[0].ReadURL} {
		browser := f.client.NewBrowser().WithHeader("X-Test-Account", "one")
		group.Go(func() {
			if got := browser.PostJSON(target, nil); got.Status != http.StatusOK {
				t.Errorf("acknowledge returned %d: %s", got.Status, got.Body)
			}
		})
	}
	ctx := f.actor()
	group.Go(func() {
		if err := f.panel.Inbox().Notify(ctx, inboxMessage("late")); err != nil {
			t.Error(err)
		}
	})
	group.Wait()
	c.GetJSON(itemsURL+"?unread=1").AssertOK().AssertJSONPath("unread", 1).AssertJSONPath("items.0.title", "Review late")
}

func TestInboxScopeFailureAndValidation(t *testing.T) {
	f := testInbox(t, "sqlite:"+filepath.Join(t.TempDir(), "history.sqlite"), "")
	c := f.client.WithHeader("X-Test-Account", "one")
	c.Get("/office").AssertOK().AssertPropMissing("notificationCenter")
	c.Get(inboxURL).AssertStatus(403)
	c.GetJSON(itemsURL).AssertStatus(403)
	if err := f.panel.Inbox().Notify(f.actor(), inboxMessage("1")); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal(err)
	}
	f.tenant.current = "all"
	if err := f.panel.Inbox().Notify(f.client.Context(), inboxMessage("1")); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal(err)
	}
	if err := f.panel.Inbox().Notify(f.actor(), flint.InboxMessage{}); err == nil {
		t.Fatal("accepted empty notification")
	}
	msg := inboxMessage("1")
	msg.Reference = ""
	if err := f.panel.Inbox().Notify(f.actor(), msg); err != nil {
		t.Fatal(err)
	}
	c.GetJSON(itemsURL).AssertOK().AssertJSONPath("items.0.url", "/office/reviews")
}

func TestInboxQueuedScopeRevoked(t *testing.T) {
	f := testInbox(t, "sqlite:"+filepath.Join(t.TempDir(), "queued.sqlite"), "north")
	if err := f.panel.Inbox().Queue(f.actor(), inboxMessage("4")); err != nil {
		t.Fatal(err)
	}
	f.tenant.current = "south"
	f.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	c := f.client.WithHeader("X-Test-Account", "one")
	c.GetJSON(summaryURL).AssertOK().AssertJSONPath("unread", 0)
	f.tenant.current = "north"
	c.GetJSON(summaryURL).AssertOK().AssertJSONPath("unread", 0)
}

func TestInboxModuleReuseAndDecoration(t *testing.T) {
	interval := 17
	center := flint.NotificationCenter(flint.NotificationCenterOptions{IntervalSeconds: &interval})
	if center.Package == nil || center.Share == nil || len(center.Routes) == 0 {
		t.Fatal("inbox must expose its package, share callback and routes before registration")
	}
	interval = -1
	share := center.Share
	center.Share = func(r *web.Request, state *flint.PanelState) error {
		state.Props["inboxDecorated"] = true
		return share(r, state)
	}
	center.Routes = append(center.Routes, flint.Route{
		Method: http.MethodGet, Path: "/extra",
		Handler: func(*web.Request) *web.Response {
			return web.NoContent()
		},
	})
	first := inboxApp(t, "sqlite:"+filepath.Join(t.TempDir(), "first.sqlite"), center)
	second := inboxApp(t, "sqlite:"+filepath.Join(t.TempDir(), "second.sqlite"), center)
	first.send(t, "1")
	for i, app := range []inboxFixture{first, second} {
		c := app.client.WithHeader("X-Test-Account", "one")
		c.Get(inboxURL).AssertInertia("Flint/Notifications").AssertProp("notificationCenter.intervalSeconds", 17).
			AssertProp("inboxDecorated", true).AssertProp("notificationCenter.unread", 1-i)
		c.Get("/office/extra").AssertStatus(http.StatusNoContent)
	}
	if err := first.panel.Inbox().Notify(second.actor(), inboxMessage("cross")); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatalf("foreign application: %v", err)
	}
}
