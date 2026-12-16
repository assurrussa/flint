package flint_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/assurrussa/gonotify/transport"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/notifyhub"
	"github.com/assurrussa/flint/resource"
)

const prefsURL = "/admin/settings/notifications"

type (
	telegramText struct{ Text string }
	reportReady  struct{ Channel string }
)

func (n reportReady) Messages(notification.Routes) (notification.Messages, error) {
	if n.Channel == flint.NotificationMail {
		return notification.Messages{Mail: mail.Message{Subject: "Report", Text: "Ready"}}, nil
	}
	return notification.Messages{Channels: []any{telegramText{"Ready"}}}, nil
}

type prefFixture struct {
	client *laraveltest.Client
	panel  *flint.Panel
	chats  map[string]string
	probes []string
	table  string
}

func (f *prefFixture) Submit(_ context.Context, req transport.Request) (transport.Receipt, error) {
	if req.Telegram == nil || req.Email != nil || req.Telegram.Text != "Flint: this is a test notification." {
		return transport.Receipt{}, errors.New("unexpected synthetic payload")
	}
	f.probes = append(f.probes, req.Telegram.ChatID+":"+req.Telegram.Text)
	return transport.Receipt{ID: "stub-handoff"}, nil
}

func newPrefFixture(t *testing.T, dsn string, probe bool) *prefFixture {
	t.Helper()
	return newPrefFixtureCache(t, dsn, probe, "memory")
}

func newPrefFixtureCache(t *testing.T, dsn string, probe bool, cache string, headless ...bool) *prefFixture {
	t.Helper()
	f := &prefFixture{chats: map[string]string{"one": "verified-private-chat-one", "two": "verified-private-chat-two"}}
	cfg := flint.Config{ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
		id := r.Header.Get("X-Fixture-Account")
		return flint.Principal{Namespace: "host", Subject: id}, id != "", nil
	}, Authorize: func(_ context.Context, p flint.Principal) error {
		if p.Namespace != "host" || p.Subject != "one" && p.Subject != "two" {
			return resource.ErrForbidden
		}
		return nil
	}}
	prefs := flint.NotificationPreferencesConfig{
		Kinds: []flint.NotificationKind{
			{ID: "report", Title: "Report", Channels: []string{"mail", "telegram"}, Default: "mail"},
			{ID: "receipt", Title: "Receipt", Channels: []string{"mail"}, Default: "mail", Required: true},
		},
		VerifiedContacts: func(_ context.Context, p flint.Principal) (map[string]flint.NotificationContact, error) {
			out := map[string]flint.NotificationContact{"mail": {Name: "mail", Value: mail.Addr(p.Subject + "@example.test")}}
			if chat := f.chats[p.Subject]; chat != "" {
				out["telegram"] = flint.NotificationContact{Name: "fixture-tg", Value: chat}
				if probe {
					out["telegram"] = flint.NotificationContact{Name: notifyhub.Name, Value: notifyhub.Route{TelegramChatID: chat}}
				}
			}
			return out, nil
		},
	}
	if probe {
		prefs.TelegramTest = notifyhub.TelegramProbe{}
	}
	if len(headless) == 1 && headless[0] {
		prefs.Headless = true
		f.panel = flint.New(cfg, flint.NotificationPreferences(prefs))
	} else {
		f.panel = flint.New(cfg, flint.NotificationPreferences(prefs), flint.Settings(), flint.Breadcrumbs())
	}
	prefix := "np_" + strings.ToLower(rand.Text()[:8]) + "_"
	f.table = prefix + "notify_prefs"
	opts := appearanceAppOptions(t, f.panel, prefix)
	opts.Env = opts.Env.With(map[string]string{"DATABASE_URL": dsn, "CACHE_STORE": cache})
	opts.Drivers = []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}
	if probe {
		opts.Packages = append(opts.Packages, notifyhub.Package{Transport: f})
	}
	opts.Register = func(reg *laravel.Registrar) error {
		send := func(_ context.Context, route string, msg telegramText) error {
			f.probes = append(f.probes, route+":"+msg.Text)
			return nil
		}
		reg.NotificationChannels(notification.NewChannel("fixture-tg", func(v string) string { return v }, send))
		return nil
	}
	f.client = laraveltest.New(t, opts)
	f.client.Command("migrate --force").AssertSuccessful()
	return f
}

func (f *prefFixture) ctx(subject string) context.Context {
	return flint.WithPrincipal(f.client.Context(), flint.Principal{Namespace: "host", Subject: subject})
}

