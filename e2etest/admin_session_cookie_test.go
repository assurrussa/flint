package e2etest_test

import (
	"net/http"
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
)

const localCookieOption = "FLINT_LOCAL_ADMIN_SESSION_SUFFIX"

func TestLocalAdminCookieKeepsConcurrentPreviewsIndependent(t *testing.T) {
	react := newScopedAdminApp(t, "react", "http://127.0.0.1:18087")
	vue := newScopedAdminApp(t, "vue", "http://127.0.0.1:18086")
	reactPage := react.Get(recoveryLogin).AssertOK().AssertCookiePresent("flint_admin_session_react").
		AssertCookieMissing(adminauth.SessionCookie)
	vuePage := vue.Get(recoveryLogin).AssertOK().AssertCookiePresent("flint_admin_session_vue").
		AssertCookieMissing(adminauth.SessionCookie)
	vueCookie := scopedWireCookie(t, vuePage, "flint_admin_session_vue")
	reactCookie := scopedWireCookie(t, reactPage, "flint_admin_session_react")

	withUnrelated := func(client *webtest.Client, cookie *http.Cookie) *webtest.Client {
		return client.WithHeader("Cookie", cookie.Name+"="+cookie.Value)
	}
	withUnrelated(react, vueCookie).Post(recoveryLogin, adminCredentials(reactPage.Request.Session().Token())).
		AssertRedirect("/admin").AssertCookiePresent(reactCookie.Name).AssertCookieMissing(vueCookie.Name)
	withUnrelated(vue, reactCookie).Post(recoveryLogin, adminCredentials(vuePage.Request.Session().Token())).
		AssertRedirect("/admin").AssertCookiePresent(vueCookie.Name).AssertCookieMissing(reactCookie.Name)
	withUnrelated(react, vueCookie).Get("/admin").AssertOK()
	withUnrelated(vue, reactCookie).Get("/admin").AssertOK()
}

func TestLocalAdminCookieAdoptsLegacySessionFromSameDatabase(t *testing.T) {
	const origin = "http://127.0.0.1:18087"
	const scopedName = "flint_admin_session_react"
	options := scopedAdminOptions(t, "", origin)
	legacy := bootScopedAdmin(t, options)
	login := legacy.Get(recoveryLogin).AssertOK()
	legacySession := flintWireCookie(t, legacy.Post(recoveryLogin, adminCredentials(login.Request.Session().Token())).
		AssertRedirect("/admin"))
	legacyCSRF := legacy.Get("/admin").AssertOK().Request.Session().Token()

	options.Env = options.Env.With(map[string]string{localCookieOption: "react"})
	options.Packages = []laravel.Package{flint.New(flint.Config{}, flintadminauth.Module())}
	scoped := laraveltest.New(t, options).Client.WithoutRedirects().
		WithHeader("Cookie", legacySession.Name+"="+legacySession.Value)
	scoped.Post("/admin/logout", url.Values{"_token": {legacyCSRF}}).
		AssertStatus(419).AssertCookieMissing(scopedName)
	scoped.Get("/admin").AssertOK().AssertCookiePresent(scopedName).AssertCookieMissing(adminauth.SessionCookie)
	legacy.Get("/admin").AssertOK()
}

func TestLocalAdminCookieRejectsMisconfiguration(t *testing.T) {
	local := map[string]string{"APP_ENV": "local", "APP_URL": "http://127.0.0.1", localCookieOption: "vue"}
	for _, tc := range []struct{ name, key, value string }{
		{name: "production", key: "APP_ENV", value: "production"},
		{name: "remote origin", key: "APP_URL", value: "http://example.test"},
		{name: "invalid name", key: localCookieOption, value: "vue session"},
		{name: "host cookie conflict", key: "SESSION_COOKIE", value: "flint_admin_session_vue"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := laravel.Migrations(laravel.Options{
				Env:      config.NewEnv(local).With(map[string]string{tc.key: tc.value}),
				Packages: []laravel.Package{flint.New(flint.Config{}, flintadminauth.Module())},
			})
			if err == nil {
				t.Fatal("expected registration to reject the local cookie configuration")
			}
		})
	}
}

func newScopedAdminApp(t *testing.T, name, origin string) *webtest.Client {
	t.Helper()
	return bootScopedAdmin(t, scopedAdminOptions(t, name, origin))
}

func scopedAdminOptions(t *testing.T, name, origin string) laravel.Options {
	t.Helper()
	options := appearanceAppOptions(t, flint.New(flint.Config{}, flintadminauth.Module()), "local_cookie_")
	options.Env = options.Env.With(map[string]string{
		"APP_ENV": "local", "APP_URL": origin, localCookieOption: name, "BCRYPT_ROUNDS": "4",
	})
	return options
}

func bootScopedAdmin(t *testing.T, options laravel.Options) *webtest.Client {
	t.Helper()
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	return client.Client.WithoutRedirects()
}

func scopedWireCookie(t *testing.T, response *webtest.Response, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range (&http.Response{Header: response.Header}).Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("response did not issue the %s cookie", name)
	return nil
}
