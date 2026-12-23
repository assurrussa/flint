package e2etest_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

// Run a second request after the callback has loaded its session and the
// provider has identified the user, but before Flint can grant access or link.
func TestSocialCallbackSupersededDuringExchange(t *testing.T) {
	for _, backend := range sessionDatabases() {
		t.Run(backend.name, backend.checkSocialCallbacks)
	}
}

func (backend sessionBackend) checkSocialCallbacks(t *testing.T) {
	t.Helper()
	// Skip an unavailable database once, before registering its callback cases.
	backend.databaseURL(t)
	for _, tc := range []struct {
		name         string
		link, retire bool
	}{
		{name: "new login"},
		{name: "restart same link intent", link: true},
		{name: "retire provider during login", retire: true},
		{name: "retire provider during link", link: true, retire: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var duringExchange func()
			client, ctx, account := backend.socialExchangeFixture(t, tc.link, func(*laraveltest.Client) {
				if duringExchange != nil {
					duringExchange()
					duringExchange = nil
				}
			})
			cookie, start := beginSocialExchange(t, client, tc.link)
			if tc.retire {
				duringExchange = func() { retireSocialProvider(t, ctx) }
			} else {
				duringExchange = func() {
					sendAdminCookieRequest(t, client, http.MethodGet, start, nil, cookie).
						AssertRedirect("https://social.fake/github/authorize")
				}
			}

			sendAdminCookieRequest(t, client, http.MethodGet, socialReturn, nil, cookie).AssertForbidden()
			if duringExchange != nil {
				t.Fatal("the first callback never reached the provider verifier")
			}
			if tc.link {
				assertSocialLinks(t, ctx, account.ID)
			} else {
				sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, cookie).AssertRedirect(recoveryLogin)
			}
			if tc.retire {
				return
			}
			replacement := sendAdminCookieRequest(t, client, http.MethodGet, socialReturn, nil, cookie)
			if tc.link {
				replacement.AssertRedirect(ssotestAccountPath)
				assertSocialLinks(t, ctx, account.ID, "github")
			} else {
				replacement.AssertRedirect("/admin")
				sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, flintWireCookie(t, replacement)).AssertOK()
			}
		})
	}
}

func assertSocialLinks(t *testing.T, ctx context.Context, accountID int64, want ...string) {
	t.Helper()
	if links, err := adminauth.LinkedSSO(ctx, accountID); err != nil || !slices.Equal(links, want) {
		t.Fatalf("want linked providers %v, got %v, %v", want, links, err)
	}
}

func retireSocialProvider(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := adminauth.RetireSSOProviders(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := adminauth.SSOEpoch(ctx, "github"); err != nil {
		t.Fatal(err)
	}
}

func (backend sessionBackend) socialExchangeFixture(t *testing.T, link bool, verify func(*laraveltest.Client)) (
	*webtest.Client, context.Context, adminauth.Account,
) {
	t.Helper()
	var app *laraveltest.Client
	provider := flintadminauth.SocialProvider{
		Driver: social.GitHub, Label: "GitHub",
		VerifyMFA: func(context.Context, string, social.Token) (bool, error) {
			verify(app)
			return true, nil
		},
	}
	app, ctx, account := backend.newSocialLoginBrowser(t, provider, flint.Config{}, flintadminauth.SecurityConfig{}, !link)
	return app.Client.WithoutRedirects(), ctx, account
}

func (backend sessionBackend) newSocialLoginBrowser(
	t *testing.T, provider flintadminauth.SocialProvider, cfg flint.Config, security flintadminauth.SecurityConfig, linked bool,
) (*laraveltest.Client, context.Context, adminauth.Account) {
	t.Helper()
	panel := flint.New(cfg, flintadminauth.Module(flintadminauth.Config{
		SocialProviders: []flintadminauth.SocialProvider{provider}, Security: security,
	}))
	app := backend.socialBrowser(t, panel)
	if err := panel.Auth().ReadySSO(app.Context()); err != nil {
		t.Fatal(err)
	}
	ctx := panelstore.WithPrefix(app.Context(), policyPrefix)
	a, err := adminauth.FindEmail(ctx, recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	if linked {
		_, source := provider.Settings(ctx, "")
		if err := adminauth.LinkSSO(ctx, adminauth.Settings{}, a, "fixture", "github", source, socialSubject,
			func(context.Context) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	fake := app.FakeSocial(social.GitHub, &social.Profile{ID: socialSubject})
	return fake, ctx, a
}

func beginSocialExchange(t *testing.T, client *webtest.Client, link bool) (*http.Cookie, string) {
	t.Helper()
	if !link {
		start := sendAdminCookieRequest(t, client, http.MethodGet, socialStart, nil).
			AssertRedirect("https://social.fake/github/authorize")
		return flintWireCookie(t, start), socialStart
	}
	cookie := loginForCookie(t, client)
	page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestAccountPath, nil, cookie).AssertOK()
	form := url.Values{
		"action": {"link_sso:github"}, "current": {recoveryPassword}, "_token": {page.Request.Session().Token()},
	}
	intent := sendAdminCookieRequest(t, client, http.MethodPost, ssotestAccountPath, form, cookie).
		AssertRedirectContains(socialStart + "?linkIntent=")
	start := intent.Header.Get("Location")
	sendAdminCookieRequest(t, client, http.MethodGet, start, nil, cookie).AssertRedirect("https://social.fake/github/authorize")
	return cookie, start
}