func (f *prefFixture) post(subject, event, choice string, status int) {
	f.client.WithHeader("X-Fixture-Account", subject).WithoutRedirects().
		Post(prefsURL, url.Values{"event": {event}, "channel": {choice}}).AssertStatus(status)
}

func TestNotificationPreferencePolicy(t *testing.T) {
	f := newPrefFixture(t, "sqlite:"+filepath.Join(t.TempDir(), "preferences.sqlite"), false)
	ctx := f.ctx("one")
	if _, err := f.panel.ResolveNotification(ctx, "typo"); !errors.Is(err, flint.ErrNotificationKind) {
		t.Fatalf("unregistered kind: %v", err)
	}
	if _, err := f.panel.ResolveNotification(f.ctx("denied"), "report"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("denied: %v", err)
	}
	if _, err := f.panel.ResolveNotification(f.client.Context(), "report"); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("unbound: %v", err)
	}
	routes := func(subject string) flint.NotificationDelivery {
		t.Helper()
		got, err := f.panel.ResolveNotification(f.ctx(subject), "report")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	client := f.client.WithHeader("X-Fixture-Account", "one")
	wantEmail := notification.Routes{"mail": mail.Addr("one@example.test")}
	fake := notificationtest.New(f.client)
	defaultRoute := routes("one")
	if err := notification.Send(ctx, reportReady{defaultRoute.Channel}, defaultRoute.Routes); err != nil {
		t.Fatal(err)
	}
	fake.AssertSentTo[reportReady](wantEmail, func(s notificationtest.Sent[reportReady]) bool { return !s.Queued && s.Mail != nil })
	f.post("one", "report", "telegram", http.StatusSeeOther)
	f.client.WithHeader("X-Fixture-Account", "one").Get(prefsURL).AssertOK().AssertSee("telegram").AssertDontSee("verified-private").
		AssertInertia("Flint/Settings/Notifications").
		AssertProp("breadcrumbs.1.url", "/admin/settings").AssertProp("breadcrumbs.2.title", "Notifications")
	target := routes("one")
	if err := notification.Queue(ctx, reportReady{target.Channel}, target.Routes); err != nil {
		t.Fatal(err)
	}
	wantChat := notification.Routes{"fixture-tg": f.chats["one"]}
	fake.AssertSentTo[reportReady](wantChat, func(s notificationtest.Sent[reportReady]) bool {
		msg, ok := s.Message[telegramText]()
		return s.Queued && ok && msg.Text == "Ready" && s.Mail == nil
	})
	if routes("two").Channel != "mail" {
		t.Fatal("changed another account")
	}
	delete(f.chats, "one")
	if _, err := f.panel.ResolveNotification(ctx, "report"); !errors.Is(err, flint.ErrNotificationNoRoute) {
		t.Fatalf("revoked contact: %v", err)
	}
	visit := client.WithHeader("X-Inertia", "true")
	version := visit.Get(prefsURL).AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	visit.WithHeader("X-Inertia-Version", version).Get(prefsURL).AssertOK().
		AssertHeader("Cache-Control", "private, no-store").
		AssertJSONPath("component", "Flint/Settings/Notifications").
		AssertJSONPath("props.notificationPreferences.rows.0.options.3.unavailable", true).
		AssertJSONPath("props.notificationPreferences.rows.0.options.3.selected", true).
		AssertJSONPath("props.notificationPreferences.canTest", false).
		AssertDontSee("verified-private").AssertDontSee("one@example.test")
	f.post("one", "report", "telegram", 422)
	f.post("one", "report", "sms", 422)
	f.post("one", "other-event", "mail", 422)
	f.post("one", "receipt", "off", 422)
	f.post("one", "receipt", "telegram", 422)
	f.client.WithHeader("X-Fixture-Account", "one").WithoutRedirects().
		Post(prefsURL, url.Values{"event": {"report"}, "channel": {"off"}, "subject": {"two"}}).AssertStatus(422)
	client.WithHeader("X-Inertia", "true").WithoutRedirects().
		Post(prefsURL, url.Values{"event": {"report"}, "channel": {"off", "mail"}}).AssertStatus(422)
	client.WithHeader("X-Inertia", "true").WithoutRedirects().
		Post(prefsURL+"?channel=off", url.Values{"event": {"report"}, "channel": {"off"}}).AssertStatus(422)
	f.post("one", "report", "off", 303)
	if !routes("one").Disabled {
		t.Fatal("off not honored")
	}
	f.post("one", "report", "default", 303)
	if routes("one").Channel != "mail" {
		t.Fatal("did not restore project default")
	}
	client.WithoutRedirects().Post(prefsURL+"/test", url.Values{}).AssertStatus(404)
	f.client.WithoutRedirects().Get(prefsURL).AssertRedirect("/login")
	f.client.WithHeader("X-Fixture-Account", "denied").Get(prefsURL).AssertForbidden()
}

