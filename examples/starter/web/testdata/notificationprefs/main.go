// This isolated browser fixture registers a synthetic Telegram channel. It has
// no external transport or real contact and is not part of the starter server.
package main

import (
	"context"
	"errors"

	"github.com/assurrussa/gonotify/transport"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/integrations/notifyhub"
)

type sink struct{}

func (sink) Submit(ctx context.Context, req transport.Request) (transport.Receipt, error) {
	p, ok := flint.PrincipalFrom(ctx)
	if !ok || req.Email != nil || req.Telegram == nil || req.Telegram.ChatID != "synthetic:"+p.Subject ||
		req.Telegram.Text != "Flint: this is a test notification." {
		return transport.Receipt{}, errors.New("wrong synthetic handoff")
	}
	return transport.Receipt{ID: "local-smoke-test"}, nil
}

func main() {
	env := config.ReadEnv(".")
	opts := bootstrap.Options(env)
	settings := flint.NotificationPreferencesConfig{
		Kinds: []flint.NotificationKind{
			{ID: "weekly-report", Title: "Weekly report", Channels: []string{"mail", "telegram"}, Default: "mail"},
			{ID: "billing", Title: "Billing receipt", Required: true, Channels: []string{"mail"}, Default: "mail"},
		},
		VerifiedContacts: func(_ context.Context, p flint.Principal) (map[string]flint.NotificationContact, error) {
			return map[string]flint.NotificationContact{
				"mail":     {Name: "mail", Value: mail.Addr("fixture-" + p.Subject + "@example.test")},
				"telegram": {Name: notifyhub.Name, Value: notifyhub.Route{TelegramChatID: "synthetic:" + p.Subject}},
			}, nil
		},
		TelegramTest: notifyhub.TelegramProbe{},
	}
	cfg := flint.Config{
		Client: flint.Client(env.String("FLINT_CLIENT", "")), Authorize: policies.PanelPrincipal,
	}
	modules := []flint.Module{
		flint.Dashboard(), flint.PersonalTheme(), flint.Settings(), flint.Sidebar(), flint.Breadcrumbs(),
		flint.NotificationPreferences(settings),
		flint.ProjectAppearance(policies.AppearancePrincipal),
		flint.Profile(flint.ProfileOptions{Identity: func(*web.Request) (flint.ProfileIdentity, error) {
			return flint.ProfileIdentity{Name: "Synthetic fixture"}, nil
		}}),
	}
	if env.Bool("FLINT_INDEPENDENT_AUTH", false) {
		cfg.Authorize = nil
		modules = append(modules, flint.IndependentAuth(flint.IndependentAuthConfig{
			FirstAdminSetupToken: env.String("FIRST_ADMIN_SETUP_TOKEN", ""),
		}))
	}
	opts.Packages = []laravel.Package{flint.New(cfg, modules...)}
	opts.Packages = append(opts.Packages, notifyhub.Package{Transport: sink{}})
	laravel.Run(opts)
}
