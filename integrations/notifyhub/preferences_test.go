//go:build !flintfast

package notifyhub_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"testing"

	"github.com/assurrussa/gonotify/transport"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/integrations/notifyhub"
	"github.com/assurrussa/flint/resource"
)

type probeTransport struct {
	probes []string
}

func (p *probeTransport) Submit(_ context.Context, req transport.Request) (transport.Receipt, error) {
	if req.Telegram == nil || req.Email != nil || req.Telegram.Text != "Flint: this is a test notification." {
		return transport.Receipt{}, errors.New("unexpected synthetic payload")
	}
	p.probes = append(p.probes, req.Telegram.ChatID+":"+req.Telegram.Text)
	return transport.Receipt{ID: "stub-handoff"}, nil
}

func TestTelegramProbeWithFlintPreferences(t *testing.T) {
	sink := &probeTransport{}
	chats := map[string]string{"one": "verified-private-chat-one", "two": "verified-private-chat-two"}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			id := r.Header.Get("X-Fixture-Account")
			return flint.Principal{Namespace: "host", Subject: id}, id != "", nil
		},
		Authorize: func(_ context.Context, p flint.Principal) error {
			if p.Namespace != "host" || (p.Subject != "one" && p.Subject != "two") {
				return resource.ErrForbidden
			}
			return nil
		},
	}, flint.NotificationPreferences(flint.NotificationPreferencesConfig{
		Kinds: []flint.NotificationKind{
			{ID: "report", Title: "Report", Channels: []string{"mail", "telegram"}, Default: "mail"},
		},
		VerifiedContacts: func(_ context.Context, p flint.Principal) (map[string]flint.NotificationContact, error) {
			out := map[string]flint.NotificationContact{
				"mail": {Name: "mail", Value: mail.Addr(p.Subject + "@example.test")},
			}
			if chat := chats[p.Subject]; chat != "" {
				out["telegram"] = flint.NotificationContact{Name: notifyhub.Name, Value: notifyhub.Route{TelegramChatID: chat}}
			}
			return out, nil
		},
		TelegramTest: notifyhub.TelegramProbe{},
	}), flint.Settings(), flint.Breadcrumbs())

	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel, notifyhub.Package{Transport: sink}},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"APP_URL":        "http://127.0.0.1:8000",
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "probe.sqlite"),
		"SESSION_DRIVER": "memory",
		"CACHE_STORE":    "memory",
	}))
	app.Command("migrate --force").AssertSuccessful()

	const endpoint = "/admin/settings/notifications/test"
	app.WithHeader("X-Fixture-Account", "one").WithoutRedirects().Post(endpoint, url.Values{}).AssertStatus(http.StatusSeeOther)
	app.WithHeader("X-Fixture-Account", "two").WithoutRedirects().Post(endpoint, url.Values{}).AssertStatus(http.StatusSeeOther)
	want := []string{
		"verified-private-chat-one:Flint: this is a test notification.",
		"verified-private-chat-two:Flint: this is a test notification.",
	}
	if !slices.Equal(sink.probes, want) {
		t.Fatalf("unexpected probes: %v", sink.probes)
	}
	delete(chats, "two")
	app.WithHeader("X-Fixture-Account", "two").WithoutRedirects().Post(endpoint, url.Values{}).AssertStatus(http.StatusForbidden)
}