func TestNotificationPreferenceSelfTest(t *testing.T) {
	f := newPrefFixture(t, "sqlite:"+filepath.Join(t.TempDir(), "probe.sqlite"), true)
	client := f.client.WithHeader("X-Fixture-Account", "one").WithoutRedirects()
	for _, bad := range []url.Values{{"channel": {"mail"}}, {"text": {"not permitted"}}, {"to": {"other-user"}}} {
		client.Post(prefsURL+"/test", bad).AssertStatus(422)
	}
	client.Post(prefsURL+"/test", url.Values{}).AssertStatus(303)
	client.Post(prefsURL+"/test", url.Values{}).AssertStatus(429)
	f.client.WithHeader("X-Fixture-Account", "two").WithoutRedirects().Post(prefsURL+"/test", url.Values{}).AssertStatus(303)
	want := []string{
		"verified-private-chat-one:Flint: this is a test notification.",
		"verified-private-chat-two:Flint: this is a test notification.",
	}
	if !slices.Equal(f.probes, want) {
		t.Fatalf("unexpected probes: %v", f.probes)
	}
	delete(f.chats, "two")
	f.client.WithHeader("X-Fixture-Account", "two").Get(prefsURL).AssertDontSee("Send Telegram test")
	f.client.WithHeader("X-Fixture-Account", "two").WithoutRedirects().Post(prefsURL+"/test", url.Values{}).AssertStatus(403)
}

func TestNotificationPreferenceStorage(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "prefs.sqlite")
			if driver != "sqlite" {
				key := "FLINT_TEST_PREFS_" + strings.ToUpper(driver) + "_URL"
				dsn = os.Getenv(key)
				if dsn == "" {
					t.Skip(key + " not set; requires a disposable database")
				}
			}
			f := newPrefFixture(t, dsn, false)
			f.client.Command("migrate --force").AssertSuccessful()
			f.post("one", "report", "telegram", 303)
			f.post("one", "report", "telegram", 303)
			f.post("two", "report", "off", 303)
			ctx := f.client.Context()
			count, err := db.Table(f.table).Count(ctx)
			if err != nil || count != 2 {
				t.Fatalf("stored %d preferences: %v", count, err)
			}
			for _, field := range []string{"email", "telegram", "address"} {
				has, err := schema.HasColumn(ctx, f.table, field)
				if err != nil || has {
					t.Fatalf("unexpected %s: %v %v", field, has, err)
				}
			}
			f.post("one", "report", "mail", 303)
			if dst, err := f.panel.ResolveNotification(f.ctx("one"), "report"); err != nil || dst.Channel != "mail" {
				t.Fatalf("updated route: %+v %v", dst, err)
			}
			f.post("one", "report", "default", 303)
			count, err = db.Table(f.table).Count(ctx)
			if err != nil || count != 1 {
				t.Fatalf("default did not remove the override: %v %v", count, err)
			}
		})
	}
}

func TestNotificationPreferencesRequiresItsInertiaPage(t *testing.T) {
	cfg := panelConfig()
	prefs := flint.NotificationPreferences(flint.NotificationPreferencesConfig{
		Kinds: []flint.NotificationKind{{ID: "report", Title: "Report", Channels: []string{"mail"}, Default: "mail"}},
		VerifiedContacts: func(_ context.Context, _ flint.Principal) (map[string]flint.NotificationContact, error) {
			return map[string]flint.NotificationContact{}, nil
		},
	})
	assertStartupError(t, flint.New(cfg, prefs, flint.Settings()), `requires page "Flint/Settings/Notifications"`)
}

func TestNotificationPreferencesDisabled(t *testing.T) {
	p := flint.New(panelConfig(), flint.Settings())
	client := laraveltest.New(t, appearanceAppOptions(t, p, "plain_"))
	client.Command("migrate --force").AssertSuccessful()
	if has, err := schema.HasTable(client.Context(), "plain_notify_prefs"); err != nil || has {
		t.Fatalf("opt-out migration: %v %v", has, err)
	}
	client.Get(prefsURL).AssertStatus(404)
	if _, err := p.ResolveNotification(client.Context(), "report"); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("opt-out resolve: %v", err)
	}
}

func TestNotificationProbeFailsClosedOnDiscardedLimit(t *testing.T) {
	f := newPrefFixtureCache(t, "sqlite:"+filepath.Join(t.TempDir(), "probe.sqlite"), true, "discard")
	f.client.WithHeader("X-Fixture-Account", "one").WithoutRedirects().
		Post(prefsURL+"/test", url.Values{}).AssertStatus(http.StatusServiceUnavailable)
	if len(f.probes) != 0 {
		t.Fatal("provider called while rate limit could not be retained")
	}
}

func TestHeadlessNotificationPreferences(t *testing.T) {
	f := newPrefFixtureCache(t, "sqlite:"+filepath.Join(t.TempDir(), "headless.sqlite"), false, "memory", true)
	f.client.WithHeader("X-Fixture-Account", "one").Get(prefsURL).AssertStatus(http.StatusNotFound)
	f.post("one", "report", "telegram", http.StatusNotFound)
	f.client.WithHeader("X-Fixture-Account", "one").Post(prefsURL+"/test", url.Values{}).AssertStatus(http.StatusNotFound)
	for _, scenario := range []struct {
		principal, id, choice string
		want                  error
	}{
		{"two", "receipt", flint.NotificationOff, flint.ErrNotificationChoice},
		{"one", "missing", flint.NotificationDefault, flint.ErrNotificationKind},
		{"one", "report", "unknown", flint.ErrNotificationChoice},
		{"unknown", "report", "telegram", resource.ErrForbidden},
		{"one", "report", "telegram", nil},
	} {
		err := f.panel.SetNotificationPreference(f.ctx(scenario.principal), scenario.id, scenario.choice)
		if !errors.Is(err, scenario.want) {
			t.Fatalf("setting %s/%s/%s: %v, want %v", scenario.principal, scenario.id, scenario.choice, err, scenario.want)
		}
	}
	for subject, want := range map[string]string{"one": "telegram", "two": "mail"} {
		got, err := f.panel.ResolveNotification(f.ctx(subject), "report")
		if err != nil || got.Channel != want {
			t.Fatalf("%s resolved %+v, %v, wanted %s", subject, got, err, want)
		}
	}
	if err := f.panel.SetNotificationPreference(f.ctx("one"), "report", flint.NotificationDefault); err != nil {
		t.Fatal(err)
	}
	got, err := f.panel.ResolveNotification(f.ctx("one"), "report")
	if err != nil || got.Channel != "mail" {
		t.Fatalf("restoring project default: %+v, %v", got, err)
	}
	if len(f.probes) > 0 {
		t.Fatal("editing preferences sent a notification")
	}
}

func TestNotificationPreferencesModuleHooks(t *testing.T) {
	prefs := flint.NotificationPreferencesConfig{
		Kinds: []flint.NotificationKind{{ID: "report", Title: "Report", Channels: []string{"mail"}, Default: "mail"}},
		VerifiedContacts: func(context.Context, flint.Principal) (map[string]flint.NotificationContact, error) {
			return map[string]flint.NotificationContact{}, nil
		},
	}
	cfg := panelConfig()
	cfg.ClientFS, cfg.BasePath = nil, "/office"
	t.Run("middleware", func(t *testing.T) {
		mod := flint.NotificationPreferences(prefs)
		mod.Middleware = []web.Middleware{web.MiddlewareFunc(func(*web.Request, web.Next) *web.Response {
			return web.Abort(http.StatusForbidden)
		})}
		p := flint.New(cfg, flint.Settings(), mod)
		client := laraveltest.New(t, appearanceAppOptions(t, p, "guard_"))
		client.Command("migrate --force").AssertSuccessful()
		const path = "/office/settings/notifications"
		client.WithoutRedirects().Get(path).AssertStatus(http.StatusForbidden)
		client.WithoutRedirects().Post(path, url.Values{"event": {"report"}, "channel": {"off"}}).AssertStatus(http.StatusForbidden)
	})
	t.Run("headless validation", func(t *testing.T) {
		prefs.Headless = true
		mod := flint.NotificationPreferences(prefs)
		mod.Validate = func() error { return errors.New("host rejected preferences") }
		assertStartupError(t, flint.New(cfg, mod), "host rejected preferences")
	})
}
